#!/usr/bin/env bash
# Seed the ratings database from a baseline export kept outside the repo: a folder
# with manifest.json, restored whole into an empty database.
#
# Usage: scripts/ratings-db.sh [--native] <baseline>
#   --native  run the load job with local Go instead of in a container
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

native=0
dir=""
while [ $# -gt 0 ]; do
  case $1 in
    --native) native=1 ;;
    -*) echo "unknown argument: $1" >&2; exit 64 ;;
    *) [ -z "$dir" ] || { echo "one directory only" >&2; exit 64; }; dir=$1 ;;
  esac
  shift
done
if [ -z "$dir" ] || [ ! -d "$dir" ]; then
  echo "usage: scripts/ratings-db.sh [--native] <baseline export>" >&2
  exit 64
fi
dir=$(cd "$dir" && pwd -P)
if [ ! -f "$dir/manifest.json" ]; then
  echo "ratings-db.sh: $dir has no manifest.json: give a baseline export, such as ../ttac-ratings-data/baseline" >&2
  exit 64
fi

# shellcheck source=scripts/lib.sh
. scripts/lib.sh
find_compose || exit 1
load_env

"${compose[@]}" up -d --wait ratings-db || exit 1
if [ "$native" = 1 ]; then
  cd backend || exit 1
  exec go run ./cmd/load restore "$dir"
fi
# The container sees only $dir, so symlinks out of it do not resolve.
exec "${compose[@]}" --profile load run --rm --build -v "$dir:/data:ro,z" load restore /data
