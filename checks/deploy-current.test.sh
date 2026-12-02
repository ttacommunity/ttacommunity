#!/usr/bin/env bash
# Tests checks/deploy-current.sh in throwaway git repos: images pinned at one commit, then one change
# per case, which must leave the pins current or make the named image out of step.
set -uo pipefail

# shellcheck source=checks/testlib.sh
. "$(dirname "$0")/testlib.sh"
testlib_start deploy-current.test
check=$root/checks/deploy-current.sh

# kustomize from the repository's tools: mise's shim finds no version inside the throwaway repos.
mkdir -p "$work/bin"
ln -s "$(mise which kustomize 2>/dev/null || command -v kustomize)" "$work/bin/kustomize"
PATH="$work/bin:$PATH"

# repo creates a repo whose deploy/ and deploy/dev/ overlays pin every image at its first commit, and prints its path.
repo() {
  local dir=$work/$1
  mkdir -p "$dir/checks" "$dir/deploy/base" "$dir/deploy/dev" "$dir/backend" "$dir/engine" "$dir/scripts"
  cp "$check" "$dir/checks/"
  printf 'go = "1.0.0"\nko = "1.0.0"\ncrane = "1.0.0"\nuv = "1.0.0"\nyq = "1.0.0"\n' >"$dir/mise.toml"
  echo 'package main' >"$dir/backend/main.go"
  echo 'package main' >"$dir/backend/main_test.go"
  echo 'x = 1' >"$dir/engine/engine.py"
  echo 'echo build' >"$dir/scripts/engine-image.sh"
  git -C "$dir" init -q
  git -C "$dir" add -A
  commit_in "$dir" -m base
  local sha image
  sha=$(git -C "$dir" rev-parse --short=8 HEAD)
  printf 'resources: [pod.yaml]\n' >"$dir/deploy/base/kustomization.yaml"
  printf 'apiVersion: v1\nkind: Pod\nmetadata:\n  name: app\nspec:\n  containers:\n' >"$dir/deploy/base/pod.yaml"
  printf 'resources: [base]\nimages:\n' >"$dir/deploy/kustomization.yaml"
  printf 'resources: [../base]\nimages:\n' >"$dir/deploy/dev/kustomization.yaml"
  for image in engine api load; do
    printf '    - name: %s\n      image: ghcr.io/ttacommunity/ttacommunity/%s\n' "$image" "$image" >>"$dir/deploy/base/pod.yaml"
    printf '  - name: ghcr.io/ttacommunity/ttacommunity/%s\n    newTag: sha-%s\n' "$image" "$sha" |
      tee -a "$dir/deploy/dev/kustomization.yaml" >>"$dir/deploy/kustomization.yaml"
  done
  git -C "$dir" add -A
  commit_in "$dir" -m pin
  echo "$dir"
}

# case: name, the sed run on a file, that file, the exit wanted, the image the output must name (or -).
cases=(
  "nothing-changed|s/^//|mise.toml|0|-"
  "a-tool-no-image-uses|s/^yq = .*/yq = \"2.0.0\"/|mise.toml|0|-"
  "go|s/^go = .*/go = \"2.0.0\"/|mise.toml|1|api"
  "uv|s/^uv = .*/uv = \"2.0.0\"/|mise.toml|1|engine"
  "crane|s/^crane = .*/crane = \"2.0.0\"/|mise.toml|1|api"
  "backend-code|s/main/other/|backend/main.go|1|api"
  "backend-code-load|s/main/other/|backend/main.go|1|load"
  "a-go-test-no-binary-has|s/main/other/|backend/main_test.go|0|-"
  "go-load|s/^go = .*/go = \"2.0.0\"/|mise.toml|1|load"
  "engine-code|s/1/2/|engine/engine.py|1|engine"
)

for c in "${cases[@]}"; do
  IFS='|' read -r name expr file want image <<<"$c"
  dir=$(repo "$name")
  sed -i "$expr" "$dir/$file"
  commit_in "$dir" -am change --allow-empty
  out=$(bash "$dir/checks/deploy-current.sh" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$name: exit = $got, want $want; output: $out"
  elif [ "$image" != - ] && ! grep -q "ttacommunity/$image:sha-.*built from" <<<"$out"; then
    fail "$name: output names no out-of-step $image image; output: $out"
  fi
done

# pin case: name, the sed run on a file of the current repo (SHA is the pins' commit), that file, the directory
# checked (- for the default), the exit wanted, text the output must hold (- for any).
pin_cases=(
  "dev-current|s/^//|deploy/dev/kustomization.yaml|deploy/dev|0|-"
  "dev-bad-pin|s/newTag: .*/newTag: sha-0000000a/|deploy/dev/kustomization.yaml|deploy/dev|1|commit 0000000a is not in this repository"
  "production-leaves-out-dev|s/newTag: .*/newTag: sha-0000000a/|deploy/dev/kustomization.yaml|-|0|-"
  "dev-with-no-pins|/^images:/,\$d|deploy/dev/kustomization.yaml|deploy/dev|1|found no pinned image"
  "a-commit-not-here|s/newTag: .*/newTag: sha-0000000a/|deploy/kustomization.yaml|-|1|commit 0000000a is not in this repository"
  "an-unknown-image|s#ttacommunity/load\$#ttacommunity/worker:sha-SHA#|deploy/base/pod.yaml|-|1|no sources known for image 'worker'"
  "an-image-left-unpinned|/ttacommunity\/api\$/,+1d|deploy/kustomization.yaml|-|1|ghcr.io/ttacommunity/ttacommunity/api has no sha- tag"
  "an-overlay-that-fails|s/^resources:/resourcez:/|deploy/kustomization.yaml|-|1|kustomize could not render deploy"
  "an-unknown-directory|s/^//|deploy/kustomization.yaml|deploy/other|64|checks deploy or deploy/dev"
)

for c in "${pin_cases[@]}"; do
  IFS='|' read -r name expr file target want text <<<"$c"
  dir=$(repo "$name")
  sha=$(git -C "$dir" rev-parse --short=8 HEAD~1)
  sed -i "${expr//SHA/$sha}" "$dir/$file"
  commit_in "$dir" -am more --allow-empty
  args=()
  [ "$target" = - ] || args=("$target")
  out=$(bash "$dir/checks/deploy-current.sh" "${args[@]}" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$name: exit = $got, want $want; output: $out"
  elif [ "$text" != - ] && ! grep -qF "$text" <<<"$out"; then
    fail "$name: output lacks '$text'; output: $out"
  fi
done

testlib_finish
