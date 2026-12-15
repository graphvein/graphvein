#!/usr/bin/env bash
# Encodes a recording made by scripts/hero/record.cjs into the hero clip's
# files, next to the frames:
#   clip.webm   VP9, 1440 x 900, 30 fps (the website's first source)
#   clip.mp4    H.264, 1440 x 900, 30 fps (the website's fallback source)
#   clip.webp   animated WebP, WIDTH px wide (the README image)
#   poster.png  the first frame, 1440 x 900 (the website's poster), and
#   poster.webp the same frame as WebP
#   keys/NN.png one frame per scene, WIDTH px wide (for review)
#
# Usage: bash scripts/hero/encode.sh OUT_DIR
#        bash scripts/hero/encode.sh OUT_DIR RECORDING_DIR...
# With one argument OUT_DIR is a recording of record.cjs. With more, the
# recordings are joined in the order given (a plain cut between them) and
# the files are written to OUT_DIR.
# Environment (optional): WIDTH (default 900), WEBP_FPS (default 20),
# WEBP_QUALITY (default 90), FFMPEG (default ffmpeg).
#
# Bash 3.2 compatible; runs in Git Bash on Windows with ffmpeg on PATH.
set -euo pipefail
if [ $# -lt 1 ]; then
  echo "usage: bash scripts/hero/encode.sh OUT_DIR [RECORDING_DIR...]" >&2
  exit 2
fi
out=$1
shift
width=${WIDTH:-900}
webp_fps=${WEBP_FPS:-20}
webp_quality=${WEBP_QUALITY:-90}
ffmpeg=${FFMPEG:-ffmpeg}

# join writes OUT_DIR/frames.ffconcat and keyframes.txt from the recordings:
# frame paths made absolute, key-frame times shifted by the clips before.
if [ $# -gt 0 ]; then
  mkdir -p "$out"
  concat="$out/frames.ffconcat"
  keys="$out/keyframes.txt"
  printf 'ffconcat version 1.0\n' > "$concat"
  : > "$keys"
  offset=0
  last=""
  for rec in "$@"; do
    rec=$(cd "$rec" && pwd)
    for f in frames.ffconcat keyframes.txt timeline.json; do
      if [ ! -f "$rec/$f" ]; then
        echo "encode.sh: $rec/$f not found; run record.cjs first" >&2
        exit 1
      fi
    done
    # Every frame line but the closing repeat of the last frame.
    awk -v dir="$rec" '
      /^ffconcat/ { next }
      /^file / { f = $0; sub(/^file .frames\//, "file '\''" dir "/frames/", f); pending = f; next }
      /^duration / { print pending; print; pending = "" }
    ' "$rec/frames.ffconcat" >> "$concat"
    last=$(grep '^file ' "$rec/frames.ffconcat" | tail -n 1 | sed "s|^file .frames/|file '$rec/frames/|")
    awk -v off="$offset" 'NF { printf "%.2f\n", $1 + off }' "$rec/keyframes.txt" >> "$keys"
    secs=$(sed -n 's/.*"seconds": *\([0-9.]*\).*/\1/p' "$rec/timeline.json")
    offset=$(awk -v a="$offset" -v b="$secs" 'BEGIN { printf "%.3f", a + b }')
  done
  printf '%s\n' "$last" >> "$concat"
  echo "joined $# recordings: ${offset} s"
fi

if [ ! -f "$out/frames.ffconcat" ]; then
  echo "encode.sh: $out/frames.ffconcat not found; run record.cjs first" >&2
  exit 1
fi
cd "$out"
ff() { "$ffmpeg" -nostdin -hide_banner -loglevel error -y "$@"; }

# The concat input has frames of varying length; fps= makes a constant rate.
ff -f concat -safe 0 -i frames.ffconcat -vf "fps=30,format=yuv420p" \
  -c:v libvpx-vp9 -crf 34 -b:v 0 -row-mt 1 -deadline good -cpu-used 2 -an clip.webm
ff -f concat -safe 0 -i frames.ffconcat -vf "fps=30,format=yuv420p" \
  -c:v libx264 -preset slow -crf 23 -tune stillimage -movflags +faststart -an clip.mp4
ff -f concat -safe 0 -i frames.ffconcat \
  -vf "fps=${webp_fps},scale=${width}:-2:flags=lanczos" \
  -c:v libwebp_anim -lossless 0 -quality "$webp_quality" -compression_level 6 -loop 0 -an clip.webp
ff -f concat -safe 0 -i frames.ffconcat -frames:v 1 poster.png
ff -i poster.png -c:v libwebp -quality 90 poster.webp

rm -rf keys
mkdir keys
n=0
while read -r t; do
  [ -n "$t" ] || continue
  n=$((n + 1))
  name=$(printf '%02d' "$n")
  ff -f concat -safe 0 -i frames.ffconcat -ss "$t" -frames:v 1 \
    -vf "scale=${width}:-2:flags=lanczos" "keys/$name.png"
done < keyframes.txt

for f in clip.webm clip.mp4 clip.webp poster.png poster.webp; do
  printf '%-11s %8d KB\n' "$f" "$(( $(wc -c < "$f") / 1024 ))"
done
echo "keys: $n frames in $out/keys"
