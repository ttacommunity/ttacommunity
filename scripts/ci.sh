#!/usr/bin/env bash
# Run what CI runs for this branch: its areas at once, each as CI's job runs it (--only), and as in CI not an
# area the branch leaves untouched (scripts/ci-changes.sh). Ends by listing what it did not cover.
# Usage: scripts/ci.sh              every step of the areas this branch touches, and the checks
#        scripts/ci.sh --all        every area, touched or not
#        scripts/ci.sh --serial     one area at a time, printing as it goes
#        scripts/ci.sh --tests-only only the tests (what scripts/test.sh runs)
#        scripts/ci.sh --slow       also the engine's slow tests (on in CI on main)
#        scripts/ci.sh --only <area> one area: go, engine, web or checks (one CI job each)
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1
ROOT=$PWD

TESTS_ONLY=0
SLOW=0
SERIAL=0
ALL=0
ONLY=""
[ "${GITHUB_EVENT_NAME:-}" = push ] && [ "${GITHUB_REF_NAME:-}" = main ] && SLOW=1
while [ $# -gt 0 ]; do
  case $1 in
    --tests-only) TESTS_ONLY=1 ;;
    --slow) SLOW=1 ;;
    --serial) SERIAL=1 ;;
    --all) ALL=1 ;;
    --only)
      ONLY=${2:-}
      shift
      case $ONLY in
        go|engine|web|checks) ;;
        *) echo "--only takes go, engine, web or checks" >&2; exit 64 ;;
      esac
      ;;
    *) echo "unknown argument: $1" >&2; exit 64 ;;
  esac
  shift
done

PG_IMAGE=docker.io/library/postgres:18-alpine@sha256:0115267ab5a509022df9319c77be365cef335adb71556c75f60f5360ee247e71
PG_NAME=ttac-ci-pg
failed=()
not_covered=()

# How long each step took, with its commands of 5 s or more beneath it: printed at the end.
timings=()
slow=()
step_name=""
step_started=0
end_step() {
  [ -n "$step_name" ] || return 0
  timings+=("$(printf '%4ds  %s' $((SECONDS - step_started)) "$step_name")" "${slow[@]}")
  step_name="" slow=()
}
step() {
  end_step
  step_name=$1 step_started=$SECONDS
  printf '\n\033[1m== %s\033[0m\n' "$1"
}
fail() { echo "FAILED: $1" >&2; failed+=("${step_name:+$step_name: }$1"); }
run() {
  local started=$SECONDS
  "$@" || fail "$*"
  [ $((SECONDS - started)) -lt 5 ] || slow+=("$(printf '%4ds      %s' $((SECONDS - started)) "$*")")
}
need() {
  command -v "$1" >/dev/null 2>&1 && return 0
  fail "$1 is not installed (needed for: $2)"
  return 1
}
full() { [ "$TESTS_ONLY" = 0 ]; }
stop_pg() { command -v podman >/dev/null 2>&1 && podman rm -f "$PG_NAME" >/dev/null 2>&1; }

# dev_test_db sets TEST_DATABASE_URL to a ttac_test database on .env's local dev server, as scripts\test.ps1
# does, creating its ttac login the first time; it fails when that server is not running.
dev_test_db() {
  [ -z "${CI:-}" ] && [ -f "$ROOT/.env" ] && command -v psql >/dev/null 2>&1 || return 1
  local dev host
  # shellcheck disable=SC1091
  dev=$(set -a; . "$ROOT/.env"; printf '%s' "${RATINGS_DATABASE_URL:-}")
  host=$(printf '%s' "$dev" | sed -n 's|^postgres://[^@]*@\([^/]*\)/.*|\1|p')
  [ -n "$host" ] && psql "$dev" -qAtc 'SELECT 1' >/dev/null 2>&1 || return 1
  psql "$dev" -qAt -v ON_ERROR_STOP=1 >/dev/null <<'SQL' || return 1
SELECT format('CREATE ROLE ttac LOGIN SUPERUSER PASSWORD %L', 'local-only') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'ttac') \gexec
SELECT 'CREATE DATABASE ttac_test OWNER ttac' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'ttac_test') \gexec
SQL
  export TEST_DATABASE_URL="postgres://ttac:local-only@$host/ttac_test?sslmode=disable"
  echo "  tests use the local dev server's ttac_test database"
}

