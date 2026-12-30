#!/bin/sh
# Builds "Scritto.app" for this Mac: packaging/mac/build-local.sh OUT_FOLDER [OPTION...]. Blood has to be installed, and
# `blood pkg fetch` run once in app/. The options are those of packaging/copy-source.sh, which also puts in the sign-in ids from
# .env.local. With --demo it is "Scritto Demo.app".
# With --release Apple's Developer ID signs it; make-dmg.sh does that. Otherwise the certificate of
# packaging/mac/make-local-signing-identity.sh does, and without that one every build asks for the keychain again.
set -eu
out=$(mkdir -p "$1" && cd "$1" && pwd)
shift
here=$(cd "$(dirname "$0")" && pwd)
top=$(cd "$here/../../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
name=Scritto
id=app.scritto.mail
identity=-
if security find-identity -p codesigning | grep -q "Scritto Local Signing"; then identity="Scritto Local Signing"; fi
# Apple only notarizes an app with the hardened runtime. Local builds have it too, so that they work the same.
time=--timestamp=none
for option in "$@"; do
  case $option in
    --demo)
      name="$name Demo"
      id=$id.demo
      ;;
    --release)
      identity="Developer ID Application"
      time=--timestamp
      security find-identity -v -p codesigning | grep -q "$identity" || { echo "There is no \"$identity\" certificate in the keychain." >&2; exit 1; }
      ;;
  esac
done
"$top/app/tools/build-openssl.sh"
"$top/app/packaging/copy-source.sh" "$work" "$@"

app="$out/$name.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
# Crash reports need the names of its functions, but not the rest that --symbols keeps, some of it beside the program.
(cd "$work/app" && blood build scrittoapp.main --release --symbols -o "$work/Scritto" && blood build scrittomcp.main --release -o "$app/Contents/MacOS/scritto-mcp")
strip -S -o "$app/Contents/MacOS/Scritto" "$work/Scritto"
# For Draft reply with Apple Intelligence. The framework is only in macOS 26 and later, and the program starts without it.
minimum=$(sed -n 's/.*LSMinimumSystemVersion<.key><string>\(.*\)<.string>.*/\1/p' "$here/Info.plist")
cp "$here/apple-draft.swift" "$work/main.swift"
xcrun swiftc -O -target "$(uname -m)-apple-macos$minimum" "$work/main.swift" -o "$app/Contents/MacOS/scritto-apple-draft"
cp -R "$top/app/fonts" "$app/Contents/Resources/fonts"
rm "$app/Contents/Resources/fonts/make_fonts.py"
"$top/app/packaging/copy-licenses.sh" "$app/Contents/Resources/Licenses"
version=$("$top/app/packaging/version.sh" "$work/app")
sed "s/VERSION/$version/; s/IDENTIFIER/$id/; s/>NAME</>$name</" "$here/Info.plist" >"$app/Contents/Info.plist"
icons=$work/Scritto.iconset
mkdir "$icons"
for size in 16 32 128 256 512; do
  sips -z $size $size "$top/brand/icon-paper.png" --out "$icons/icon_${size}x$size.png" >/dev/null
  sips -z $((2 * size)) $((2 * size)) "$top/brand/icon-paper.png" --out "$icons/icon_${size}x$size@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/Scritto.icns"

codesign --force --options runtime $time --sign "$identity" "$app/Contents/MacOS/scritto-mcp"
codesign --force --options runtime $time --sign "$identity" "$app/Contents/MacOS/scritto-apple-draft"
codesign --force --options runtime $time --sign "$identity" "$app"
echo "$app"
