#!/usr/bin/env bash
# Fills a new profile with the made-up mailbox and films the app in it. See README.md.
# Usage: proofs/video/film.sh FILLER APP TAKE SLOW, from the folder blood. TAKE.mp4 and TAKE.json are written.
set -eu
filler=$(readlink -f "$1"); app=$(readlink -f "$2"); take=$(readlink -f "$3"); slow=$4
cd "$(dirname "$0")/../.."
folder=$(mktemp -d); profile=$folder/profile; jobs=()
# Without shared memory, a frame is copied to the screen in one go.
export DISPLAY=:$((200 + RANDOM % 300)) TZ=Europe/Rome MESA_VK_WSI_DEBUG=noshm
Xvfb "$DISPLAY" -screen 0 2400x1350x24 -noreset >/dev/null 2>&1 & jobs+=($!)
trap 'kill "${jobs[@]}" 2>/dev/null; rm -rf "$folder"' EXIT
sleep 1; echo 'Xft.dpi: 192' | xrdb -merge; xset r off

# Opens a build in the profile, on a Tuesday morning, with a clock that runs SLOW times slower.
open_app() {
  LD_PRELOAD=/usr/\$LIB/faketime/libfaketimeMT.so.1 FAKETIME="@2027-01-12 09:41:00 x$(python3 -c "print(1 / $2)")" \
    dbus-run-session -- "$1" --profile "$profile" --key-file "$folder/key" --size 1200,675 >"$folder/app.txt" 2>&1 &
  sleep "$(python3 -c "print(3 + $2)")"
}
close_app() { pkill -f -- "--profile $profile" || true; sleep 1; }
in_database() { python3 -c 'import sqlite3, sys; db = sqlite3.connect(sys.argv[1]); db.executescript(sys.argv[2])' "$profile/scritto.sqlite" "$1"; }

open_app "$filler" 1; close_app
# The licence of the tests, so that the app opens without scritto.app.
in_database "INSERT OR REPLACE INTO settings (name, value) VALUES ('licence_code', '$(grep -o 'dGVzdGVy[^"]*' scrittoapp/desk_tests.blood)')"
open_app "$filler" 1
xdotool mousemove 1200 900 click --repeat 30 5; sleep 1
xdotool mousemove 1530 1192 click 1; sleep 9  # "Try with demo mail"
close_app
in_database "
  UPDATE todos SET remind_at = remind_at - 7200 WHERE title = 'Water the plants';
  UPDATE notes SET updated_at = updated_at - 3600 * CASE title WHEN 'Opening day' THEN 15 WHEN 'Lisbon in May' THEN 480 WHEN 'Books to read' THEN 792 ELSE 0 END;"

open_app "$app" "$slow"
python3 proofs/video/take.py "$take" "$slow"
close_app
