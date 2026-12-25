#!/usr/bin/env bash
# Tests checks/verify-digests.sh in a throwaway repo pinning one image, against a stand-in curl that answers each
# request with the next status in its list (the last one repeating) and counts the requests.
set -uo pipefail

# shellcheck source=checks/testlib.sh
. "$(dirname "$0")/testlib.sh"
testlib_start verify-digests.test

dir=$work/repo
mkdir -p "$dir/checks" "$dir/deploy" "$work/bin"
cp checks/verify-digests.sh "$dir/checks/"
echo "image: registry.example.invalid/team/app@sha256:$(printf '%064d' 0)" >"$dir/deploy/app.yaml"
git -C "$dir" init -q
git -C "$dir" add -A

cat >"$work/bin/curl" <<'EOF'
#!/usr/bin/env bash
n=$(($(cat "$CALLS" 2>/dev/null || echo 0) + 1))
echo "$n" >"$CALLS"
read -ra codes <<<"$CODES"
i=$((n <= ${#codes[@]} ? n - 1 : ${#codes[@]} - 1))
printf 'HTTP/2 %s\r\n\r\n' "${codes[$i]}"
EOF
printf '#!/bin/sh\n' >"$work/bin/sleep"
chmod +x "$work/bin/curl" "$work/bin/sleep"

# case: name, the statuses the registry gives in turn, the exit wanted, the requests wanted.
cases=(
  "found|200|0|1"
  "not-found-is-not-retried|404 200|1|1"
  "rate-limited-then-found|429 200|0|2"
  "server-error-then-found|503 200|0|2"
  "server-error-twice|502 502 200|1|2"
)

# Each run keeps its record of confirmed references in a file of the test's own, away from the user's.
export VERIFIED_DIGESTS=$work/verified
for c in "${cases[@]}"; do
  IFS='|' read -r name codes want calls <<<"$c"
  rm -f "$work/calls" "$VERIFIED_DIGESTS"
  out=$(cd "$dir" && PATH="$work/bin:$PATH" CODES=$codes CALLS=$work/calls GITHUB_TOKEN=unused bash checks/verify-digests.sh 2>&1)
  got=$?
  made=$(cat "$work/calls" 2>/dev/null || echo 0)
  if [ "$got" -ne "$want" ]; then
    fail "$name: exit = $got, want $want; output: $out"
  elif [ "$made" -ne "$calls" ]; then
    fail "$name: requests = $made, want $calls; output: $out"
  fi
done

# A reference its registry confirmed is not asked for again within a week; a missing one always is, and CI
# keeps no record. case: name, the record's age in days before the second run ("" to leave it), CI, the first
# run's statuses, the requests the second run should make.
ref="registry.example.invalid/team/app@sha256:$(printf '%064d' 0)"
again=(
  "confirmed-is-remembered|||200|0"
  "confirmed-eight-days-ago-is-asked-again|8||200|1"
  "missing-is-asked-again|||404|1"
  "ci-keeps-no-record||1|200|1"
)
for c in "${again[@]}"; do
  IFS='|' read -r name age ci codes calls <<<"$c"
  rm -f "$VERIFIED_DIGESTS"
  (cd "$dir" && PATH="$work/bin:$PATH" CODES=$codes CALLS=$work/calls CI=$ci GITHUB_TOKEN=unused bash checks/verify-digests.sh >/dev/null 2>&1)
  [ -z "$age" ] || echo "$(($(date +%s) - age * 86400)) $ref" >"$VERIFIED_DIGESTS"
  rm -f "$work/calls"
  out=$(cd "$dir" && PATH="$work/bin:$PATH" CODES=$codes CALLS=$work/calls CI=$ci GITHUB_TOKEN=unused bash checks/verify-digests.sh 2>&1)
  made=$(cat "$work/calls" 2>/dev/null || echo 0)
  [ "$made" -eq "$calls" ] || fail "$name: the second run made $made requests, want $calls; output: $out"
done
rm -f "$VERIFIED_DIGESTS"

# A pin set in a kustomization's images, with the tag and digest on lines of their own, is checked as rendered.
ln -s "$(mise which kustomize 2>/dev/null || command -v kustomize)" "$work/bin/kustomize"
dir=$work/overlay
mkdir -p "$dir/checks" "$dir/deploy"
cp checks/verify-digests.sh "$dir/checks/"
printf 'apiVersion: v1\nkind: Pod\nmetadata:\n  name: app\nspec:\n  containers:\n    - name: app\n      image: registry.example.invalid/team/app\n' >"$dir/deploy/pod.yaml"
printf 'resources: [pod.yaml]\nimages:\n  - name: registry.example.invalid/team/app\n    newTag: v1\n    digest: sha256:%064d\n' 0 >"$dir/deploy/kustomization.yaml"
git -C "$dir" init -q
git -C "$dir" add -A
rm -f "$work/calls"
out=$(cd "$dir" && PATH="$work/bin:$PATH" CODES=200 CALLS=$work/calls GITHUB_TOKEN=unused bash checks/verify-digests.sh 2>&1)
got=$?
want_ref="registry.example.invalid/team/app:v1@sha256:$(printf '%064d' 0)"
if [ "$got" -ne 0 ] || ! grep -qF "ok       $want_ref" <<<"$out"; then
  fail "kustomization-pin: exit = $got, want 0 with $want_ref checked; output: $out"
fi

# Our own image's tag names the commit it was built from, so the pinned digest must be that tag's image. Another
# registry's tag may move on. case: name, the image pinned, the digest its tag names now ("" for none given),
# the status, the exit wanted, text the output must hold.
pinned=$(printf '%064d' 0)
other=$(printf '%064d' 1)
own=ghcr.io/ttacommunity/ttacommunity/api:sha-1234abcd
cat >"$work/bin/curl" <<'EOF'
#!/usr/bin/env bash
url=${*: -1}
case $url in
  *@sha256:* | */sha256:*) digest=sha256:${url##*sha256:} ;;
  *) digest=${TAG_DIGEST:+sha256:$TAG_DIGEST} ;;
esac
printf 'HTTP/2 %s\r\n' "$CODE"
[ -z "$digest" ] || printf 'docker-content-digest: %s\r\n' "$digest"
printf '\r\n'
EOF
tag_cases=(
  "own-tag-is-the-pinned-image|$own|$pinned|200|0|ok       $own@sha256:$pinned"
  "own-tag-is-another-image|$own|$other|200|1|sha-1234abcd is sha256:$other"
  "own-tag-gives-no-digest|$own||200|1|WRONG"
  "own-tag-does-not-exist|$own|$pinned|404|1|MISSING"
  "another-registrys-tag-moved|registry.example.invalid/team/app:v1|$other|200|0|ok       registry.example.invalid/team/app:v1"
)
dir=$work/repo
for c in "${tag_cases[@]}"; do
  IFS='|' read -r name image digest code want text <<<"$c"
  rm -f "$VERIFIED_DIGESTS"
  echo "image: $image@sha256:$pinned" >"$dir/deploy/app.yaml"
  out=$(cd "$dir" && PATH="$work/bin:$PATH" TAG_DIGEST=$digest CODE=$code GITHUB_TOKEN=unused bash checks/verify-digests.sh 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$name: exit = $got, want $want; output: $out"
  elif ! grep -qF "$text" <<<"$out"; then
    fail "$name: output lacks '$text'; output: $out"
  fi
done

testlib_finish
