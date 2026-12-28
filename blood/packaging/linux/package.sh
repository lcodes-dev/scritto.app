#!/usr/bin/env bash
# Makes the Linux archive: packaging/linux/package.sh OUT_FOLDER. Run it after tools/setup-linux.sh.
# In it are the app, wgpu-native, the fonts and install.sh. The system has to have what every desktop has: Wayland or X11,
# FreeType, HarfBuzz, Fontconfig, D-Bus and a Vulkan driver.
set -euo pipefail
out=$(mkdir -p "$1" && cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
cd "$here/../.."
version=$(python3 -c 'import json; print(json.load(open("../go/mygo.json"))["version"])')
name=Scritto-$version-linux-$(uname -m)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
folder=$work/$name
mkdir -p "$folder/lib"
tools/build-openssl.sh
blood build scrittoapp.main --release -o "$folder/Scritto"
packaging/copy-licenses.sh "$folder/licenses"
cp packaging/linux/wgpu-licenses.txt "$folder/licenses/wgpu-native.txt"
cp -L /usr/local/lib/libwgpu_native.so "$folder/lib/"
patchelf --set-rpath '$ORIGIN/lib' "$folder/Scritto"
strip "$folder/Scritto" "$folder/lib/libwgpu_native.so"
cp -R fonts "$folder/fonts"
rm "$folder/fonts/make_fonts.py"
# Emoji of the system may be in a format that only browsers draw.
cp /usr/share/fonts/truetype/noto/NotoColorEmoji.ttf /usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf "$folder/fonts/"
cp /usr/share/doc/fonts-noto-color-emoji/copyright "$folder/fonts/NotoColorEmoji-license.txt"
cp /usr/share/doc/fonts-dejavu-core/copyright "$folder/fonts/DejaVuSansMono-license.txt"
# Claude Code and Codex start this one, next to the app, to talk to it.
blood build scrittomcp.main --release -o "$folder/scritto-mcp"
strip "$folder/scritto-mcp"
cp "$here"/{install.sh,scritto.sh,app.scritto.mail.desktop} "$folder/"
cp ../packaging/linux/app.scritto.mail.svg "$folder/app.scritto.mail.svg"
tar -C "$work" -czf "$out/$name.tar.gz" "$name"
echo "$out/$name.tar.gz"
