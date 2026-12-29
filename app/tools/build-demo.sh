#!/bin/sh
# Builds the app with demo mail: tools/build-demo.sh OUT_FILE [--release]. It fills a new profile with made-up mail. The normal
# build has none of it.
set -eu
out=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
shift
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
"$(dirname "$0")/../packaging/copy-source.sh" "$work" --demo
cd "$work/app"
blood build scrittoapp.main "$@" -o "$out"
