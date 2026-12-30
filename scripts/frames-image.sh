#!/usr/bin/env bash
# Build the frames image without Docker or privileges, and push it.
# yt-dlp, Deno's and ffmpeg's wheels are downloaded for linux/amd64 and layered, with frames/grab.sh, onto the pinned
# Python base with crane, as scripts/engine-image.sh does for the engine. Prints the digest.
#
# Usage: scripts/frames-image.sh <image ref, e.g. ghcr.io/org/repo/frames:tag>
#        scripts/frames-image.sh --layer <folder>   (only lay the image's files out in the folder, to try them)
set -euo pipefail

BASE=docker.io/library/python:3.12-slim@sha256:f77ac9e44ae96ef2c90b8053ea08c31f8be030f824196b0ae4db6d462c84e51f

cd "$(dirname "$0")/../frames"

# layout puts the image's files under $1/frames: the wheels in deps, and grab.sh.
layout() {
  mkdir -p "$1/frames/deps"
  uv export --frozen --no-dev --no-hashes --no-emit-project --quiet -o "$1/requirements.txt"
  uv pip install --quiet --target "$1/frames/deps" --python-version 3.12 \
    --python-platform x86_64-manylinux_2_28 --only-binary :all: -r "$1/requirements.txt"
  cp grab.sh "$1/frames/"
}

if [ "${1:-}" = --layer ]; then
  layout "${2:?usage: frames-image.sh --layer <folder>}"
  exit 0
fi

ref=${1:?usage: frames-image.sh <image ref>}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
layout "$work/root"

tar -C "$work/root" --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 \
  -cf "$work/layer.tar" frames
crane append --platform linux/amd64 -b "$BASE" -f "$work/layer.tar" -t "$ref.tmp" >/dev/null
crane mutate "$ref.tmp" -t "$ref" \
  --entrypoint sh --cmd=/frames/grab.sh,/work \
  --env PYTHONPATH=/frames/deps --env PYTHONDONTWRITEBYTECODE=1 --env HOME=/tmp \
  --user 65532:65532 --workdir /frames >/dev/null
crane digest "$ref"
