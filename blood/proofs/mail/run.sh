#!/usr/bin/env bash
# Proof 1's connections: checks that the program says what is in expected.txt for each test server. Run it anywhere.
set -euo pipefail
cd "$(dirname "$0")/../.."
tools/build-openssl.sh
work=$(mktemp -d)
blood build proofs.mail.main -o "$work/mail" >/dev/null
python3 -W ignore proofs/mail/servers.py "$work" >"$work/servers" & servers=$!
trap 'kill $servers; rm -rf "$work"' EXIT
until grep -q ready "$work/servers"; do kill -0 $servers; sleep 0.1; done

say() { # name, then what the program gets
  printf '%-22s %s\n' "$1" "$("$work/mail" "${@:2}" 2>/dev/null | sed -E 's/(localhost:|port )[0-9]{4,}/\1…/; s/body of [0-9]+/body of …/')"
}
port_of() { awk -v name="$1" '$1 == name { print $2 }' "$work/servers"; }

{
  while read -r name port; do
    [ "$name" = ready ] && break
    how=direct; [[ $name = starttls* ]] && how=starttls; [[ $name = https* ]] && how=https
    say "$name" localhost "$port" $how "$work/ca.der"
  done <"$work/servers"
  say asked-by-address 127.0.0.1 "$(port_of for-an-address)" direct "$work/ca.der"
  say address-not-in-it 127.0.0.1 "$(port_of direct-ec)" direct "$work/ca.der"
  say refused localhost "$(port_of direct-ec)" direct "$work/ca.der" "$work/ec.der"
  say refused-authority localhost "$(port_of direct-ec)" direct "$work/ca.der" "$work/ca.der"
  say not-an-authority localhost "$(port_of direct-ec)" direct "$work/ec.der"
  say system-roots localhost "$(port_of direct-ec)" direct
  say nothing-there localhost 1 direct
  say no-such-name mail.example.invalid 993 direct
} | tee "$work/said"
diff proofs/mail/expected.txt "$work/said" && echo "All as expected."
