#!/bin/sh
# Puts Scritto's licence and those of the work inside it in a new folder: packaging/copy-licenses.sh FOLDER
# Both packages call it. THIRD-PARTY-NOTICES.md names each file here. The fonts' licences are beside the fonts.
set -eu
blood=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$1"
cp "$blood/../LICENSE" "$blood/../TRADEMARK.md" "$blood/../THIRD-PARTY-NOTICES.md" "$1/"
cp "$blood/ui/LICENSE" "$1/Blood.txt"
cp "$blood/ui/THIRD-PARTY-NOTICES.md" "$1/Blood-third-party-notices.md"
cp "$blood/ui/UNICODE-LICENSE.txt" "$1/Unicode.txt"
cp "$blood/richtext/LICENSE-MYGO" "$1/MyGo.txt"
cp "$blood/emailpage/html/LICENSE" "$1/Go-html.txt"
cp "$blood/openssl/built/LICENSE.txt" "$1/OpenSSL.txt"
