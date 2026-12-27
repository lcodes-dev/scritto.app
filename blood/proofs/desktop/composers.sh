#!/usr/bin/env bash
# Writes two emails side by side in windows of their own, with real keys and a real mouse on X11, and closes them in every way.
# Usage: proofs/desktop/composers.sh APP PROFILE OUT_FOLDER. APP is the built scrittoapp. PROFILE has an account and a licence,
# and is copied. OUT_FOLDER gets pictures and what Scritto says.
# Needs Xvfb, ImageMagick, D-Bus, xdotool, openbox and python3.
set -u
app=$(readlink -f "$1"); out=$(mkdir -p "$3" && cd "$3" && pwd)
work=$(mktemp -d); cp -r "$2" "$work/profile"; jobs=()
cd "$(dirname "$0")/../.."
export DISPLAY=:$((200 + RANDOM % 300))
Xvfb "$DISPLAY" -screen 0 1500x1000x24 -noreset >/dev/null 2>&1 & jobs+=($!)
trap 'kill "${jobs[@]}" 2>/dev/null; rm -rf "$work"' EXIT
sleep .7; openbox >/dev/null 2>&1 & jobs+=($!)
eval "$(dbus-launch --sh-syntax)"; jobs+=("$DBUS_SESSION_BUS_PID")
"$app" --profile "$work/profile" --key-file "$work/key" >"$out/app.txt" 2>&1 & scritto=$!; jobs+=($scritto)
sleep 2.5
composers() { xdotool search --name '^New email$' 2>/dev/null; }
keys() { xdotool key --delay 40 "$@"; sleep .6; }
front() { xdotool windowactivate --sync "$1"; sleep .3; }
picture() { import -window root "$out/$1.png"; }
drafts() {
  python3 -c 'import sqlite3, sys; print(*[f"{to}|{subject}" for to, subject in sqlite3.connect(sys.argv[1]).execute("SELECT to_addresses, subject FROM drafts WHERE to_addresses LIKE \"%example.net\" ORDER BY to_addresses")])' "$work/profile/scritto.sqlite"
}
failed=0
is() { if [[ $2 == "$3" ]]; then echo "ok    $1"; else echo "WRONG $1: '$2' instead of '$3'"; failed=1; fi; }
write() { # the address of an email, whose window is in front already
  # Between them is the button for Cc and Bcc.
  xdotool type --delay 20 "$1"; keys Tab Tab; xdotool type --delay 20 "$2"; sleep 1
}

main=$(xdotool search --name '^Scritto$' | tail -1); xdotool windowmove "$main" 0 0; front "$main"
keys ctrl+n; anna=$(composers); is 'an email gets a window' "$(composers | wc -l)" 1
is 'which has the keyboard' "$(xdotool getactivewindow)" "$anna"
write anna@example.net Lunch; xdotool windowmove "$anna" 780 40
front "$main"; keys ctrl+n; marco=$(composers | grep -v "^$anna\$"); is 'a second email gets another' "$(composers | wc -l)" 2
write marco@example.net Climbing; xdotool windowmove "$marco" 60 330; sleep .3; picture two
is 'both are saved while typing' "$(drafts)" 'anna@example.net|Lunch marco@example.net|Climbing'
front "$marco"; keys Escape; is 'Escape keeps the window' "$(composers | wc -l)" 2
keys ctrl+w; is 'Ctrl+W closes the one in front' "$(composers)" "$anna"
front "$anna"; keys alt+F4; is 'and so does its close button' "$(composers)" ''
is 'their drafts stay' "$(drafts)" 'anna@example.net|Lunch marco@example.net|Climbing'
is 'Scritto still runs' "$(kill -0 $scritto && echo runs)" runs
front "$main"; picture closed
keys ctrl+n; keys ctrl+w; is 'an email without a word goes with its window' "$(drafts)" 'anna@example.net|Lunch marco@example.net|Climbing'
keys ctrl+n; xdotool type --delay 20 last@example.net
front "$main"; keys alt+F4; sleep 1
is 'closing the main window ends Scritto' "$(kill -0 $scritto 2>/dev/null && echo runs)" ''
is 'and keeps what was just typed' "$(drafts)" 'anna@example.net|Lunch last@example.net| marco@example.net|Climbing'
exit $failed
