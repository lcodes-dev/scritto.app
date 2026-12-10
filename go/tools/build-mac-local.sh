#!/bin/sh
# Builds the Go app for this Mac with the sign-in client ids from the repo's .env.local,
# and the test licence key and local licence server. Usage: tools/build-mac-local.sh <output file>
set -eu
cd "$(dirname "$0")/.."
set -a
. "$(git rev-parse --path-format=absolute --git-common-dir)/../.env.local"
set +a
go build -o "$1" -ldflags "\
 -X scritto/core.googleClientID=${SCRITTO_GOOGLE_CLIENT_ID:-}\
 -X scritto/core.googleClientSecret=${SCRITTO_GOOGLE_CLIENT_SECRET:-}\
 -X scritto/core.microsoftClientID=${SCRITTO_MICROSOFT_CLIENT_ID:-}\
 -X scritto/core.licencePublicKey=6kpsY-KcUgq-9VB7Ey7F-ZVHdq6-vnuSQh7qaRRG0iw\
 -X scritto/core.licenceServer=http://localhost:8000" ./cmd/scritto
