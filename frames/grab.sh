#!/bin/sh
# Take frames of the videos a list names, for the Movies frames job.
# <folder>/videos.txt holds one YouTube video id a line; each video gets <folder>/<id>-600.jpg, -300.jpg and
# -900.jpg: its frames at 10:00, 5:00 and 15:00, where it is that long. A video whose frames cannot be taken
# gets none, and the job counts a try for it. Holds no credential and needs none.
#
# Usage: grab.sh <folder>
set -u

dir=${1:?usage: grab.sh <folder>}
if ! ffmpeg=$(python -c 'import imageio_ffmpeg; print(imageio_ffmpeg.get_ffmpeg_exe())'); then
  echo "grab: ffmpeg is missing" >&2
  exit 1
fi
# yt-dlp needs a JavaScript runtime, and yt-dlp-ejs's scripts for it, for YouTube: without them YouTube refuses
# the streams it finds.
if ! deno=$(python -c 'import deno; print(deno.find_deno_bin())'); then
  echo "grab: deno is missing" >&2
  exit 1
fi

asked=0
taken=0
while read -r id; do
  case $id in '' | *[!A-Za-z0-9_-]*) continue ;; esac
  asked=$((asked + 1))
  if ! url=$(timeout 90 python -m yt_dlp --no-cache-dir --no-warnings --js-runtimes "deno:$deno" -g -f 'bv*[height<=1080]' -- "$id"); then
    echo "grab: no stream for video $id" >&2
    continue
  fi
  got=0
  for at in 600 300 900; do
    out="$dir/$id-$at.jpg"
    timeout 90 "$ffmpeg" -nostdin -loglevel error -ss "$at" -i "$url" -frames:v 1 -q:v 3 -y "$out" || true
    if [ -s "$out" ]; then got=1; else rm -f "$out"; fi
  done
  taken=$((taken + got))
done <"$dir/videos.txt"
echo "grab: frames taken of $taken of $asked videos"
