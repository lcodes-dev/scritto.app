#!/bin/sh
# Installs Scritto for this person only, without root: install.sh, or install.sh --remove.
set -eu
data=${XDG_DATA_HOME:-$HOME/.local/share}
app=$data/scritto-blood
desktop=$data/applications/app.scritto.blood.desktop
icon=$data/icons/hicolor/scalable/apps/app.scritto.blood.svg
command=$HOME/.local/bin/scritto-blood
here=$(dirname "$(readlink -f "$0")")
if [ "${1:-}" != --remove ] && [ "$here" = "$(readlink -f "$app")" ]; then echo "Scritto is installed already."; exit; fi
rm -rf "$app"
rm -f "$desktop" "$icon" "$command"
if [ "${1:-}" != --remove ]; then
  mkdir -p "$app" "$(dirname "$desktop")" "$(dirname "$icon")" "$(dirname "$command")"
  cp -R "$here/." "$app"
  ln -s "$app/scritto-blood" "$command"
  sed "s|^Exec=scritto-blood|Exec=\"$app/scritto-blood\"|" "$here/app.scritto.blood.desktop" >"$desktop"
  cp "$here/app.scritto.blood.svg" "$icon"
fi
update-desktop-database "$(dirname "$desktop")" 2>/dev/null || true
