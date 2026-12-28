#!/bin/sh
# Installs Scritto for this person only, without root: install.sh, or install.sh --remove.
set -eu
data=${XDG_DATA_HOME:-$HOME/.local/share}
app=$data/scritto
desktop=$data/applications/app.scritto.mail.desktop
icon=$data/icons/hicolor/scalable/apps/app.scritto.mail.svg
command=$HOME/.local/bin/scritto
here=$(dirname "$(readlink -f "$0")")
if [ "${1:-}" != --remove ] && [ "$here" = "$(readlink -f "$app")" ]; then echo "Scritto is installed already."; exit; fi
rm -rf "$app"
rm -f "$desktop" "$icon" "$command"
if [ "${1:-}" != --remove ]; then
  mkdir -p "$app" "$(dirname "$desktop")" "$(dirname "$icon")" "$(dirname "$command")"
  cp -R "$here/." "$app"
  ln -s "$app/scritto.sh" "$command"
  sed "s|^Exec=scritto|Exec=\"$app/scritto.sh\"|" "$here/app.scritto.mail.desktop" >"$desktop"
  cp "$here/app.scritto.mail.svg" "$icon"
fi
update-desktop-database "$(dirname "$desktop")" 2>/dev/null || true
