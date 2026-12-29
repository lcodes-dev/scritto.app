#!/bin/sh
# Makes the Scritto.dmg that people download, on a Mac: packaging/mac/make-dmg.sh OUT_FOLDER [OPTION...]
# Without options it is the ready-made app, signed and notarized. packaging/README.md says what that needs, once.
# With options of packaging/copy-source.sh, such as --updates, it is one to try on this Mac: signed as build-local.sh does, and
# not notarized.
set -eu
out=$(mkdir -p "$1" && cd "$1" && pwd)
shift
here=$(cd "$(dirname "$0")" && pwd)
is_release=
if [ $# = 0 ]; then
  is_release=1
  set -- --release
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
"$here/build-local.sh" "$work/disk" "$@"
ln -s /Applications "$work/disk/Applications"
hdiutil create -quiet -volname Scritto -srcfolder "$work/disk" -fs HFS+ -format UDZO "$work/Scritto.dmg"
if [ -n "$is_release" ]; then
  codesign --sign "Developer ID Application" --timestamp "$work/Scritto.dmg"
  xcrun notarytool submit "$work/Scritto.dmg" --keychain-profile scritto --wait | tee "$work/answer"
  if ! grep -q "status: Accepted" "$work/answer"; then
    echo "Apple refused it. To see why: xcrun notarytool log ID --keychain-profile scritto" >&2
    exit 1
  fi
  xcrun stapler staple "$work/Scritto.dmg"
  # As another Mac judges it after downloading.
  spctl --assess --type open --context context:primary-signature --verbose "$work/Scritto.dmg"
fi
mv "$work/Scritto.dmg" "$out/"
echo "$out/Scritto.dmg"
