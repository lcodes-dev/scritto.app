#!/usr/bin/env bash
# Makes Scritto.AppImage, one file that runs on most systems: packaging/linux/package.sh OUT_FOLDER [OPTION...]. The options are
# those of packaging/copy-source.sh. Run it after tools/setup-linux.sh.
# In it are the app, wgpu-native and the fonts. The system has to have what every desktop has: Wayland or X11, FreeType, HarfBuzz,
# Fontconfig, D-Bus and a Vulkan driver, and a C library that isn't older than the one of the system it is made on.
set -euo pipefail
# The program at the start of every AppImage, which opens the rest. After a change, look at packaging/linux/appimage-licenses.txt.
RUNTIME_VERSION=20251108
RUNTIME_SHA256=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d

out=$(mkdir -p "$1" && cd "$1" && pwd)
shift
here=$(cd "$(dirname "$0")" && pwd)
cd "$here/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
folder=$work/Scritto
mkdir -p "$folder/lib"
tools/build-openssl.sh
packaging/copy-source.sh "$work" "$@"
(
  cd "$work/app"
  # Crash reports need the names of its functions.
  blood build scrittoapp.main --release --symbols -o "$folder/Scritto"
  # Claude Code and Codex start this one to talk to the app.
  blood build scrittomcp.main --release -o "$folder/scritto-mcp"
)
packaging/copy-licenses.sh "$folder/licenses"
cp packaging/linux/wgpu-licenses.txt "$folder/licenses/wgpu-native.txt"
cp packaging/linux/appimage-licenses.txt "$folder/licenses/AppImage.txt"
cp -L /usr/local/lib/libwgpu_native.so "$folder/lib/"
patchelf --set-rpath '$ORIGIN/lib' "$folder/Scritto"
strip --strip-debug "$folder/Scritto"
strip "$folder/scritto-mcp" "$folder/lib/libwgpu_native.so"
cp -R fonts "$folder/fonts"
rm "$folder/fonts/make_fonts.py"
# Emoji of the system may be in a format that only browsers draw.
cp /usr/share/fonts/truetype/noto/NotoColorEmoji.ttf /usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf "$folder/fonts/"
cp /usr/share/doc/fonts-noto-color-emoji/copyright "$folder/fonts/NotoColorEmoji-license.txt"
cp /usr/share/doc/fonts-dejavu-core/copyright "$folder/fonts/DejaVuSansMono-license.txt"
cp "$here"/{install.sh,app.scritto.mail.desktop} "$folder/"
cp "$here/scritto.sh" "$folder/AppRun"
cp ../brand/icon-paper.svg "$folder/app.scritto.mail.svg"
cp ../brand/icon-paper.png "$folder/.DirIcon"

curl -fsSL --proto '=https' --retry 3 -o "$work/runtime" \
  "https://github.com/AppImage/type2-runtime/releases/download/$RUNTIME_VERSION/runtime-$(uname -m)"
echo "$RUNTIME_SHA256  $work/runtime" | sha256sum -c --quiet -
mksquashfs "$folder" "$work/files" -root-owned -noappend -comp zstd -quiet -no-progress
cat "$work/runtime" "$work/files" >"$work/Scritto.AppImage"
chmod 755 "$work/Scritto.AppImage"
mv "$work/Scritto.AppImage" "$out/"
echo "$out/Scritto.AppImage"