# start_test_db sets TEST_DATABASE_URL: CI's, else the local dev server's, else a throwaway Postgres.
# It tries once: the areas after a failure fail without starting another.
db_tried=0
start_test_db() {
  [ -n "${TEST_DATABASE_URL:-}" ] && return 0
  [ "$db_tried" = 0 ] || return 1
  db_tried=1
  dev_test_db && return 0
  need podman "a throwaway Postgres for integration tests" || return 1
  stop_pg
  # Thrown away after the run, so it skips the flushes to disk that slow every CREATE and DROP DATABASE.
  podman run -d --name "$PG_NAME" -e POSTGRES_USER=ttac -e POSTGRES_PASSWORD=local-only \
    -e POSTGRES_DB=ttac_test -p 127.0.0.1:55439:5432 "$PG_IMAGE" -c fsync=off -c full_page_writes=off -c synchronous_commit=off >/dev/null || return 1
  for _ in $(seq 1 60); do
    if podman exec "$PG_NAME" pg_isready -U ttac -d ttac_test >/dev/null 2>&1; then
      export TEST_DATABASE_URL='postgres://ttac:local-only@127.0.0.1:55439/ttac_test?sslmode=disable'
      return 0
    fi
    sleep 1
  done
  echo "Postgres never became ready" >&2
  return 1
}
trap stop_pg EXIT

# area_go checks and tests the backend, and that the generated Go is the spec's.
area_go() {
  step "go"
  if need go "the backend"; then
    cd "$ROOT/backend" || exit 1
    if full; then
      # A missing gofmt prints no file names, so it must be found and must succeed.
      if need gofmt "Go formatting"; then
        unformatted=$(gofmt -l .) || fail "gofmt -l"
        [ -z "$unformatted" ] || fail "not gofmt-clean: $unformatted"
      fi
      # With the tag every file is built, until a file says it is built only without it.
      git grep --untracked -qE '^//go:build .*!integration' -- '*.go' &&
        fail "a file is built only without -tags=integration: vet and staticcheck below would skip it"
      run go vet -tags=integration ./...
      run go tool staticcheck -tags=integration ./...
    fi
    # Coverage is reported, never enforced: each package's is on its "ok" line, the total below.
    # A package unchanged since it last passed is not run again: its line says "(cached)".
    cover=$(mktemp)
    run go test -race -coverprofile="$cover" ./...
    total=$(go tool cover -func="$cover" | tail -1 | awk '{print $NF}')
    echo "  unit tests' total coverage: $total"
    [ -n "${GITHUB_STEP_SUMMARY:-}" ] && echo "Go unit tests' coverage: $total (reported, never enforced)" >>"$GITHUB_STEP_SUMMARY"
    rm -f "$cover"
    # The unit tests above already ran; only the packages with integration-tagged files run again.
    mapfile -t integration < <(git grep --untracked -l '^//go:build integration' -- '*.go' | xargs -r -n1 dirname | sort -u | sed 's|^|./|')
    if [ "${STORE_TESTS:-true}" = false ]; then
      not_covered+=("go: the store's integration tests (this change touches neither internal/store, the migrations nor go.mod; CI runs them on main and dev)")
    elif [ "${#integration[@]}" = 0 ]; then
      fail "integration tests: no file has //go:build integration"
    elif start_test_db; then
      # The store tests wait on Postgres, not the CPU: 16 at once measured fastest; more run it out of connections.
      run go test -tags=integration -count=1 -shuffle=on -parallel 16 "${integration[@]}"
    else
      fail "integration tests: no database"
    fi
    full && run go build -o /dev/null ./...
    cd "$ROOT" || exit 1
  fi

  if full; then
    step "spec"
    # Routes against the spec: TestRoutesMatchTheSpec, in the Go tests above.
    # The generated Go must be what the committed spec produces.
    (cd backend && go generate ./internal/httpapi) || fail "generating Go from the spec"
    git diff --quiet -- backend/internal/httpapi/api.gen.go ||
      fail "backend/internal/httpapi/api.gen.go differs from the spec: run go generate ./internal/httpapi and commit it"
  fi
}

