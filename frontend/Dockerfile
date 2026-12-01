# syntax=docker/dockerfile:1.7
# Snapyshops storefront (Next.js 15, standalone output) - production image.

ARG NODE_VERSION=22

# ---------- 1. dependencies ----------
FROM node:${NODE_VERSION}-alpine AS deps
RUN apk add --no-cache libc6-compat
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci --no-audit --no-fund

# ---------- 2. build ----------
FROM node:${NODE_VERSION}-alpine AS builder
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1

# next.config.ts bakes these into the build (rewrites + image hosts), and
# NEXT_PUBLIC_* values are inlined into the browser bundle. Changing any of
# them means rebuilding the image.
ARG API_INTERNAL_URL=http://host.docker.internal:8080
ARG NEXT_PUBLIC_R2_PUBLIC_URL=
ARG NEXT_PUBLIC_PLATFORM_META_PIXEL_ID=
ARG NEXT_PUBLIC_PLATFORM_TIKTOK_PIXEL_ID=
ENV API_INTERNAL_URL=$API_INTERNAL_URL \
    NEXT_PUBLIC_R2_PUBLIC_URL=$NEXT_PUBLIC_R2_PUBLIC_URL \
    NEXT_PUBLIC_PLATFORM_META_PIXEL_ID=$NEXT_PUBLIC_PLATFORM_META_PIXEL_ID \
    NEXT_PUBLIC_PLATFORM_TIKTOK_PIXEL_ID=$NEXT_PUBLIC_PLATFORM_TIKTOK_PIXEL_ID

COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

# ---------- 3. runtime ----------
FROM node:${NODE_VERSION}-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0

RUN addgroup -g 1001 -S nodejs && adduser -S nextjs -u 1001 -G nodejs

COPY --from=builder --chown=nextjs:nodejs /app/public ./public
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static
# Writable cache for next/image and fetch cache.
RUN mkdir -p .next/cache && chown -R nextjs:nodejs .next

USER nextjs
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:3000/login || exit 1

CMD ["node", "server.js"]
