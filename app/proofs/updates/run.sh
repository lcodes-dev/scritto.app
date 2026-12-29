#!/usr/bin/env bash
# Lets one Scritto.AppImage update itself to the next, from a web server on this computer: proofs/updates/run.sh OLD NEW OUT_FOLDER
# OLD and NEW are AppImages with made-up mail and the test key:
#   for version in 1.0.0 1.1.0; do SCRITTO_VERSION=$version packaging/linux/package.sh /tmp/$version --demo --licence --updates; done
#   proofs/updates/run.sh /tmp/1.0.0/Scritto.AppImage /tmp/1.1.0/Scritto.AppImage OUT_FOLDER
# It waits for the update, presses "Restart to update", and checks that the new one runs in the place of the old one. Then it
# installs and removes the AppImage. OUT_FOLDER gets pictures of before and after.
# Needs what tools/setup-linux.sh installs, Xvfb, ImageMagick, D-Bus, xdotool, openbox and FUSE.
set -euo pipefail
old=$(readlink -f "$1")
new=$(readlink -f "$2")
out=$(mkdir -p "$3" && cd "$3" && pwd)
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
jobs=()
finish() {
  pkill -f "$work" || true
  kill "${jobs[@]}" 2>/dev/null || true
  sleep 1
  rm -rf "$work"
}
trap finish EXIT
blood build scrittorelease.main -o "$work/scrittorelease"
printf '\7%.0s' {1..32} >"$work/key"
release=$work/web/download/v1.1.0
mkdir -p "$release" "$work/web/latest" "$work/home/Apps"
cp "$new" "$release/"
echo "Not tried here" >"$release/Scritto.dmg"
"$work/scrittorelease" add "$work/key" "$release" 1.1.0
ln -s "$release" "$work/web/latest/download"

export HOME=$work/home XDG_RUNTIME_DIR=$work DISPLAY=:$((200 + RANDOM % 300))
unset XDG_CONFIG_HOME XDG_DATA_HOME
Xvfb "$DISPLAY" -screen 0 1400x940x24 -noreset >/dev/null 2>&1 & jobs+=($!)
python3 -m http.server 8001 --bind 127.0.0.1 --directory "$work/web" >"$out/requests.txt" 2>&1 & jobs+=($!)
sleep 1
eval "$(dbus-launch --sh-syntax)"; jobs+=("$DBUS_SESSION_BUS_PID")
openbox >/dev/null 2>&1 & jobs+=($!)
app=$HOME/Apps/Mine.AppImage
cp "$old" "$app"
"$app" --key-file "$work/keychain" >"$out/app.txt" 2>&1 &
for _ in {1..60}; do sleep .5; ! cmp -s "$HOME/Apps/.scritto-update/Scritto.AppImage" "$new" || break; done
sleep 2
import -window root "$out/before.png"
xdotool mousemove 100 805 click 1
sleep 6
import -window root "$out/after.png"
cmp "$app" "$new"
[ "$(ls -A "$HOME/Apps")" = Mine.AppImage ]
pgrep -f "/.mount_Mine.*/Scritto " >/dev/null || { echo "Scritto didn't open again" >&2; exit 1; }
grep GET "$out/requests.txt"
answer=$(echo '{"jsonrpc":"2.0","id":1,"method":"ping"}' | "$HOME/.local/share/scritto/scritto-mcp")
[[ $answer == *'"id":1'* ]]

"$app" --install
installed=$HOME/.local/share/scritto/Scritto.AppImage
cmp "$installed" "$app"
grep -F "Exec=\"$installed\" %u" "$HOME/.local/share/applications/app.scritto.mail.desktop"
"$installed" --install
"$installed" --remove
[ ! -e "$HOME/.local/share/scritto" ] && [ -d "$HOME/.config/scritto-demo" ]
echo "Scritto updated itself, and was installed and removed."
