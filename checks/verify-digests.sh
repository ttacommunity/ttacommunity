#!/usr/bin/env bash
# Ask each registry whether every pinned image digest in the repo exists, and is its tag's image when it is ours.
# The cluster pulls by digest, so a digest left behind by its tag runs old code, and an invented one looks real.
# Private GHCR images use GITHUB_TOKEN when it is set (CI), and otherwise the local gh login, if there is one.
# A reference its registry confirmed in the last week is not asked for again
# on this machine; CI keeps no such record and asks every time.
# Usage: checks/verify-digests.sh [--skip-own]   (--skip-own lists our own GHCR images as not checked)
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1
skip_own=0
case ${1:-} in
  --skip-own) skip_own=1 ;;
  "") ;;
  *) echo "verify-digests: unknown argument: $1" >&2; exit 64 ;;
esac

GHCR_TOKEN=${GITHUB_TOKEN:-}
if [ -z "$GHCR_TOKEN" ] && command -v gh >/dev/null 2>&1; then
  GHCR_TOKEN=$(gh auth token --hostname github.com 2>/dev/null) || GHCR_TOKEN=""
fi

command -v curl >/dev/null 2>&1 || { echo "verify-digests: curl is required" >&2; exit 1; }
command -v jq >/dev/null 2>&1 || { echo "verify-digests: jq is required" >&2; exit 1; }

ACCEPT='application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json'
ACCEPT="$ACCEPT,application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.v2+json"

