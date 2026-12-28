#!/bin/sh
# Builds "Scritto.app" for this Mac: packaging/mac/build-local.sh OUT_FOLDER [--demo]. Blood has to be installed, and
# `blood pkg fetch` run once in blood/. Its id and data aren't the Go app's.
# The sign-in ids come from .env.local in the repository's top folder, as for the Go app, and are only put in a copy of the
# code. The licence server is the local one, with the test key.
# With --demo it is "Scritto Demo.app", which has made-up mail and an id and profile of its own.
# Without the certificate of go/tools/make-local-signing-identity.sh every build asks for the keychain again.
set -eu
out=$(mkdir -p "$1" && cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
top=$(cd "$here/../../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
"$top/blood/tools/build-openssl.sh"
cp -R "$top/blood" "$work/blood"
ids=${SCRITTO_ENV:-$(git -C "$top" rev-parse --path-format=absolute --git-common-dir)/../.env.local}
if [ -f "$ids" ]; then
  set -a
  . "$ids"
  set +a
else
  echo "No .env.local, so signing in to Google, Microsoft and other services won't work in this build." >&2
fi
settings=$work/blood/core/build_settings.blood
put() { # name in build_settings.blood with its type, value
  grep -q "const $1 = " "$settings" || { echo "build_settings.blood has no $1" >&2; exit 1; }
  sed "s|const $1 = .*|const $1 = $2|" "$settings" >"$work/settings" && cat "$work/settings" >"$settings"
}
for id in GITHUB_CLIENT_ID LINEAR_CLIENT_ID TODOIST_CLIENT_ID MICROSOFT_CLIENT_ID GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET; do
  eval "put '$id: str' \"\\\"\${SCRITTO_$id:-}\\\"\""
done
put "LICENCE_SERVER: str" '"http://localhost:8000"'
name=Scritto
id=app.scritto.mail
if [ "${2:-}" = --demo ]; then
  put "HAS_DEMO_MAIL: bool" true
  name="$name Demo"
  id=$id.demo
fi

app="$out/$name.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
(cd "$work/blood" && blood build scrittoapp.main --release -o "$app/Contents/MacOS/Scritto" && blood build scrittomcp.main --release -o "$app/Contents/MacOS/scritto-mcp")
cp -R "$top/blood/fonts" "$app/Contents/Resources/fonts"
rm "$app/Contents/Resources/fonts/make_fonts.py"
"$top/blood/packaging/copy-licenses.sh" "$app/Contents/Resources/Licenses"
version=$(sed -n 's/.*"version": *"\(.*\)".*/\1/p' "$top/go/mygo.json")
sed "s/VERSION/$version/; s/IDENTIFIER/$id/; s/>NAME</>$name</" "$here/Info.plist" >"$app/Contents/Info.plist"
icons=$work/Scritto.iconset
mkdir "$icons"
for size in 16 32 128 256 512; do
  sips -z $size $size "$top/go/resources/icon.png" --out "$icons/icon_${size}x$size.png" >/dev/null
  sips -z $((2 * size)) $((2 * size)) "$top/go/resources/icon.png" --out "$icons/icon_${size}x$size@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/Scritto.icns"

identity=-
if security find-identity -p codesigning | grep -q "Scritto Local Signing"; then identity="Scritto Local Signing"; fi
codesign --force --sign "$identity" "$app/Contents/MacOS/scritto-mcp"
codesign --force --sign "$identity" "$app"
echo "$app"
