# Changes

## Backend (Go) - reviewed, not rebuilt here
- The Go module proxy is blocked in the review environment and the API needs Go 1.26, so the backend could NOT be
  compiled or its 95 test files run here. The review was a code read plus gofmt. Run `go vet ./... && go test ./...`
  once on your machine (or in CI) before first deploy.
- gofmt applied to 8 files (formatting only, no logic change).
- Reviewed: config validation (fails closed, rejects placeholder secrets, requires COOKIE_SECURE in production),
  CORS (no wildcards), HTTP server timeouts, graceful shutdown, no hardcoded secrets, no InsecureSkipVerify,
  no pprof, TOTP uses standard SHA-1 (RFC 6238). Nothing needed changing.
- Added: Dockerfile (multi-stage, static binary, non-root, healthcheck on /healthz), .dockerignore, .gitignore.
- One-off tools under backend/cmd (migratecategoryimages, backfillvariantprices, mailcheck, r2check) were kept;
  they are not part of the image. Delete the two migration tools once you have run them.

## Stack
- docker-compose.yml: caddy + web + api + redis (+ optional local mongo replica set), health-gated start order,
  only Caddy published, secrets passed explicitly per service, read-only containers, caps dropped.
- scripts/init-env.sh generates every secret; ADMIN_ALLOW_IPS locks /admin and /api/v1/admin in Caddy.

## Frontend: see CHANGES-frontend.md