# area_engine checks and tests the rating engine.
area_engine() {
  step "engine"
  if need uv "the engine"; then
    cd "$ROOT/engine" || exit 1
    run uv sync --frozen --quiet
    if full; then
      run uv run --frozen ruff check .
      run uv run --frozen ruff format --check .
      run uv run --frozen mypy
    fi
    # No skip without a database: the tests fail on a missing TEST_DATABASE_URL.
    start_test_db || fail "engine tests: no database"
    need go "the engine tests' database: the load job applies its migrations"
    if [ "$SLOW" = 1 ]; then
      run uv run --frozen pytest -q
    else
      run uv run --frozen pytest -q -m "not slow"
      not_covered+=("engine: slow tests (run with --slow; CI runs them on main)")
    fi
    cd "$ROOT" || exit 1
  fi
}

# area_web checks, tests and builds the sites, and tests the workers in infra/.
area_web() {
  step "web"
  if need corepack "the web workspace"; then
    cd "$ROOT/web" || exit 1
    export COREPACK_ENABLE_DOWNLOAD_PROMPT=0
    # The workspace scripts call pnpm by name, so it must be on PATH, not only `corepack pnpm`.
    shims=$(mktemp -d)
    corepack enable --install-directory "$shims" pnpm && export PATH="$shims:$PATH"
    run corepack pnpm install --frozen-lockfile --silent
    if full; then
      run corepack pnpm --filter @ttac/shared gen:api
      git diff --quiet -- shared/api ||
        fail "web/shared/api differs from the spec: run pnpm --filter @ttac/shared gen:api and commit it"
      run corepack pnpm lint
      run corepack pnpm check
      # A page restyling a shared piece is a warning for the person to decide on (AGENTS.md, Web); it never fails.
      run bash "$ROOT/checks/shared-look.test.sh"
      node "$ROOT/checks/shared-look.mjs" "$ROOT/web"
    fi
    run corepack pnpm test
    if full; then
      run corepack pnpm build
      for site in site admin; do
        [ -f "$site/dist/index.html" ] || fail "$site: the build produced no dist/index.html"
        [ -f "$site/dist/_headers" ] || fail "$site: _headers did not reach the output root"
        grep -q '^  Content-Security-Policy:' "$site/dist/_headers" 2>/dev/null || fail "$site: _headers sets no CSP"
        grep -q 'csp-inline\.mjs dist' "$site/package.json" || fail "$site: its build no longer runs checks/csp-inline.mjs"
        want=$(cat "$site/.node-version" 2>/dev/null)
        have=$(node --version | sed 's/^v\([0-9]*\).*/\1/')
        [ "$want" = "$have" ] || fail "$site/.node-version says '$want' but this is Node $have"
      done
    fi
    # The Access OIDC worker has its own npm lockfile; wrangler is dev-only.
    cd "$ROOT/infra/access-oidc" || exit 1
    run npm ci --omit=dev --ignore-scripts --no-audit --no-fund --silent
    run npm test
    # The build notifier's and the mail forwarder's tests need nothing installed.
    cd "$ROOT/infra/build-notifier" || exit 1
    run npm test
    cd "$ROOT/infra/mail-forward" || exit 1
    run npm test
    cd "$ROOT" || exit 1
  fi
}

