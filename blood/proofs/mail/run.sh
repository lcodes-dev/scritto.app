#!/usr/bin/env bash
# Proof 1's connections: what the program says for each test server. Run it anywhere.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
blood build proofs.mail.main -o "$work/mail" >/dev/null
python3 proofs/mail/servers.py "$work" >"$work/servers" & servers=$!
trap 'kill $servers; rm -rf "$work"' EXIT
until grep -q ready "$work/servers"; do kill -0 $servers; sleep 0.1; done
while read -r name port; do
  [ "$name" = ready ] && break
  how=direct; [[ $name = starttls* ]] && how=starttls
  printf '%-18s ' "$name"; "$work/mail" localhost "$port" $how "$work/ca.pem" 2>/dev/null || true
done <"$work/servers"
printf '%-18s ' "system-roots"; "$work/mail" localhost "$(awk '/direct-ec/{print $2}' "$work/servers")" direct 2>/dev/null || true
printf '%-18s ' "nothing-there"; "$work/mail" localhost 1 direct 2>/dev/null || true
printf '%-18s ' "no-such-name"; "$work/mail" mail.example.invalid 993 direct 2>/dev/null || true
