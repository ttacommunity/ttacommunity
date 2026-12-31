#!/usr/bin/env bash
# Create the dev site's database, ratings_dev, on the cluster's ratings server as a copy of production's, with
# its grants, owner and read-only logins. Passwords come from the Secrets in deploy/SECRETS.md.
# The copy is made beside the old ratings_dev, whose own CGE ids it takes (scripts/dev-copy.sql), and then takes its
# place: until then dev is unchanged.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/lib.sh
. scripts/lib.sh
usage() {
  cat >&2 <<'EOF'
Usage: scripts/seed-dev-db.sh [--replace [--drop-dev-only] | --check] [--latest-run | --no-runs | --all-runs] [--prewarm]
  --latest-run  inputs and production's current published run (the default)
  --no-runs     inputs only, as a baseline holds them: nothing published until an engine run
  --all-runs    everything, every run
  --replace     put the copy in ratings_dev's place (otherwise an existing one is refused)
  --drop-dev-only  with --replace: go ahead though dev has run migrations production has not, whose data is lost
  --check       make the copy, print what it holds and drop it: dev is not touched
  --prewarm     let ratings_dev prewarm its player pages (off by default: dev shares production's memory)
EOF
  exit 64
}
mode=latest-run replace=0 drop_dev_only=0 check=0 prewarm=0
for arg in "$@"; do
  case "$arg" in
    --latest-run | --no-runs | --all-runs) mode=${arg#--} ;;
    --replace) replace=1 ;;
    --drop-dev-only) drop_dev_only=1 ;;
    --check) check=1 ;;
    --prewarm) prewarm=1 ;;
    *) usage ;;
  esac
done
[ "$((replace + check))" -le 1 ] && [ "$drop_dev_only" -le "$replace" ] || usage

ns=(-n ttacommunity)
pod=(exec -i deploy/ratings-db --)
sql() { kubectl "${ns[@]}" "${pod[@]}" psql -X -q -v ON_ERROR_STOP=1 -U ratings "$@"; }
secret() { kubectl "${ns[@]}" get secret "$1" -o jsonpath="{.data.$2}" | base64 -d; }

# Which tables are inputs is the load job's to say; asked before anything is dropped, so a failure changes nothing.
tables=$(cd backend && go run ./cmd/load input-tables)
[ -n "$tables" ] || { echo "seed-dev-db.sh: the load job listed no input tables" >&2; exit 1; }

kubectl "${ns[@]}" rollout status deploy/ratings-db --timeout=60s

old=$(sql -d ratings -Atc "select count(*) from pg_database where datname = 'ratings_dev'")
if [ "$old" != 0 ] && [ "$replace$check" = 00 ]; then
  echo "seed-dev-db.sh: ratings_dev already exists; refusing (--replace puts the copy in its place)" >&2
  exit 1
fi

# A migration only dev has run is a branch's work in progress: the copy has neither its tables nor its data.
if [ "$old" != 0 ]; then
  ran="select distinct version_id from goose_db_version where is_applied order by 1"
  in_production=$(sql -d ratings -Atc "$ran")
  on_dev=$(sql -d ratings_dev -Atc "$ran")
  dev_only=$(grep -vxF -e "$in_production" <<<"$on_dev" | paste -sd' ' || true)
  if [ -n "$dev_only" ]; then
    echo "seed-dev-db.sh: dev has run migrations production has not: $dev_only" >&2
    echo "  Replacing ratings_dev loses their data, and api-dev does not start while its branch has one numbered below production's newest." >&2
    if [ "$replace" = 1 ] && [ "$drop_dev_only" = 0 ]; then
      echo "  Refusing: nothing is changed. Keep that data first, then add --drop-dev-only" >&2
      exit 1
    fi
  fi
fi

