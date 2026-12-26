#!/usr/bin/env bash
# Shows the sample emails as the Go app does, in Chromium, and measures them.
#   blood/emailpage/compare/run.sh OUT_FOLDER
# Also writes samples/cleaned and samples/folded, which the Blood tests compare with.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
mkdir -p "$1/pages" "$1/go" "$here/../samples/cleaned" "$here/../samples/folded"
out=$(cd "$1" && pwd)
export SCRITTO_BLOOD_SAMPLES="$here/../samples" SCRITTO_BLOOD_PAGES="$out/pages"
cd "$here/../../../go"
go test ./core -run TestWriteBloodSamplesCleaned -count=1
go test ./screens -run TestWriteBloodSamplePages -count=1
export NODE_PATH="${NODE_PATH:-$(npm root -g)}"
cd "$out" && node "$here/measure.cjs" pages go
