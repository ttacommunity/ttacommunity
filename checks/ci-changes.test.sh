#!/usr/bin/env bash
# Tests scripts/ci-changes.sh in throwaway git repos: a base commit, then one changed file per case, which must
# turn on exactly the CI areas named.
set -uo pipefail

# shellcheck source=checks/testlib.sh
. "$(dirname "$0")/testlib.sh"
testlib_start ci-changes.test

# case: name, the file changed after the base (- for no base commit given), the areas that must run.
cases=(
  "no-base-runs-everything|-|go engine web store"
  "store-code|backend/internal/store/x.go|go store"
  "other-go-code|backend/internal/httpapi/x.go|go"
  "go-dependencies|backend/go.sum|go store"
  "a-migration|backend/migrations/ratings/00099_x.sql|go engine store"
  "the-dev-copys-sql|scripts/dev-copy.sql|go store"
  "ratingdelta-cases|backend/internal/ratingdelta/testdata/x.json|go engine"
  "the-spec|backend/api/openapi.yaml|go web"
  "engine-code|engine/src/x.py|engine"
  "web-code|web/site/src/x.ts|web"
  "the-csp-check|checks/csp-inline.mjs|web"
  "the-shared-look-check|checks/shared-look.mjs|web"
  "the-shared-look-checks-test|checks/shared-look.test.sh|web"
  "a-worker|infra/mail-forward/x.js|web"
  "tool-versions|mise.toml|go engine web store"
  "ci-itself|scripts/ci.sh|go engine web store"
  "the-path-filter|scripts/ci-changes.sh|go engine web store"
  "installing-mise|scripts/install-mise.sh|go engine web store"
  "the-workflow|.github/workflows/ci.yml|go engine web store"
  "another-workflow|.github/workflows/images.yml|"
  "docs|docs/architecture.md|"
  "another-check|checks/dco.sh|"
  "a-name-that-only-starts-alike|backend-notes.md|"
)

for c in "${cases[@]}"; do
  IFS='|' read -r name file want <<<"$c"
  dir=$work/$name
  mkdir -p "$dir/scripts"
  cp scripts/ci-changes.sh "$dir/scripts/"
  git -C "$dir" init -q
  git -C "$dir" add -A
  commit_in "$dir" -m base
  base=$(git -C "$dir" rev-parse HEAD)
  if [ "$file" = - ]; then
    base=""
  else
    mkdir -p "$dir/$(dirname "$file")"
    echo "# change" >>"$dir/$file"
    git -C "$dir" add -A
    commit_in "$dir" -m change
  fi
  if ! out=$(bash "$dir/scripts/ci-changes.sh" ${base:+"$base"} 2>&1); then
    fail "$name: exit not 0; output: $out"
    continue
  fi
  got=$(sed -n 's/=true$//p' <<<"$out" | paste -sd' ' -)
  [ "$got" = "$want" ] || fail "$name: areas = '$got', want '$want'; output: $out"
done

# A file moved out of an area changes the area it left.
dir=$work/moved-out
mkdir -p "$dir/scripts" "$dir/backend" "$dir/docs"
cp scripts/ci-changes.sh "$dir/scripts/"
echo "package x" >"$dir/backend/x.go"
git -C "$dir" init -q
git -C "$dir" add -A
commit_in "$dir" -m base
base=$(git -C "$dir" rev-parse HEAD)
git -C "$dir" mv backend/x.go docs/x.go
commit_in "$dir" -m move
got=$(bash "$dir/scripts/ci-changes.sh" "$base" 2>&1 | sed -n 's/=true$//p' | paste -sd' ' -)
[ "$got" = go ] || fail "moved-out: areas = '$got', want 'go'"

# --local, in a developer's checkout. case: name, the branch, whether origin/main is known, how the file changes
# (commit, edit a tracked file, new and untracked, none), the file, the areas that must run.
local_cases=(
  "a-commit-on-a-branch|topic|y|commit|web/site/src/x.ts|web"
  "an-uncommitted-edit|topic|y|edit|engine/src/x.py|engine"
  "a-new-file|topic|y|new|backend/internal/store/x.go|go store"
  "nothing-changed|topic|y|none|-|"
  "on-main-everything|main|y|none|-|go engine web store"
  "on-dev-everything|dev|y|none|-|go engine web store"
  "no-origin-main-everything|topic|n|commit|docs/x.md|go engine web store"
)
for c in "${local_cases[@]}"; do
  IFS='|' read -r name branch origin how file want <<<"$c"
  dir=$work/local-$name
  mkdir -p "$dir/scripts" "$dir/engine/src"
  cp scripts/ci-changes.sh "$dir/scripts/"
  echo "# base" >"$dir/engine/src/x.py"
  git -C "$dir" init -q
  git -C "$dir" add -A
  commit_in "$dir" -m base
  git -C "$dir" branch -M "$branch"
  [ "$origin" = n ] || git -C "$dir" update-ref refs/remotes/origin/main HEAD
  if [ "$how" != none ]; then
    mkdir -p "$dir/$(dirname "$file")"
    echo "# change" >>"$dir/$file"
  fi
  if [ "$how" = commit ]; then
    git -C "$dir" add -A
    commit_in "$dir" -m change
  fi
  if ! out=$(bash "$dir/scripts/ci-changes.sh" --local 2>&1); then
    fail "local $name: exit not 0; output: $out"
    continue
  fi
  got=$(sed -n 's/=true$//p' <<<"$out" | paste -sd' ' -)
  [ "$got" = "$want" ] || fail "local $name: areas = '$got', want '$want'; output: $out"
done

testlib_finish
