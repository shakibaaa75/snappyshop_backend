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

### Lock the admin area to your IP (recommended)
In `.env`: `ADMIN_ALLOW_IPS=203.0.113.7` (your IP; space-separate several, CIDR allowed), then
`docker compose up -d caddy`. Everyone else gets a 404 for `/admin` and `/api/v1/admin/*`.
If your IP changes you can still edit `.env` on the server and reload.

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
