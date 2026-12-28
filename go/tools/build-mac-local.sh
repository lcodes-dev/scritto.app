#!/bin/sh
# Builds Scritto.app for this Mac with the sign-in client ids from the repo's .env.local, the test licence
# key and the local licence server, with scritto-mcp beside the app's executable. It ends up in
# build/darwin-<arch>/Scritto.app. Older builds go first, and Go's build cache once it grows past 10 GB;
# the mail profile is never touched.
set -eu
cd "$(dirname "$0")/.."
if git rev-parse -q --verify origin/main >/dev/null && ! git merge-base --is-ancestor origin/main HEAD; then
	echo "Warning: this checkout is behind origin/main (as of the last fetch), so this build may be older than one you ran before." >&2
fi
rm -rf build
cache="$(go env GOCACHE)"
if [ -d "$cache" ] && [ "$(du -sk "$cache" | cut -f1)" -gt 10485760 ]; then
	go clean -cache
fi
ids="$(git rev-parse --path-format=absolute --git-common-dir)/../.env.local"
if [ -f "$ids" ]; then
	set -a
	. "$ids"
	set +a
else
	echo "No .env.local, so signing in to Google, Microsoft and other services won't work in this build." >&2
fi
MYGO_LDFLAGS="-X scritto/core.googleClientID=${SCRITTO_GOOGLE_CLIENT_ID:-}\
 -X scritto/core.googleClientSecret=${SCRITTO_GOOGLE_CLIENT_SECRET:-}\
 -X scritto/core.microsoftClientID=${SCRITTO_MICROSOFT_CLIENT_ID:-}\
 -X scritto/core.githubClientID=${SCRITTO_GITHUB_CLIENT_ID:-}\
 -X scritto/core.linearClientID=${SCRITTO_LINEAR_CLIENT_ID:-}\
 -X scritto/core.todoistClientID=${SCRITTO_TODOIST_CLIENT_ID:-}\
 -X scritto/core.licencePublicKey=6kpsY-KcUgq-9VB7Ey7F-ZVHdq6-vnuSQh7qaRRG0iw\
 -X scritto/core.licenceServer=http://localhost:8000" \
	go run github.com/egoist/mygo/cmd/mygo build -skip-dmg -skip-notarize
app="build/darwin-$(go env GOARCH)/Scritto.app"
go build -o "$app/Contents/MacOS/scritto-mcp" ./cmd/scritto-mcp
licenses="$app/Contents/Resources/Licenses"
mkdir -p "$licenses"
cp ../LICENSE ../TRADEMARK.md ../THIRD-PARTY-NOTICES.md "$licenses/"
./tools/write-notices.sh >"$licenses/third-party-licenses.txt"
# The same signature on every build lets the keychain's "Always allow" last; see make-local-signing-identity.sh.
identity="-"
if security find-identity -p codesigning | grep -q "Scritto Local Signing"; then
	identity="Scritto Local Signing"
fi
codesign --force --sign "$identity" "$app/Contents/MacOS/scritto-mcp"
codesign --force --sign "$identity" "$app"
echo "$app"
