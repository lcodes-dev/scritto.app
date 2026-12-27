#!/usr/bin/env bash
# Copies, pastes and drags files between Scritto's composer and other programs, with real keys and a real mouse.
# Usage: proofs/desktop/window.sh APP OUT_FOLDER [--wayland]. APP is the built scrittoapp. OUT_FOLDER gets pictures: look
# at "dropped.png", in which plan.pdf is attached twice and a large picture is in the text.
# Needs Xvfb, xdotool, xclip, ImageMagick and python3-gi with GTK 3 (GTK_PYTHON names the Python that has it); with --wayland also sway and wl-clipboard.
set -u
app=$(readlink -f "$1"); out=$(mkdir -p "$2" && cd "$2" && pwd); way=${3:-}
cd "$(dirname "$0")/../.."
files=$out/files; rm -rf "$files"; mkdir -p "$files"
convert -size 3000x1200 gradient:red-blue "$files/large.png"
convert -size 200x60 gradient:green-yellow "$files/small.png"
echo 'made up' >"$files/plan è.pdf"
export DISPLAY=:$((200 + RANDOM % 300)); jobs=()
Xvfb "$DISPLAY" -screen 0 1300x900x24 -noreset >/dev/null 2>&1 & jobs+=($!)
trap 'kill "${jobs[@]}" 2>/dev/null; rm -rf "${run:-}"' EXIT
sleep .7
if [ "$way" = --wayland ]; then
  # Sway shows its screen in a window on Xvfb, and gives it the keys and the mouse of xdotool.
  run=$(mktemp -d); export XDG_RUNTIME_DIR=$run WLR_BACKENDS=x11 WLR_RENDERER=pixman
  cat >"$run/config" <<'CONFIG'
output X11-1 resolution 1300x900
default_border none
for_window [app_id="app.scritto.blood"] floating enable, resize set 720 620, move absolute position 0 0
for_window [title="Files"] floating enable, resize set 120 120, move absolute position 900 100
CONFIG
  sway -c "$run/config" >"$out/sway.txt" 2>&1 & jobs+=($!)
  sleep 1.5; WAYLAND_DISPLAY=$(basename "$(ls "$run"/wayland-? | head -1)"); export WAYLAND_DISPLAY
  copy() { wl-copy -t "$1"; }; paste() { wl-paste -n -t "$1"; }; outside() { env -u DISPLAY "$@"; }
else
  copy() { xclip -selection clipboard -t "$1" -i >/dev/null 2>&1; }; paste() { xclip -selection clipboard -t "$1" -o; }; outside() { "$@"; }
fi
move() { xdotool mousemove "$1" "$2"; sleep .06; }
keys() { sleep .2; xdotool key "$@"; sleep .4; }
picture() { import -window root "$out/$1.png"; }
place() { [ "$way" = --wayland ] || xdotool windowmove "$(xdotool search --name "^$1\$" | tail -1)" "$2" "$3"; }

outside dbus-run-session -- "$app" --demo demo/05-composer/composer-written.json --size 720,620 >"$out/app.txt" 2>&1 & jobs+=($!)
sleep 2; place Scritto 0 0; sleep .3
move 200 240; xdotool click 1
printf '<meta charset="utf-8"><p>Hello <b>bold</b></p><ul><li>due <i>è</i></li></ul>' | copy text/html; keys ctrl+v
copy image/png <"$files/small.png"; keys ctrl+v
printf 'file://%s/plan%%20%%C3%%A8.pdf\r\n' "$files" | copy text/uri-list; keys ctrl+v
keys ctrl+a ctrl+c
html=$(paste text/html); plain=$(paste text/plain)
keys Right
failed=0
has() { if [[ $2 == *"$3"* ]]; then echo "ok    $1"; else echo "WRONG $1: ${2:0:400}"; failed=1; fi; }
has 'formatted text goes in and out' "$html" 'Hello <b>bold</b></p><ul><li>due <i>è</i>'
has 'a picture is pasted in the text' "$html" '<img src="data:image/png;base64,'
has 'the same text is copied without formatting' "$plain" 'Hello bold'
has 'a pasted file is not put in the text' "$([[ $plain == *plan* ]] || echo kept out)" 'kept out'

outside "${GTK_PYTHON:-python3}" proofs/desktop/drag_from.py "$files/large.png" "$files/plan è.pdf" >"$out/drag.txt" 2>/dev/null & jobs+=($!)
sleep 1.5; place Files 900 100; sleep .3
move 960 160; xdotool mousedown 1
for x in 950 900 800 600 400; do move $x 300; done
move 300 495; sleep .3; picture dragged
move 300 420; sleep .3; xdotool mouseup 1; sleep 1; picture dropped
has 'dropped files are taken' "$(cat "$out/drag.txt")" dragged
has 'Scritto still runs' "$(kill -0 "${jobs[-2]}" && echo runs)" runs
exit $failed
