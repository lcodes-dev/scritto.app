#!/bin/sh
# Makes, once, a code-signing certificate in the login keychain that build-local.sh signs local builds
# with. Every build then has the same signature, so macOS keeps an "Always allow" for the keychain between
# builds.
set -eu
name="Scritto Local Signing"
if security find-certificate -c "$name" >/dev/null 2>&1; then
  echo "$name is already in the keychain."
  exit 0
fi
folder="$(mktemp -d)"
trap 'rm -rf "$folder"' EXIT
cat > "$folder/certificate.conf" <<CONF
[req]
distinguished_name = name
x509_extensions = extensions
prompt = no
[name]
CN = $name
[extensions]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
CONF
/usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -config "$folder/certificate.conf" \
  -keyout "$folder/key.pem" -out "$folder/certificate.pem" 2>/dev/null
/usr/bin/openssl pkcs12 -export -inkey "$folder/key.pem" -in "$folder/certificate.pem" -name "$name" \
  -passout pass:scritto -out "$folder/identity.p12"
security import "$folder/identity.p12" -k login.keychain-db -P scritto -T /usr/bin/codesign
echo "$name is ready: the next packaging/mac/build-local.sh signs with it."
