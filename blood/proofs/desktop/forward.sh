#!/usr/bin/env bash
# Opens Scritto on a profile, puts another window over it and opens a mail link: the email has to come
# forward in a window of its own.
# Usage: proofs/desktop/forward.sh APP PROFILE OUT_FOLDER [--wayland]. APP is the built scrittoapp. PROFILE has an account and
# a licence, and is copied. OUT_FOLDER gets "forward.png" and what Scritto says.
# Sway doesn't move the keyboard for a start of its own: it marks the window as asking for attention, which counts here.
# Needs Xvfb, ImageMagick, D-Bus, xdotool, openbox and xterm; with --wayland instead of the last three sway, foot and jq.
set -u
app=$(readlink -f "$1"); out=$(mkdir -p "$3" && cd "$3" && pwd); way=${4:-}
work=$(mktemp -d); cp -r "$2" "$work/profile"; jobs=()
cd "$(dirname "$0")/../.."
export DISPLAY=:$((200 + RANDOM % 300))
Xvfb "$DISPLAY" -screen 0 1300x900x24 -noreset >/dev/null 2>&1 & jobs+=($!)
trap 'kill "${jobs[@]}" 2>/dev/null; rm -rf "$work"' EXIT
sleep .7
eval "$(dbus-launch --sh-syntax)"; jobs+=("$DBUS_SESSION_BUS_PID")
start=("$app" --profile "$work/profile" --key-file "$work/key")
if [ "$way" = --wayland ]; then
  export XDG_RUNTIME_DIR=$work WLR_BACKENDS=x11 WLR_RENDERER=pixman
  printf 'default_border none\nworkspace_layout tabbed\n' >"$work/config"
  sway -c "$work/config" >"$out/sway.txt" 2>&1 & jobs+=($!)
  sleep 1.5; WAYLAND_DISPLAY=$(basename "$(ls "$work"/wayland-? | head -1)"); export WAYLAND_DISPLAY
  SWAYSOCK=$(ls "$work"/sway-ipc.*.sock); export SWAYSOCK
  other=(foot); active() { swaymsg -t get_tree | jq -r '[.. | objects | select(.pid? and (.urgent or .focused))] | sort_by(.urgent) | last | .name'; }
  open() { swaymsg exec "'${start[0]}' '$1'" >/dev/null; }
else
  openbox >/dev/null 2>&1 & jobs+=($!)
  other=(xterm -geometry 200x60+0+0); active() { xdotool getactivewindow getwindowname; }
  open() { "${start[@]}" "$1"; }
fi
"${start[@]}" >"$out/app.txt" 2>&1 & jobs+=($!)
sleep 2.5; "${other[@]}" >/dev/null 2>&1 & jobs+=($!)
sleep 1.5; before=$(active)
open 'mailto:marco@example.net?subject=Climbing&body=Saturday%3F'
sleep 1.5; after=$(active); import -window root "$out/forward.png"
echo "In front before the link: $before. After it: $after."
[[ $before != Scritto && $after == "New email" ]]
