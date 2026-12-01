# Snapyshops storefront (Next.js 15)

Multi-vendor marketplace frontend: Next.js App Router, TypeScript, Tailwind v4.
It talks to the separate **Go API** (`API_INTERNAL_URL`) - that API is not part
of this repository and must be running for the site to work.

## Local development
```bash
npm ci
npm run dev          # http://localhost:3000   (API expected on http://localhost:8080)
npm run typecheck && npm run lint && npm test
```

## Deployment
See the README in the parent folder (full stack: Caddy + this frontend + the Go API + Redis).
This folder contains only the frontend Dockerfile; build args are set by the parent docker-compose.yml.
