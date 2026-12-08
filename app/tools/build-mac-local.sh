#!/bin/sh
# Builds Scritto for trying it on this Mac with real accounts:
#   app/tools/build-mac-local.sh            then open app/.nsh/out/Scritto.app
# The sign-in client ids come from .env.local at the top of the repository
# (never committed), for example:
#   SCRITTO_GOOGLE_CLIENT_ID=1234-abc.apps.googleusercontent.com
#   SCRITTO_GOOGLE_CLIENT_SECRET=GOCSPX-...
#   SCRITTO_MICROSOFT_CLIENT_ID=00000000-0000-0000-0000-000000000000
# Without them, Gmail, Outlook and Google Calendar say sign-in isn't available.
# Licences are checked with the local site (server/, on localhost:8000) and its test key.
set -e
repository=$(cd "$(dirname "$0")/../.." && pwd)
if [ -f "$repository/.env.local" ]; then
  set -a
  . "$repository/.env.local"
  set +a
fi
export SCRITTO_LICENCE_PUBLIC_KEY="${SCRITTO_LICENCE_PUBLIC_KEY:-6kpsY-KcUgq-9VB7Ey7F-ZVHdq6-vnuSQh7qaRRG0iw}"
export SCRITTO_LICENCE_SERVER="${SCRITTO_LICENCE_SERVER:-http://localhost:8000}"
for name in SCRITTO_GOOGLE_CLIENT_ID SCRITTO_GOOGLE_CLIENT_SECRET SCRITTO_MICROSOFT_CLIENT_ID; do
  eval "value=\${$name:-}"
  if [ -z "$value" ]; then echo "Note: $name isn't set, so that sign-in stays off in this build."; fi
done

cd "$repository/app"
nsh package --target macos
cargo build --release --manifest-path "$repository/Cargo.toml" -p scritto-core --bin scritto-mcp
app="$repository/app/.nsh/out/Scritto.app"
cp "$repository/target/release/scritto-mcp" "$app/Contents/MacOS/scritto-mcp"
codesign --force --deep --sign - "$app"
echo "Built $app"
