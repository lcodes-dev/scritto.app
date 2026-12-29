#!/bin/sh
# Copies the app's code to FOLDER/app and writes in it what the build is given: packaging/copy-source.sh FOLDER [OPTION...]
# The sign-in ids come from .env.local in the repository's top folder, or from the environment. The code in the repository
# never has any of this, so that a copy that people build themselves asks for nothing.
#   --demo      made-up mail, with an id and a profile of its own
#   --licence   the trial and the licence, with the test key and a licence server at http://localhost:8000
#   --updates   updates, signed with the test key, from http://localhost:8001. SCRITTO_VERSION is then its version
#   --release   the ready-made app: the trial, the licence, updates and every sign-in. Stops when one of them is missing
set -eu
to=$1
shift
top=$(cd "$(dirname "$0")/../.." && pwd)
mkdir -p "$to"
cp -R "$top/app" "$to/app"
ids=${SCRITTO_ENV:-$(git -C "$top" rev-parse --path-format=absolute --git-common-dir)/../.env.local}
if [ -f "$ids" ]; then
  set -a
  . "$ids"
  set +a
fi
settings=$to/app/core/build_settings.blood
put() { # name in build_settings.blood, its type, value
  grep -q "const $1: $2 = " "$settings" || { echo "build_settings.blood has no $1" >&2; exit 1; }
  sed "s|const $1: $2 = .*|const $1: $2 = $3|" "$settings" >"$to/settings"
  mv "$to/settings" "$settings"
}
from_environment() { # name of a setting: its value is in SCRITTO_NAME
  eval "value=\${SCRITTO_$1:-}"
  [ -z "$value" ] || { put "$1" str "\"$value\""; return; }
  missing="$missing SCRITTO_$1"
}
missing=
for id in GITHUB_CLIENT_ID LINEAR_CLIENT_ID TODOIST_CLIENT_ID MICROSOFT_CLIENT_ID GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET; do from_environment $id; done
[ -z "$missing" ] || echo "Signing in won't work everywhere in this build. Missing in .env.local:$missing" >&2
test_key='"6kpsY-KcUgq-9VB7Ey7F-ZVHdq6-vnuSQh7qaRRG0iw"'
for option in "$@"; do
  case $option in
    --demo) put HAS_DEMO_MAIL bool true ;;
    --licence)
      put LICENCE_PUBLIC_KEY str "$test_key"
      put LICENCE_SERVER str '"http://localhost:8000"'
      ;;
    --updates)
      put UPDATES_PUBLIC_KEY str "$test_key"
      put RELEASES_ADDRESS str '"http://localhost:8001"'
      [ -z "${SCRITTO_VERSION:-}" ] || put VERSION str "\"$SCRITTO_VERSION\""
      ;;
    --release)
      from_environment LICENCE_PUBLIC_KEY
      from_environment UPDATES_PUBLIC_KEY
      [ -z "$missing" ] || { echo "A release needs all of these." >&2; exit 1; }
      ;;
    *)
      echo "There is no option $option." >&2
      exit 1
      ;;
  esac
done
