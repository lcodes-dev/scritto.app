#!/bin/sh
# Puts Scritto's licence and those of the work inside it in a new folder: packaging/copy-licenses.sh FOLDER
# Both packages call it. THIRD-PARTY-NOTICES.md names each file here. The fonts' licences are beside the fonts.
set -eu
app=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$1"
cp "$app/../LICENSE" "$app/../TRADEMARK.md" "$app/../THIRD-PARTY-NOTICES.md" "$1/"
cp "$app/ui/LICENSE" "$1/Blood.txt"
cp "$app/ui/THIRD-PARTY-NOTICES.md" "$1/Blood-third-party-notices.md"
cp "$app/ui/UNICODE-LICENSE.txt" "$1/Unicode.txt"
cp "$app/richtext/LICENSE-MYGO" "$1/MyGo.txt"
cp "$app/emailpage/html/LICENSE" "$1/Go-html.txt"
cp "$app/openssl/built/LICENSE.txt" "$1/OpenSSL.txt"