# area_checks runs the repo checks in checks/ and the linters of workflows and scripts.
area_checks() {
  full || return 0
  step "checks"
  run bash checks/comment-density.sh
  run bash checks/no-raw-html.sh
  run bash checks/colour-tokens.test.sh
  run bash checks/colour-tokens.sh
  run bash checks/secret-scan.test.sh
  run bash checks/secret-scan.sh --all
  # deploy/'s checks render its overlays, as Flux does.
  deploy_tools=0
  if need kustomize "deploy/'s checks" && need yq "deploy/'s checks"; then
    deploy_tools=1
    run bash checks/deploy-env-strings.test.sh
    run bash checks/deploy-env-strings.sh
    run bash checks/deploy-overlays.test.sh
    run bash checks/deploy-overlays.sh
    run bash checks/deploy-current.test.sh
  fi
  run bash checks/ci-changes.test.sh
  run bash checks/dco.test.sh
  if [ "${GITHUB_EVENT_NAME:-}" = pull_request ]; then
    run bash checks/dco.sh "${PR_BASE_SHA:-}" "${PR_HEAD_SHA:-}" "${PR_AUTHOR_ASSOCIATION:-}" "${PR_AUTHOR_LOGIN:-}"
  else
    not_covered+=("sign-offs on an outsider's pull request (checks/dco.sh): CI checks each pull request")
  fi
  if need jq "the engine's golden hashes and the image digests"; then
    run bash checks/engine-golden.test.sh
    run bash checks/engine-golden.sh
  fi
  # The digests and pins are read from deploy/'s rendered overlays, so they wait for kustomize (failed above).
  if [ "$deploy_tools" = 1 ]; then
    run bash checks/verify-digests.test.sh
    # Locally, red means something to fix here: a gh login that cannot read our packages leaves our images to CI.
    # The API names the token's scopes in a header; a login it refuses has none.
    if [ -z "${CI:-}" ] && [ -z "${GITHUB_TOKEN:-}" ] &&
      ! [[ $(gh api -i user 2>/dev/null | tr -d '\r' | sed -n 's/^x-oauth-scopes: *//Ip') =~ (read|write):packages ]]; then
      run bash checks/verify-digests.sh --skip-own
      not_covered+=("our own GHCR images' digests: your gh login cannot read them (gh auth refresh -s read:packages); CI checks them")
    else
      run bash checks/verify-digests.sh
    fi
    # deploy/ and deploy/dev are pinned together, so main pushed to dev runs main's images.
    target=${GITHUB_BASE_REF:-${GITHUB_REF_NAME:-$(git rev-parse --abbrev-ref HEAD)}}
    source=${GITHUB_HEAD_REF:-$target}
    if [ -z "${CI:-}" ] && [ "$source" != main ] && [ "$source" != dev ]; then
      # A branch's images are built by CI (the images label), so its pins cannot be brought up to date here.
      not_covered+=("deploy/ and deploy/dev pins built from this branch's code: CI checks them; pin the images the images label builds")
    elif [ "$target" = dev ]; then
      # A trial on dev pins only deploy/dev; deploy/ keeps main's images until the trial reaches main.
      run bash checks/deploy-current.sh deploy/dev
    else
      run bash checks/deploy-current.sh
      run bash checks/deploy-current.sh deploy/dev
    fi
  fi

  step "workflows"
  if need actionlint "the GitHub workflows" && need zizmor "the GitHub workflows' and Dependabot's security"; then
    run actionlint .github/workflows/*.yml
    # Strict, or a dependabot.yml that fails GitHub's schema is skipped with a warning.
    run zizmor --quiet --strict-collection .github
  fi

  step "powershell"
  # The Windows twins run only on a manual Windows job; parsing them here is the cheap net.
  if need pwsh "the PowerShell scripts"; then
    # Parsing needs no locale data, and the CI image has no libicu.
    run env DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1 pwsh -NoProfile -File checks/ps-parse.ps1
  fi

  step "shell"
  if need shellcheck "the shell scripts"; then
    run shellcheck scripts/*.sh checks/*.sh frames/*.sh .githooks/*
  fi

  if [ -z "${CI:-}" ]; then
    step "git hooks"
    if [ "$(git config core.hooksPath)" = .githooks ]; then
      echo "  enabled"
    else
      fail "git hooks are not enabled: git config core.hooksPath .githooks"
    fi
  fi
}

# save writes its items to a file, a NUL after each: an item can span lines.
save() {
  local file=$1
  shift
  : >"$file"
  [ $# = 0 ] || printf '%s\0' "$@" >>"$file"
}

# alone runs one area in a shell of its own and saves its three lists in $results.
alone() {
  failed=() not_covered=()
  "area_$1"
  end_step
  save "$results/$1.timings" "${timings[@]}"
  save "$results/$1.not-covered" "${not_covered[@]}"
  save "$results/$1.failed" "${failed[@]}"
}

# stop_areas stops every area still running, and all it started: first as Ctrl-C would, so tests clean up.
stop_areas() {
  local pid
  for pid in "${pids[@]}"; do kill -INT -- "-$pid" 2>/dev/null; done
  sleep 2
  for pid in "${pids[@]}"; do kill -- "-$pid" 2>/dev/null; done
}

areas=(go engine web checks)
[ -n "$ONLY" ] && areas=("$ONLY")
# A developer's run leaves out what CI's jobs would for this branch: an area it does not touch, the store's tests.
if [ -z "$ONLY" ] && [ "$ALL" = 0 ] && [ -z "${CI:-}" ] && touched=$(bash scripts/ci-changes.sh --local); then
  areas=()
  for a in go engine web; do
    if grep -qx "$a=false" <<<"$touched"; then
      not_covered+=("$a: this branch changes nothing its checks read (--all runs it; CI runs it on main and dev)")
    else
      areas+=("$a")
    fi
  done
  areas+=(checks)
  grep -qx "store=false" <<<"$touched" && export STORE_TESTS=${STORE_TESTS:-false}
fi
at_once=""
if [ "$SERIAL" = 1 ] || [ "${#areas[@]}" = 1 ]; then
  for a in "${areas[@]}"; do "area_$a"; done
  end_step
else
  # Each area runs in a shell of its own, which leaves its output and its three lists in $results.
  at_once=" (the areas ran at once)"
  results=$(mktemp -d)
  # The Go and engine tests share one Postgres, started before either asks for it.
  case " ${areas[*]} " in *" go "* | *" engine "*) start_test_db || true ;; esac
  printf '\033[1mrunning %s at once:\033[0m the output of each follows when it has finished\n' "${areas[*]}"
  pids=()
  trap 'stop_areas; exit 130' INT TERM
  # With job control each area is a process group of its own, which stop_areas can stop whole.
  set -m
  for a in "${areas[@]}"; do
    alone "$a" >"$results/$a.log" 2>&1 </dev/null &
    pids+=($!)
  done
  set +m
  for i in "${!areas[@]}"; do
    a=${areas[$i]}
    wait "${pids[$i]}"
    cat "$results/$a.log"
    if [ -f "$results/$a.failed" ]; then
      mapfile -d '' -t -O "${#timings[@]}" timings <"$results/$a.timings"
      mapfile -d '' -t -O "${#not_covered[@]}" not_covered <"$results/$a.not-covered"
      mapfile -d '' -t -O "${#failed[@]}" failed <"$results/$a.failed"
    else
      fail "$a: stopped before its end"
    fi
  done
  rm -rf "$results"
fi

printf '\n\033[1mTime:\033[0m\n'
printf '%s\n' "${timings[@]}"
printf '%4ds  in all%s\n' "$SECONDS" "$at_once"

[ -n "$ONLY" ] && not_covered+=("every area but '$ONLY': each runs in its own CI job")
printf '\n\033[1mNot covered here:\033[0m\n'
for item in "${not_covered[@]}" \
  "Cloudflare's own Workers build (check its build log after a merge to main)" \
  "container images: built by the CI image jobs, not by this script" \
  "gitleaks and semgrep: steps of CI's checks job, after this script"; do
  echo "  - $item"
done

if [ "${#failed[@]}" -gt 0 ]; then
  printf '\n\033[31m%d step(s) FAILED:\033[0m\n' "${#failed[@]}"
  printf '  - %s\n' "${failed[@]}"
  exit 1
fi
printf '\n\033[32mall steps passed\033[0m\n'
