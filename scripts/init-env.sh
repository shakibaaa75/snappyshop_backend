#!/usr/bin/env bash
# Creates .env from .env.example and fills every generated secret. Never overwrites an existing .env.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -e .env ] && { echo ".env already exists - not touching it."; exit 0; }
command -v openssl >/dev/null || { echo "openssl is required"; exit 1; }
cp .env.example .env
set_val() { # key value
  python3 - "$1" "$2" <<'PY'
import sys,re
k,v=sys.argv[1],sys.argv[2]
s=open('.env').read()
s=re.sub(r'(?m)^'+re.escape(k)+r'=.*$', lambda m: k+'='+v, s)
open('.env','w').write(s)
PY
}
for k in JWT_SECRET CLIENT_FORWARD_SECRET REVALIDATE_SECRET INTERNAL_AUTH_SECRET CUSTOM_DOMAIN_ASK_TOKEN COURIER_FINGERPRINT_KEY; do
  set_val "$k" "$(openssl rand -hex 32)"
done
for k in TOTP_ENCRYPTION_KEY COURIER_ENCRYPTION_KEY; do
  set_val "$k" "$(openssl rand -base64 32)"
done
chmod 600 .env
echo "Created .env with generated secrets. Now edit it: DOMAIN, ACME_EMAIL, MONGODB_URI, ADMIN_*, SMTP_*, R2_*, SSLCOMMERZ_*"
echo "BACK UP the TOTP_/COURIER_ keys: losing them makes stored 2FA and courier credentials unreadable."
