# Changes made (no functions or designs were changed)

## Fixes that were blocking deployment
- tsconfig.json: `@/*` alias pointed to ./src/* (does not exist) -> ./*
- components/seller/store-workspace.tsx: lint error that failed `next build` (kept the full-page-load <a>, added an explicit eslint exception)
- lib/api/route.ts -> src/app/internal/revalidate/route.ts: the cache-purge endpoint was in a folder Next cannot serve
- next.config.ts: converted to proper TS export, added `output: "standalone"` for Docker, fixed typing

## Security
- next 15.5.27 -> 15.5.29: fixes the CRITICAL advisories (image-optimizer RCE via SVG, server-action DoS, response injection, edge cookie exposure)
- postcss pinned to >=8.5.31 (override) - fixes 4 advisories bundled inside next
- Remaining: zod 3.x "memory exhaustion" advisory (fix needs zod 4 = breaking change, not applied)
- Docker: non-root user, read-only filesystem, all capabilities dropped, no-new-privileges, memory limit
- Caddy blocks /internal/* from the internet; web container is not published, only Caddy on 80/443
- .env excluded from git and from the Docker image; .env.example added

## Cleanup
- Removed 22 unused source files, "VariantsEditor copy.tsx", stale notes, __MACOSX/.DS_Store/tsbuildinfo
- Removed unused deps: @tanstack/react-table, framer-motion, react-icons; Storybook/Playwright/Vite/Vitest dev tooling (no stories or .storybook folder existed; tests use node:test)
- Removed unused imports/variables; new scripts: typecheck, test

## Added
Dockerfile, .dockerignore, docker-compose.yml, deploy/Caddyfile, .env.example, .gitignore, README.md (VPS steps)

## File reorganisation (imports updated automatically, build + tests re-verified)
- Everything lives in src/ (app, components, lib, types, middleware.ts); tsconfig alias `@/*` -> ./src/*
- Renamed: Homeshell->HomeShell, Homesidebar->HomeSidebar, Authcontrols->AuthControls, Storecards->StoreCards,
  Storepreview->StorePreview, HeroSlideseditor->HeroSlidesEditor, Storelooksteaser->StoreLooksTeaser,
  api/froud->api/fraud, api/adminplans->api/adminPlans, api/adminsystem->api/adminSystem, store-design/utilts->utils
- Moved React files out of lib/ into components/store-design/shared/: cart.tsx, device-hint.tsx, card-style.tsx, PngTip.tsx
