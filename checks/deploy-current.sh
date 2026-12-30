#!/usr/bin/env bash
# Fail when an overlay runs one of our images built from older code than HEAD's, or one without a pin.
# Each pin's tag names the commit it was built from (sha-<commit>); the code
# that image is built from must be the same at that commit and at HEAD.
# Usage: checks/deploy-current.sh [deploy | deploy/dev]   (dev's pins, kept with deploy/'s)
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

dir=${1:-deploy}
case $dir in
  deploy | deploy/dev) ;;
  *) echo "deploy-current: checks deploy or deploy/dev, not '$dir'" >&2; exit 64 ;;
esac

registry='ghcr.io/ttacommunity/ttacommunity'

# sources lists the paths image $1 is built from, one a line. Go never builds a _test.go file into a binary.
sources() {
  case $1 in
    api | load | sync) printf '%s\n' backend ':(exclude,glob)backend/**/*_test.go' ;;
    engine) printf '%s\n' engine scripts/engine-image.sh ;;
    frames) printf '%s\n' frames scripts/frames-image.sh ;;
    *) return 1 ;;
  esac
}

# tools lists the mise.toml tools image $1's build installs (.github/workflows/images.yml).
tools() {
  case $1 in
    api | load | sync) echo "go ko crane" ;;
    engine | frames) echo "uv crane" ;;
  esac
}

# tool_pins prints mise.toml's lines for the tools $2 at commit $1.
tool_pins() {
  git show "$1:mise.toml" | grep -E "^(${2// /|}) = "
}

if ! rendered=$(kustomize build "$dir"); then
  echo "deploy-current: kustomize could not render $dir" >&2
  exit 1
fi
mapfile -t pins < <(grep -oE "$registry/[a-z-]+:sha-[0-9a-f]+" <<<"$rendered" | sort -u)
if [ ${#pins[@]} -eq 0 ]; then
  echo "deploy-current: found no pinned image of ours in $dir/" >&2
  exit 1
fi

failed=0
while IFS= read -r image; do
  echo "  $image has no sha- tag: pin it in $dir/kustomization.yaml's images" >&2
  failed=1
done < <(grep -oE "image: $registry/[a-z-]+(:[^s@ ][^@ ]*)?(@|\$)" <<<"$rendered" | sed -E 's/^image: //; s/@$//' | sort -u)
for pin in "${pins[@]}"; do
  name=${pin#"$registry"/}; name=${name%%:*}
  commit=${pin##*:sha-}
  if ! sources "$name" >/dev/null; then
    echo "  $pin: no sources known for image '$name'; add it to checks/deploy-current.sh" >&2
    failed=1; continue
  fi
  if ! git cat-file -e "$commit^{commit}" 2>/dev/null && [ "$(git rev-parse --is-shallow-repository)" = true ]; then
    git fetch --quiet --unshallow 2>/dev/null || true
  fi
  if ! git cat-file -e "$commit^{commit}" 2>/dev/null; then
    echo "  $pin: commit $commit is not in this repository" >&2
    failed=1; continue
  fi
  mapfile -t paths < <(sources "$name")
  if ! git diff --quiet "$commit" HEAD -- "${paths[@]}"; then
    echo "  $pin: built from $commit, but ${paths[*]} changed since. Rebuild the image and pin it" >&2
    failed=1
  elif [ "$(tool_pins "$commit" "$(tools "$name")")" != "$(tool_pins HEAD "$(tools "$name")")" ]; then
    echo "  $pin: built from $commit, but its tools ($(tools "$name")) changed in mise.toml since. Rebuild the image and pin it" >&2
    failed=1
  fi
done

if [ "$failed" -ne 0 ]; then
  echo "deploy-current: $dir/ is out of step with its code" >&2
  exit 1
fi
echo "deploy-current: ${#pins[@]} pinned image(s) built from HEAD's code"