owner_url=$(secret ratings-dev-engine database-url)
owner_pw=${owner_url#postgres://ratings_dev:}
owner_pw=${owner_pw%%@*}
api_pw=$(secret ratings-dev-api password)
for pw in "$owner_pw" "$api_pw"; do
  [[ $pw =~ ^[0-9a-f]{32,}$ ]] || { echo "seed-dev-db.sh: the dev Secrets' passwords must be hex" >&2; exit 1; }
done

# ratings_dev owns only its own database, so the dev engine cannot write the parity one.
echo "creating roles and the database"
sql -d ratings <<SQL
DO \$\$ BEGIN CREATE ROLE ratings_dev LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE; EXCEPTION WHEN duplicate_object THEN NULL; END \$\$;
ALTER ROLE ratings_dev PASSWORD '$owner_pw';
\set pw '$api_pw'
$(login_sql ratings_read ratings_dev_api)
DROP DATABASE IF EXISTS ratings_dev_new WITH (FORCE);
CREATE DATABASE ratings_dev_new OWNER ratings_dev;
SQL
unset owner_url owner_pw api_pw pw
drop_copy() { sql -d ratings -c "DROP DATABASE IF EXISTS ratings_dev_new WITH (FORCE)"; }
trap drop_copy EXIT

# A long kubectl exec stream stalls, so the copy runs detached inside the pod.
echo "copying ratings into ratings_dev_new inside the pod ($mode)"
kubectl "${ns[@]}" "${pod[@]}" sh -c 'cat > /tmp/input-tables' <<<"$tables"
kubectl "${ns[@]}" "${pod[@]}" sh -c 'cat > /tmp/copy-ratings-db.sh' < scripts/copy-ratings-db.sh
kubectl "${ns[@]}" "${pod[@]}" rm -f /tmp/dev-restore.log
kubectl "${ns[@]}" "${pod[@]}" sh -c "setsid nohup sh -c 'sh /tmp/copy-ratings-db.sh ratings ratings_dev_new ratings_dev $mode /tmp/input-tables > /tmp/dev-restore.log 2>&1; echo exit=\$? >> /tmp/dev-restore.log' > /dev/null 2>&1 < /dev/null &"
until result=$(kubectl "${ns[@]}" "${pod[@]}" sh -c 'grep "^exit=" /tmp/dev-restore.log' 2>/dev/null); do
  sleep 15
done
if [ "$result" != exit=0 ]; then
  echo "seed-dev-db.sh: the copy failed; see /tmp/dev-restore.log in the ratings-db pod" >&2
  exit 1
fi

echo "making the copy dev's: its own CGE ids, and nothing that acts for production's players"
sql -d ratings_dev_new -c "CREATE TABLE dev_cge_ids (cge_id text, player_id bigint, name text, deleted_at timestamptz)"
if [ "$old" != 0 ]; then
  held="SELECT c.cge_id, c.player_id, p.name, c.deleted_at FROM cge_ids c JOIN players p USING (player_id)"
  kubectl "${ns[@]}" "${pod[@]}" sh -c "psql -X -q -v ON_ERROR_STOP=1 -U ratings -d ratings_dev -c '\\copy ($held) TO STDOUT' |
    psql -X -q -v ON_ERROR_STOP=1 -U ratings -d ratings_dev_new -c '\\copy dev_cge_ids FROM STDIN'"
  want=$(sql -d ratings_dev -Atc "select count(*) from cge_ids")
  got=$(sql -d ratings_dev_new -Atc "select count(*) from dev_cge_ids")
  [ "$got" = "$want" ] || { echo "seed-dev-db.sh: read $got of dev's $want CGE ids" >&2; exit 1; }
else
  echo "no old ratings_dev to take CGE ids from: dev's sync learns them again by the players' names"
fi
sql -d ratings_dev_new -At < scripts/dev-copy.sql

# The copy keeps production's grants; ratings_dev gets its own default privileges for the tables its migrations create.
sql -d ratings_dev_new <<'SQL'
GRANT USAGE ON SCHEMA public TO ratings_read;
ALTER DEFAULT PRIVILEGES FOR ROLE ratings_dev IN SCHEMA public GRANT SELECT ON TABLES TO ratings_read;
SQL
# Only a superuser can create pg_prewarm; without it prewarm_player_pages loads nothing. DROP EXTENSION turns it off.
if [ "$prewarm" = 1 ]; then
  sql -d ratings_dev_new -c "CREATE EXTENSION IF NOT EXISTS pg_prewarm"
fi
sql -d ratings_dev_new -Atc "select 'players: ' || count(*) from players union all select 'rating runs: ' || count(*) from rating_runs union all select 'current runs: ' || coalesce((select string_agg(run_id::text, ', ' order by run_id) from current_run), 'none')"

if [ "$check" = 1 ]; then
  echo "--check: dropping the copy; ratings_dev is as it was"
  exit
fi
echo "putting the copy in ratings_dev's place"
trap - EXIT
sql -d ratings -c "DROP DATABASE IF EXISTS ratings_dev WITH (FORCE)"
sql -d ratings -c "ALTER DATABASE ratings_dev_new RENAME TO ratings_dev" ||
  { echo "seed-dev-db.sh: there is no ratings_dev now; the copy is ready as ratings_dev_new: rename it by hand" >&2; exit 1; }
# A new api-dev pod migrates the copy to its branch's schema; the old one remembers what the old database held.
kubectl "${ns[@]}" delete pod -l app=api-dev --ignore-not-found
