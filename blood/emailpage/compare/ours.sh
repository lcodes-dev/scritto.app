#!/usr/bin/env bash
# Shows the sample emails with our renderer, and writes the same kind of files as run.sh does for the Go page.
#   blood/emailpage/compare/ours.sh OUT_FOLDER [NAME_PART]
# Run run.sh with the same OUT_FOLDER first, and then compare.py.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
mkdir -p "$1/ours"
out=$(cd "$1/ours" && pwd)
cd "$here/../.."
blood build --release emailviewer -o "$out/app" >/dev/null
show() {
  local name=${1%.*} look=$2 width=$3 open=$4
  local to="$out/$name-$look-$width$([ "$open" = 0 ] || echo -open)"
  local flags=(--width "$width" --places "$to.json" --headless-render "$to.png" --frames 2 --fit)
  [ "$look" = light ] || flags+=(--dark)
  [ "$open" = 0 ] || flags+=(--open)
  "$out/app" "emailpage/samples/$1" "${flags[@]}" >"$to.txt" 2>&1 || { echo "$name $look $width failed"; cat "$to.txt"; }
}
export -f show; export out
for file in $(cd emailpage/samples && ls | grep "^[0-9]" | grep -e "${2:-}"); do
  for look in light dark; do for width in 700 380; do for open in 0 1; do
    [ "$open" = 0 ] || [ -e "$1/go/${file%.*}-$look-$width-open.json" ] || [ -e "$out/../go/${file%.*}-$look-$width-open.json" ] || continue
    echo "$file $look $width $open"
  done; done; done
done | xargs -P "$(getconf _NPROCESSORS_ONLN)" -L 1 bash -c 'show "$@"' _
