# Sourced by fill.sh and film.sh, from the folder blood: a screen, the stand-ins for GitHub and Jira, and the app on a Tuesday morning.
# Set $folder first: it has the profile and the key of its passwords.
jobs=()
# Without shared memory, a frame is copied to the screen in one go.
export DISPLAY=:$((200 + RANDOM % 300)) TZ=Europe/Rome MESA_VK_WSI_DEBUG=noshm
Xvfb "$DISPLAY" -screen 0 2400x1350x24 -noreset >/dev/null 2>&1 & jobs+=($!)
# Scritto only talks to servers whose certificate it can check. The app, and nothing else on the computer, sees a list with this one in it.
certificates=$(mktemp -d); trap 'kill "${jobs[@]}" 2>/dev/null; rm -rf "$certificates"' EXIT
new_key=(-newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 365)
openssl req -x509 "${new_key[@]}" -subj "/CN=Film" -keyout "$certificates/ca-key.pem" -out "$certificates/ca.pem" 2>/dev/null
openssl req -x509 "${new_key[@]}" -subj "/CN=127.0.0.1" -addext "subjectAltName=IP:127.0.0.1" -addext "basicConstraints=critical,CA:FALSE" \
  -CA "$certificates/ca.pem" -CAkey "$certificates/ca-key.pem" -keyout "$certificates/key.pem" -out "$certificates/server.pem" 2>/dev/null
cat /etc/ssl/certs/ca-certificates.crt "$certificates/ca.pem" >"$certificates/list.crt"
python3 proofs/video/services.py 8471 "$certificates/server.pem" "$certificates/key.pem" & jobs+=($!)
sleep 1; echo 'Xft.dpi: 192' | xrdb -merge; xset r off

# Opens a build in the profile, with a clock that runs so many times slower.
open_app() {
  local clock; clock="@2027-01-12 09:41:00 x$(python3 -c "print(1 / $2)")"
  unshare -m sh -c 'mount --bind "$0" /etc/ssl/certs/ca-certificates.crt && exec "$@"' "$certificates/list.crt" \
    env LD_PRELOAD=/usr/\$LIB/faketime/libfaketimeMT.so.1 FAKETIME="$clock" dbus-run-session -- "$1" --profile "$folder/profile" --key-file "$folder/key" --size 1200,675 >>"$folder/app.txt" 2>&1 &
  sleep "$(python3 -c "print(3 + $2)")"
}
close_app() { pkill -f -- "--profile $folder/profile" || true; sleep 1; }
in_database() { python3 -c 'import sqlite3, sys; db = sqlite3.connect(sys.argv[1]); [print(*row) for part in sys.argv[2].split(";") for row in db.execute(part)]; db.commit()' "$folder/profile/scritto.sqlite" "$1"; }
