#!/usr/bin/env bash
# Tests checks/deploy-overlays.sh on an invented base with a production and a dev overlay: unchanged they
# pass, and each case changes one file so that the overlays cross.
set -uo pipefail

# shellcheck source=checks/testlib.sh
. "$(dirname "$0")/testlib.sh"
testlib_start deploy-overlays.test
check=$root/checks/deploy-overlays.sh

# kustomize and yq from the repository's tools: mise's shims find no version inside the throwaway directories.
mkdir -p "$work/bin"
for tool in kustomize yq; do
  ln -s "$(mise which "$tool" 2>/dev/null || command -v "$tool")" "$work/bin/$tool"
done
PATH="$work/bin:$PATH"

# overlays writes the base and both overlays under $1.
overlays() {
  local dir=$1
  mkdir -p "$dir/checks" "$dir/deploy/base" "$dir/deploy/dev"
  cp "$check" "$dir/checks/"
  cat >"$dir/deploy/base/app.yaml" <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  template:
    spec:
      imagePullSecrets:
        - name: ghcr
      containers:
        - name: app
          image: registry.example.invalid/app
          env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: app-db
                  key: url
            - name: ORIGIN
              value: https://api.ttacommunity.org
EOF
  printf 'resources: [app.yaml]\n' >"$dir/deploy/base/kustomization.yaml"
  printf 'resources: [base]\nimages:\n  - name: registry.example.invalid/app\n    newTag: v1\n    digest: sha256:%064d\n' 0 \
    >"$dir/deploy/kustomization.yaml"
  printf 'resources: [../base]\nnameSuffix: -dev\npatches: [{path: patch.yaml}]\nimages:\n  - name: registry.example.invalid/app\n    newTag: v1\n    digest: sha256:%064d\n' 0 \
    >"$dir/deploy/dev/kustomization.yaml"
  cat >"$dir/deploy/dev/patch.yaml" <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  template:
    spec:
      containers:
        - name: app
          env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: app-db-dev
            - name: ORIGIN
              value: https://api-dev.ttacommunity.org
EOF
}

# case: name, the sed run on a file, that file, the exit wanted, text the output must hold (- for any).
cases=(
  "unchanged|s/^//|deploy/kustomization.yaml|0|-"
  "dev-uses-production-secret|s/name: app-db-dev/name: app-db/|deploy/dev/patch.yaml|1|uses production's Secret app-db"
  "dev-uses-a-shared-secret|s/name: app-db-dev/name: email-signin/|deploy/dev/patch.yaml|0|-"
  "dev-object-without-suffix|/^nameSuffix/d|deploy/dev/kustomization.yaml|1|object named app, not ending in -dev"
  "dev-names-production-host|s#api-dev.ttacommunity#api.ttacommunity#|deploy/dev/patch.yaml|1|names production's host"
  "production-uses-dev-secret|s/name: app-db$/name: app-db-dev/|deploy/base/app.yaml|1|uses the dev Secret app-db-dev"
  "production-names-dev-host|s#api.ttacommunity#api-dev.ttacommunity#|deploy/base/app.yaml|1|names a dev host"
  "production-object-with-suffix|s/^resources:/nameSuffix: -dev\nresources:/|deploy/kustomization.yaml|1|ending in -dev"
  "image-without-digest|/digest:/d|deploy/kustomization.yaml|1|registry.example.invalid/app:v1 has no digest"
  "overlay-that-fails|s/^resources:/resourcez:/|deploy/dev/kustomization.yaml|2|could not render deploy/dev"
)

for c in "${cases[@]}"; do
  IFS='|' read -r name expr file want text <<<"$c"
  dir=$work/$name
  overlays "$dir"
  sed -i "$expr" "$dir/$file"
  out=$(bash "$dir/checks/deploy-overlays.sh" 2>&1)
  got=$?
  if [ "$got" -ne "$want" ]; then
    fail "$name: exit = $got, want $want; output: $out"
  elif [ "$text" != - ] && ! grep -qF "$text" <<<"$out"; then
    fail "$name: output lacks '$text'; output: $out"
  fi
done

testlib_finish
