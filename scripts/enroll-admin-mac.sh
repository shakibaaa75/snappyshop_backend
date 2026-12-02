#!/bin/bash
set -euo pipefail

if [[ "$(uname -s)" != Darwin ]]; then
  echo 'Run this on the Mac you use for Super Admin.' >&2
  exit 1
fi

umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat > "$work/client.cnf" <<'CONFIG'
[req]
prompt = no
distinguished_name = name
x509_extensions = client
[name]
CN = SnapyShops Super Admin
[client]
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature
extendedKeyUsage = clientAuth
CONFIG

openssl req -new -x509 -newkey rsa:3072 -nodes -sha256 -days 365 \
  -config "$work/client.cnf" -keyout "$work/key.pem" -out "$work/client.pem"
echo 'Choose a temporary export password, then use it for Keychain import.'
openssl pkcs12 -export -name 'SnapyShops Super Admin' \
  -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1 \
  -inkey "$work/key.pem" -in "$work/client.pem" -out "$work/identity.p12"
security import "$work/identity.p12" -f pkcs12 -x \
  -k "$HOME/Library/Keychains/login.keychain-db"

fingerprint=$(openssl x509 -in "$work/client.pem" -outform der |
  openssl dgst -sha256 | awk '{print $NF}')
[[ "$fingerprint" =~ ^[a-f0-9]{64}$ ]]
printf '\nAdd this public fingerprint to the VPS .env file:\nADMIN_DEVICE_SHA256=%s\n' "$fingerprint"
