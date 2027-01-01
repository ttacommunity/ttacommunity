#!/usr/bin/env bash
# Print which CI areas a change reaches, as area=true|false lines for $GITHUB_OUTPUT.
# With no base commit (main, dev, schedules, manual runs) every area runs.
#
# Usage: scripts/ci-changes.sh [base commit]
#        scripts/ci-changes.sh --local   a developer's checkout: what the branch, the working tree and its new
#                                        files change since the branch left origin/main
set -euo pipefail

cd "$(dirname "$0")/.." || exit 1

base=${1:-}
local=0
if [ "$base" = --local ]; then
  # On main or dev, or with no origin/main to compare with, every area runs.
  local=1
  base=""
  branch=$(git rev-parse --abbrev-ref HEAD)
  if [ "$branch" != main ] && [ "$branch" != dev ]; then
    base=$(git merge-base origin/main HEAD 2>/dev/null) || base=""
  fi
fi
common='^(mise\.toml|scripts/ci\.sh|scripts/ci-changes\.sh|scripts/install-mise\.sh|\.github/workflows/ci\.yml)$'
declare -A paths=(
  [go]='^(backend/|scripts/dev-copy\.sql$)'
  # The engine's tests apply the migrations and share cases with the Go port.
  [engine]='^(engine/|backend/migrations/|backend/internal/ratingdelta/testdata/)'
  # The TS types are generated from the spec; the infra workers' tests run here too.
  [web]='^(web/|backend/api/openapi\.yaml$|checks/(csp-inline\.mjs|shared-look\.(mjs|test\.sh))$|infra/)'
  # The store's integration tests: other packages test against stand-ins, so only these paths can break them.
  # They run the dev copy's SQL.
  [store]='^(backend/(internal/store/|migrations/|go\.(mod|sum)$)|scripts/dev-copy\.sql$)'
)

# Without --no-renames a file moved out of an area is listed only under its new name.
if [ -z "$base" ]; then
  changed=""
elif [ "$local" = 1 ]; then
  changed=$(git diff --no-renames --name-only "$base"; git ls-files --others --exclude-standard)
else
  git cat-file -e "$base^{commit}" 2>/dev/null || git fetch --quiet --depth=1 origin "$base"
  changed=$(git diff --no-renames --name-only "$base" HEAD)
fi

for area in go engine web store; do
  if [ -z "$base" ] || grep -qE -e "${paths[$area]}" -e "$common" <<<"$changed"; then
    echo "$area=true"
  else
    echo "$area=false"
  fi
done
