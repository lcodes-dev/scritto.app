#!/bin/sh
# Installs Scritto for this person only, without root: Scritto.AppImage --install, or --remove. The mail stays in ~/.config/scritto.
set -eu
data=${XDG_DATA_HOME:-$HOME/.local/share}
folder=$data/scritto
app=$folder/Scritto.AppImage
desktop=$data/applications/app.scritto.mail.desktop
icon=$data/icons/hicolor/scalable/apps/app.scritto.mail.svg
command=$HOME/.local/bin/scritto
here=$(dirname "$(readlink -f "$0")")
if [ "$1" = --remove ]; then
  rm -rf "$folder"
  rm -f "$desktop" "$icon" "$command"
  echo "Scritto is removed. Your mail is still in ${XDG_CONFIG_HOME:-$HOME/.config}/scritto."
elif [ "$APPIMAGE" = "$(readlink -f "$app")" ]; then
  echo "Scritto is installed already."
  exit
else
  mkdir -p "$folder" "$(dirname "$desktop")" "$(dirname "$icon")" "$(dirname "$command")"
  cp "$APPIMAGE" "$app.new"
  chmod 755 "$app.new"
  mv "$app.new" "$app"
  ln -sfn "$app" "$command"
  sed "s|^Exec=scritto|Exec=\"$app\"|" "$here/app.scritto.mail.desktop" >"$desktop"
  cp "$here/app.scritto.mail.svg" "$icon"
  echo "Scritto is in your list of apps now. You can delete the file you downloaded."
fi
update-desktop-database "$(dirname "$desktop")" 2>/dev/null || true
