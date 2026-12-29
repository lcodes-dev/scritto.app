#!/usr/bin/env bash
# What ui.desktop does on Linux, against stand-ins for the desktop's services and the real GNOME keyring.
# Each line is what the program said; the lines set in under it are what the desktop was asked.
# It needs python3, dbus and gnome-keyring, and touches nothing of the person's own: its bus, keyring and home are new.
set -eu
cd "$(dirname "$0")/../.."
if [ -z "${PROOF_WORK:-}" ]; then
  export PROOF_WORK; PROOF_WORK=$(mktemp -d)
  trap 'rm -rf "$PROOF_WORK"' EXIT
  blood build proofs.desktop.main -o "$PROOF_WORK/desk" >/dev/null
  python3 -m venv "$PROOF_WORK/python" && "$PROOF_WORK/python/bin/pip" install -q dbus-next==0.2.3 2>/dev/null
  mkdir -p "$PROOF_WORK/home" "$PROOF_WORK/bin"
  printf '#!/bin/sh\necho "    xdg-open $1"\n' >"$PROOF_WORK/bin/xdg-open"; chmod +x "$PROOF_WORK/bin/xdg-open"
  HOME=$PROOF_WORK/home XDG_DATA_HOME= XDG_CONFIG_HOME= PATH=$PROOF_WORK/bin:$PATH dbus-run-session -- "$0"
  exit
fi

"$PROOF_WORK/python/bin/python" proofs/desktop/services.py & services=$!
echo -n made-up | gnome-keyring-daemon --unlock --components=secrets >/dev/null 2>&1
trap 'kill $services' EXIT
sleep 1
say() { echo "$*"; "$PROOF_WORK/desk" "$@" 2>&1 | sed 's/^/  = /;s/^  =     /    /'; }

say open
say open png jpg
say open ics
say save "notes è.txt"
say notify
say dismiss
say badge 12
say web https://example.com/a?b=1
say web file:///etc/passwd
say file /tmp/plan.pdf
say reveal "/tmp/plan è.pdf"
echo "first, then the app twice more"
"$PROOF_WORK/desk" first mailto:ada@example.com | sed 's/^/  = first: /' & first=$!
sleep 1
say first "mailto:bob@example.com?subject=Hi"
say first
wait $first
say kept ada
say keep ada "s3cret è"
say kept ada
say keep ada another
say kept ada
say forget ada
say kept ada
