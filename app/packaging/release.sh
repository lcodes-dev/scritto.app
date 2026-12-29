#!/bin/sh
# Prepares a release on Lorenzo's Mac: packaging/release.sh. It makes the Mac app, takes the Linux app that GitHub built from the
# same code, signs the list of releases, and puts everything in a draft on GitHub, which nobody else sees until it is published.
# packaging/README.md says what it needs and how a release goes.
set -eu
repository=lcodes-dev/scritto.app
key=${SCRITTO_UPDATES_KEY:-$HOME/.config/scritto-release/updates.key}
here=$(cd "$(dirname "$0")" && pwd)
cd "$here/.."
version=$(packaging/version.sh)
commit=$(git rev-parse HEAD)
stop() { echo "$*" >&2; exit 1; }
[ -z "$(git status --porcelain)" ] || stop "Commit your changes first: a release is made of what is on GitHub."
git fetch -q origin main
[ "$commit" = "$(git rev-parse origin/main)" ] || stop "This isn't what is on main on GitHub. Pull or push first."
[ -f "$key" ] || stop "The key that signs updates isn't in $key."
! gh release view "v$version" --repo $repository >/dev/null 2>&1 || stop "v$version is on GitHub already. Raise VERSION in core/build_settings.blood."
run=$(gh run list --repo $repository --workflow release-linux.yml --commit "$commit" --status success --limit 1 --json databaseId --jq '.[].databaseId')
[ -n "$run" ] || stop "GitHub hasn't built the Linux app of this commit yet. Start it, and come back when it is done:
  gh workflow run release-linux.yml --repo $repository --ref main"

out=$(mktemp -d)
gh run download "$run" --repo $repository --name Scritto-linux --dir "$out"
packaging/mac/make-dmg.sh "$out"
# The list so far. Only a repository without any release has none.
newest=$(gh release list --repo $repository --exclude-drafts --exclude-pre-releases --limit 1 --json tagName --jq '.[].tagName')
[ -z "$newest" ] || gh release download "$newest" --repo $repository --pattern updates.txt --dir "$out"
blood build scrittorelease.main -o "$out/scrittorelease"
# The app that people have only takes a list signed with its own key.
settings_key=$(. "${SCRITTO_ENV:-$(git rev-parse --path-format=absolute --git-common-dir)/../.env.local}" && echo "$SCRITTO_UPDATES_PUBLIC_KEY")
[ "$("$out/scrittorelease" public-key "$key")" = "$settings_key" ] || stop "$key isn't the secret half of SCRITTO_UPDATES_PUBLIC_KEY."
"$out/scrittorelease" add "$key" "$out" "$version"
gh release create "v$version" --repo $repository --draft --target "$commit" --title "Scritto $version" --generate-notes \
  "$out/Scritto.dmg" "$out/Scritto.AppImage" "$out/updates.txt"
rm -rf "$out"
echo "Look at the draft, write what is new, and publish it. The apps find it within a day."
