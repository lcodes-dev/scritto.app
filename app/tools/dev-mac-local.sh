#!/bin/sh
# Runs Scritto from the source with hot reload, for working on it:
#   app/tools/dev-mac-local.sh
# A change to the screens (the TSX) shows in a second or two; a change to the
# Rust core rebuilds it (a debug build, quicker than the packaged one). Takes
# the sign-in client ids from .env.local, as build-mac-local.sh does, and checks
# licences with the local site (server/, on localhost:8000).
set -e
repository=$(cd "$(dirname "$0")/../.." && pwd)
if [ -f "$repository/.env.local" ]; then
  set -a
  . "$repository/.env.local"
  set +a
fi
export SCRITTO_LICENCE_PUBLIC_KEY="${SCRITTO_LICENCE_PUBLIC_KEY:-6kpsY-KcUgq-9VB7Ey7F-ZVHdq6-vnuSQh7qaRRG0iw}"
export SCRITTO_LICENCE_SERVER="${SCRITTO_LICENCE_SERVER:-http://localhost:8000}"
cd "$repository/app"
exec nsh dev "$@"
