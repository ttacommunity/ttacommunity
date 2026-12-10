#!/usr/bin/env bash
# Fail when production's and the dev site's overlays cross: dev naming a production Secret or host, or an
# object without -dev; production naming a dev one. Also fail on an image without a digest in either.
# Usage: checks/deploy-overlays.sh [production-dir dev-dir]   (default: deploy deploy/dev)
set -uo pipefail

cd "$(dirname "$0")/.." || exit 2
production=${1:-deploy}
dev=${2:-deploy/dev}

# The Secrets both sites use: one image pull login, and the sign-in apps, the bot that reads admins' Discord roles
# and the analytics they share.
shared=(ghcr discord-signin discord-roles microsoft-signin google-signin cge-signin email-signin turnstile-signin cloudflare-analytics)

# shellcheck disable=SC2016 # yq's syntax, not the shell's
secrets='.. | select(tag == "!!map") | (
  select(has("secretKeyRef")) | .secretKeyRef.name), (select(has("secretRef")) | .secretRef.name),
  (select(has("secretName")) | .secretName), (select(has("imagePullSecrets")) | .imagePullSecrets[].name)'
images='.. | select(tag == "!!map" and has("image")) | .image'
production_host='(//|hostname: )(api\.|admin\.)?ttacommunity\.org'
dev_host='(//|hostname: )(dev\.|api-dev\.|dev\.admin\.)ttacommunity\.org'

failed=0
problem() {
  echo "  $1" >&2
  failed=1
}

# render prints the overlay in $1 as YAML, or exits 2.
render() {
  if ! kustomize build "$1"; then
    echo "deploy-overlays: kustomize could not render $1" >&2
    exit 2
  fi
}
prod_yaml=$(render "$production") || exit 2
dev_yaml=$(render "$dev") || exit 2

for secret in $(yq -N "$secrets" <<<"$dev_yaml" | sort -u); do
  [[ $secret == *dev* || " ${shared[*]} " == *" $secret "* ]] ||
    problem "$dev uses production's Secret $secret: name dev's own in its patches, or add it to this check's shared list"
done
for secret in $(yq -N "$secrets" <<<"$prod_yaml" | sort -u); do
  [[ $secret == *dev* ]] && problem "$production uses the dev Secret $secret"
done
for name in $(yq -N '.metadata.name' <<<"$dev_yaml"); do
  [[ $name == *-dev ]] || problem "$dev has an object named $name, not ending in -dev"
done
for name in $(yq -N '.metadata.name' <<<"$prod_yaml"); do
  [[ $name == *-dev ]] && problem "$production has an object named $name, ending in -dev"
done
grep -qE "$production_host" <<<"$dev_yaml" && problem "$dev names production's host: $(grep -oE "$production_host" <<<"$dev_yaml" | head -1)"
grep -qE "$dev_host" <<<"$prod_yaml" && problem "$production names a dev host: $(grep -oE "$dev_host" <<<"$prod_yaml" | head -1)"
for image in $(yq -N "$images" <<<"$prod_yaml"$'\n---\n'"$dev_yaml" | sort -u); do
  [[ $image == *@sha256:* ]] || problem "$image has no digest: pin it as tag@sha256"
done

if [ "$failed" -ne 0 ]; then
  echo "deploy-overlays: production's and dev's overlays cross" >&2
  exit 1
fi
echo "deploy-overlays: $production and $dev keep to their own Secrets, names and hosts; every image has a digest"
