# Snapyshops - full stack for one VPS

```
frontend/   Next.js storefront + seller/admin UI   (Dockerfile inside)
backend/    Go API (MongoDB, Redis, R2, SSLCommerz)  (Dockerfile inside)
deploy/     Caddyfile (HTTPS, reverse proxy)
scripts/    init-env.sh (generates all secrets)
docker-compose.yml
```
Traffic: **Internet -> Caddy (80/443) -> web:3000 -> api:8080 -> Redis / MongoDB**.
Only Caddy is published. The API, Redis and MongoDB are reachable only inside the Docker network.
The browser talks to `/api/v1` on your own domain; the frontend forwards it to the API.

## Deploy on a Hostinger VPS (Ubuntu 22.04/24.04)
1. **DNS**: `A` records for `example.com` and `www` -> VPS IP.
2. **Server prep** (root):
   ```bash
   apt update && apt -y upgrade
   curl -fsSL https://get.docker.com | sh
   ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443/tcp && ufw allow 443/udp && ufw --force enable
   fallocate -l 2G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile
   echo '/swapfile none swap sw 0 0' >> /etc/fstab      # the Next.js build needs ~2 GB RAM
   ```
3. **Upload** this folder to `/opt/shopbd`.
4. **Configure**:
   ```bash
   cd /opt/shopbd
   ./scripts/init-env.sh        # creates .env + all random secrets (chmod 600)
   nano .env                    # DOMAIN, ACME_EMAIL, MONGODB_URI, ADMIN_*, SMTP_*, R2_*, SSLCOMMERZ_*
   ```
   Back up `.env` somewhere private. Losing `TOTP_ENCRYPTION_KEY` / `COURIER_ENCRYPTION_KEY` makes stored 2FA and courier credentials unreadable.
5. **Start**:
   ```bash
   docker compose up -d --build            # MongoDB Atlas
   # or, local MongoDB on this VPS:
   # set MONGODB_URI=mongodb://mongo:27017/?replicaSet=rs0 in .env, then
   docker compose --profile localdb up -d --build
   docker compose ps && docker compose logs -f api web
   ```
   The API refuses to start with a bad/missing setting and prints exactly which one.

### MongoDB
The API uses transactions, so MongoDB **must be a replica set**: Atlas (free tier works) or the bundled `localdb` profile.
With Atlas, add the VPS IP to Atlas "Network Access". With the local DB, back up the `mongo_data` volume
(e.g. nightly `docker exec shopbd-mongo-1 mongodump --archive --gzip > backup.gz`).

### Super Admin access from your Mac

1. On your Mac, update this repository and run `bash scripts/enroll-admin-mac.sh`.
   Enter the same temporary password at the PKCS#12 export and Keychain import prompts.
   The script installs a client identity in your login Keychain and prints an
   `ADMIN_DEVICE_SHA256=...` line. Only this public fingerprint belongs on the VPS.
2. In Cloudflare DNS, create a **DNS only** A record named `admin` pointing to your
   VPS public IPv4 address. TLS for this hostname must terminate at Caddy.
3. In `/opt/shopbd/.env`, paste the fingerprint line and configure `ADMIN_EMAIL`,
   `ADMIN_PASSWORD` and SMTP for verification codes. After updating the repository
   on the VPS, run `docker compose up -d --build api web caddy`.
4. Open `https://admin.snapyshops.com/admin/login` in Chrome or Safari on that Mac.
   Select the SnapyShops identity if asked, then enter your admin password and email code.
   Visitors without the matching key receive HTTP 404. Public storefront hosts also
   return 404 for the admin pages and API. Changing networks requires no configuration change.

To replace your Mac, enroll the new one and replace the fingerprint on the VPS.
To revoke a device immediately, clear the fingerprint and run
`docker compose up -d --force-recreate caddy`. Access defaults to closed.
Remove or update any older deployment that exposes the same admin application separately.

### Payments (SSLCommerz)
Leave `SSLCOMMERZ_SANDBOX=true` while testing. Switch to `false` with live store credentials when ready.
Gateway callbacks use `https://DOMAIN/api/v1/...` (already routed).

### Updating
```bash
docker compose up -d --build && docker image prune -f
```

### Seller custom domains
Uncomment the `on_demand_tls` block and catch-all site in `deploy/Caddyfile`, set `CUSTOM_DOMAIN_CNAME_TARGET`
(or `CUSTOM_DOMAIN_IPS`) in `.env`, then `docker compose up -d`.

### Before going live
- Replace placeholders in `frontend/src/lib/legal/content.ts` (company name, address, email, phone).
- Switch `SSLCOMMERZ_SANDBOX` to `false` only after a successful test order.
- Run `docker compose ps`: all services `healthy`.