# own_tag reports whether reference $1 is an image of ours pinned with a tag.
own_tag() {
  [[ $1 == ghcr.io/ttacommunity/*:*@* ]]
}

# answer prints the HTTP status a registry gives for image reference $1 (by its tag when own_tag), and the digest it names.
answer() {
  local ref=$1 name manifest registry repo host url headers realm service token
  local auth=()
  name=${ref%@*}; manifest=${ref#*@}
  if own_tag "$ref"; then manifest=${name##*:}; fi
  name=${name%:*}
  case ${name%%/*} in
    *.*|*:*|localhost) registry=${name%%/*}; repo=${name#*/} ;;
    *) registry=docker.io; repo=$name; [[ $repo == */* ]] || repo="library/$repo" ;;
  esac
  host=$registry; [ "$registry" = docker.io ] && host="registry-1.docker.io"
  url="https://$host/v2/$repo/manifests/$manifest"

  headers=$(curl -sSI --max-time 25 -H "Accept: $ACCEPT" "$url")
  if printf '%s' "$headers" | grep -qi '^HTTP/[0-9.]* 401'; then
    realm=$(printf '%s' "$headers" | tr -d '\r' | sed -n 's/^[Ww]ww-[Aa]uthenticate:.*realm="\([^"]*\)".*/\1/p')
    service=$(printf '%s' "$headers" | tr -d '\r' | sed -n 's/^[Ww]ww-[Aa]uthenticate:.*service="\([^"]*\)".*/\1/p')
    if [ "$registry" = ghcr.io ] && [ -n "$GHCR_TOKEN" ]; then
      auth=(-u "token:$GHCR_TOKEN")
    fi
    token=$(curl -sS --max-time 25 "${auth[@]}" "$realm?scope=repository:$repo:pull&service=$service" |
      jq -r '.token // .access_token // empty')
    [ -n "$token" ] && headers=$(curl -sSI --max-time 25 -H "Accept: $ACCEPT" -H "Authorization: Bearer $token" "$url")
  fi
  printf '%s' "$headers" | tr -d '\r' | awk 'NR == 1 { code = $2 } tolower($1) == "docker-content-digest:" { digest = $2 } END { print code, digest }'
}

mapfile -t sources < <(git ls-files -co --exclude-standard |
  grep -E '(^|/)(Dockerfile|docker-compose\.yml|\.ko\.yaml)$|^\.github/workflows/|^deploy/|^scripts/')
# A kustomization's images set the tag and digest on lines of their own, so deploy/'s overlays are read rendered.
rendered=""
for kustomization in $(git ls-files -co --exclude-standard 'deploy/*kustomization.yaml'); do
  if ! out=$(kustomize build "$(dirname "$kustomization")"); then
    echo "verify-digests: kustomize could not render $(dirname "$kustomization")" >&2
    exit 1
  fi
  rendered+=$out$'\n'
done
refs=$(grep -hoE '[a-z0-9][a-z0-9./_-]*(:[A-Za-z0-9._-]+)?@sha256:[0-9a-f]{64}' "${sources[@]}" - <<<"$rendered" | sort -u)
if [ -z "$refs" ]; then
  echo "verify-digests: found no pinned references, which is itself suspicious" >&2
  exit 1
fi

# confirmed holds "<when> <reference>" for each reference a registry answered 200 for, when in seconds.
confirmed=${VERIFIED_DIGESTS:-${XDG_CACHE_HOME:-$HOME/.cache}/ttacommunity/verified-digests}
[ -z "${CI:-}" ] || confirmed=""
week_ago=$(($(date +%s) - 7 * 86400))
# remembered reports whether reference $1 was confirmed within the week.
remembered() {
  [ -n "$confirmed" ] && [ -f "$confirmed" ] &&
    awk -v ref="$1" -v since="$week_ago" '$2 == ref && $1 >= since { found = 1 } END { exit !found }' "$confirmed"
}

problems=0; checked=0; skipped=0; known=0
while IFS= read -r ref; do
  if [ "$skip_own" = 1 ] && [[ $ref == ghcr.io/ttacommunity/* ]]; then
    printf '  NOT CHECKED  %s\n' "$ref"
    skipped=$((skipped + 1))
    continue
  fi
  checked=$((checked + 1))
  if remembered "$ref"; then
    printf '  ok       %s (confirmed within the week)\n' "$ref"
    known=$((known + 1))
    continue
  fi
  read -r code digest <<<"$(answer "$ref")"
  # A rate limit, a server error or no answer is asked again once, a few seconds later.
  if [[ -z $code || $code == 429 || $code == 5?? ]]; then
    sleep 5
    read -r code digest <<<"$(answer "$ref")"
  fi
  if [ "$code" = 200 ] && own_tag "$ref" && [ "$digest" != "${ref#*@}" ]; then
    tag=${ref%@*}; tag=${tag##*:}
    printf '  WRONG    %s\n           %s is %s: pin that digest, or the tag this one was built as\n' "$ref" "$tag" "${digest:-an image the registry gave no digest for}"
    problems=$((problems + 1))
    continue
  fi
  case $code in
    200) printf '  ok       %s\n' "$ref"
         if [ -n "$confirmed" ]; then
           mkdir -p "$(dirname "$confirmed")" && echo "$(date +%s) $ref" >>"$confirmed"
         fi ;;
    404) printf '  MISSING  %s\n           if any part was typed rather than resolved, it is invented\n' "$ref"
         case $ref in ghcr.io/*) printf '           (GHCR also says 404 to a token that cannot read the package: gh auth refresh -s read:packages)\n' ;; esac
         problems=$((problems + 1)) ;;
    *)   printf '  ?        %s\n           registry said "%s"; NOT treated as a pass\n' "$ref" "$code"
         problems=$((problems + 1)) ;;
  esac
done <<<"$refs"

if [ "$problems" -gt 0 ]; then
  echo "verify-digests: $problems of $checked reference(s) did not resolve, or not to their tag's image" >&2
  exit 1
fi
# The record keeps only what this run saw confirmed, so it never grows.
if [ -n "$confirmed" ] && [ -f "$confirmed" ]; then
  kept=$(awk -v since="$week_ago" 'NR == FNR { now[$0] = 1; next } $1 >= since && ($2 in now) && !seen[$2]++' <(printf '%s\n' "$refs") "$confirmed")
  printf '%s\n' "$kept" >"$confirmed"
fi
echo "  verify-digests: all $checked reference(s) checked resolve ($known confirmed within the week, not asked again); $skipped of our own not checked"
