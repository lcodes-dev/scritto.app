#!/usr/bin/env bash
# Builds the OpenSSL that is put inside Scritto, for this Mac or Linux computer: blood/tools/build-openssl.sh
# The libraries and headers go to blood/openssl/built, which isn't in git. It needs a C compiler, make and Perl, and does
# nothing when that version is there already.
#
# To move to a newer OpenSSL (every security fix needs a new Scritto), change the two values below. 3.5 gets fixes until
# April 2030.
set -euo pipefail

VERSION=3.5.10
SHA256=809c73022dfbda5dc7c6c6908cb838d59cbbace61c02f4e6b5cbf0b3c456ca03

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BUILT=$HERE/../openssl/built
# The oldest macOS that Info.plist allows, so the libraries run there too.
MACOS=$(sed -n 's/.*LSMinimumSystemVersion.*<string>\(.*\)<.string>.*/\1/p' "$HERE/../packaging/mac/Info.plist")
# Of all OpenSSL has, Scritto needs TLS 1.2 and 1.3 over sockets it opens itself. Nothing on the computer may change how it
# works: no settings file, no modules, no engines.
OPTIONS=(no-shared no-module no-dso no-autoload-config no-engine no-legacy no-apps no-tests no-docs
  no-ssl3 no-tls1 no-tls1_1 no-dtls no-quic no-comp no-psk no-srp no-cmp no-ocsp no-ct no-ui-console)

digest() { shasum -a 256 "$1" | cut -d ' ' -f 1; }

MADE_WITH="$(digest "${BASH_SOURCE[0]}") $(uname -sm) $MACOS"
[ "$(cat "$BUILT/made-with" 2>/dev/null)" != "$MADE_WITH" ] || exit 0

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
curl -fsSL --proto '=https' --retry 3 -o "$WORK/openssl.tar.gz" \
  "https://github.com/openssl/openssl/releases/download/openssl-$VERSION/openssl-$VERSION.tar.gz"
[ "$(digest "$WORK/openssl.tar.gz")" = "$SHA256" ] || { echo "build-openssl: checksum mismatch" >&2; exit 1; }
tar -xzf "$WORK/openssl.tar.gz" -C "$WORK"
cd "$WORK/openssl-$VERSION"
[ "$(uname -s)" != Darwin ] || export MACOSX_DEPLOYMENT_TARGET=$MACOS
if ! { ./Configure "${OPTIONS[@]}" --prefix="$WORK/out" --libdir=lib &&
  make -j"$(getconf _NPROCESSORS_ONLN)" && make install_dev; } >"$WORK/log" 2>&1; then
  tail -30 "$WORK/log" >&2
  exit 1
fi
rm -rf "$BUILT"
mkdir -p "$BUILT"
cp -R "$WORK/out/include" "$BUILT/include"
mkdir "$BUILT/lib"
cp "$WORK/out/lib/libssl.a" "$WORK/out/lib/libcrypto.a" "$BUILT/lib/"
cp LICENSE.txt "$BUILT/"
echo "$MADE_WITH" >"$BUILT/made-with"
echo "OpenSSL $VERSION is in $(cd "$BUILT" && pwd)"
