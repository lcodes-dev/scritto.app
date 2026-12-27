#!/usr/bin/env bash
# Films the app in a copy of a filled profile. See README.md.
# Usage: proofs/video/film.sh FILLED APP TAKE SLOW, from the folder blood. TAKE.mp4 and TAKE.json are written.
set -eu
filled=$(readlink -f "$1"); app=$(readlink -f "$2"); take=$(readlink -f "$3"); slow=$4
cd "$(dirname "$0")/../.."
folder=$(mktemp -d); cp -r "$filled/." "$folder"
. proofs/video/stage.sh
open_app "$app" "$slow"
python3 proofs/video/take.py "$take" "$slow" ${MEASURE:+"$folder/app.txt"}
close_app
[ -z "${MEASURE:-}" ] || cp "$folder/app.txt" "$take.txt"
rm -rf "$folder"
