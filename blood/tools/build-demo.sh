#!/bin/sh
# Builds the app with demo mail: tools/build-demo.sh OUT_FILE [--release]. It fills a new profile with made-up mail. The normal
# build has none of it. The change is only made in a copy of the code.
set -eu
out=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
shift
here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R "$here" "$work/blood"
cd "$work/blood"
settings=core/build_settings.blood
sed 's/^pub const HAS_DEMO_MAIL: bool = false$/pub const HAS_DEMO_MAIL: bool = true/' "$here/$settings" >$settings
if cmp -s "$here/$settings" $settings; then echo "$settings has no HAS_DEMO_MAIL" >&2; exit 1; fi
blood build scrittoapp.main "$@" -o "$out"
