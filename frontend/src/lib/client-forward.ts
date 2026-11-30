/**
 * Hands the visitor's real IP and approximate location from this Next.js
 * server to the Go API, in one signed header.
 *
 * Why this exists: the API is called by this server (Vercel), not by the
 * visitor. Whatever the API's own edge (Render) adds describes Vercel's
 * machine, which is how a visitor in Bangladesh ended up "in India". The
 * facts about the visitor exist only here, in the headers Cloudflare or
 * Vercel put on the incoming request.
 *
 * Trust, in this order:
 *   1. The request came through Cloudflare when a hop in x-forwarded-for is a
 *      published Cloudflare edge address. Only then are CF-Connecting-IP and
 *      the CF-IP* headers believed (they cannot be forged by hitting
 *      *.vercel.app directly, because that request does not come from a
 *      Cloudflare address).
 *   2. On Vercel without Cloudflare, Vercel's own x-vercel-ip-* headers (set
 *      by the platform, not the visitor).
 *   3. Self-hosted (Caddy / Nginx): only when TRUST_PROXY_HEADERS=true, and
 *      then the address is the first one outside the trusted ranges.
 * City, region and country always come from ONE of these, never a mix, and
 * never from a data centre or from this server.
 *
 * The result is signed (HMAC-SHA256 with CLIENT_FORWARD_SECRET, shared with the
 * API) so a direct request to the API cannot claim any address or place.
 * Without the secret nothing is signed and the API falls back to what it can
 * verify on its own.
 *
 * Wire format, matching verifyForward in internal/middleware/proxy_trust.go:
 *   base64url(JSON {v,ip,city?,region?,country?,src?,ts}) + "." + base64url(HMAC)
 * the HMAC being taken over the first part exactly as sent.
 *
 * No "server-only" import and no Node APIs: this also runs in the edge
 * middleware.
 */

import {
  DEFAULT_TRUSTED,
  ipToString,
  isCloudflare,
  isTrusted,
  parseChain,
  parseIp,
  parseTrust,
  type IpBytes,
} from "@/lib/ip-trust";

export const FORWARD_HEADER = "x-sf-client";

/**
 * Headers that describe the visitor. Once the verified values are in the
 * signed header, these are removed from the request that continues to the API
 * so a stale or forged copy can never be mistaken for the real thing.
 * (x-forwarded-for stays: the platform rewrites it itself.)
 */
export const VISITOR_HEADERS = [
  "cf-connecting-ip",
  "cf-ipcity",
  "cf-ipcountry",
  "cf-ipcontinent",
  "cf-region",
  "cf-region-code",
  "cf-iplatitude",
  "cf-iplongitude",
  "cf-postal-code",
  "cf-timezone",
  "cf-metro-code",
  "true-client-ip",
  "x-real-ip",
  "x-vercel-ip-city",
  "x-vercel-ip-country",
  "x-vercel-ip-country-region",
  "x-vercel-ip-latitude",
  "x-vercel-ip-longitude",
  "x-vercel-ip-timezone",
  "x-vercel-ip-postal-code",
  "cloudfront-viewer-city",
  "cloudfront-viewer-country",
  "cloudfront-viewer-country-region-name",
] as const;

type Source = "cloudflare" | "vercel" | "cloudfront";

export type Visitor = {
  ip: string;
  city?: string;
  region?: string;
  country?: string;
  src?: Source;
  /** Debug only: how the address was found. */
  ipSource: string;
};

type Env = Record<string, string | undefined>;

function flag(v: string | undefined): boolean {
  return v === "true" || v === "1";
}

function place(raw: string | null, decode: boolean): string | undefined {
  if (!raw) return undefined;
  let v = raw;
  if (decode) {
    try {
      v = decodeURIComponent(v);
    } catch {
      /* keep as is */
    }
  }
  v = v.trim();
  // The API validates strictly again; this only keeps the header small and sane.
  if (!v || v.length > 60 || /[\u0000-\u001f<>"\\]/.test(v)) return undefined;
  return v;
}

function country(raw: string | null): string | undefined {
  const c = (raw ?? "").trim().toUpperCase();
  // XX = Cloudflare "unknown", T1 = Tor.
  return /^[A-Z]{2}$/.test(c) && c !== "XX" && c !== "T1" ? c : undefined;
}

function geo(h: Headers, src: Source) {
  const get = (n: string) => h.get(n);
  switch (src) {
    case "cloudflare":
      return {
        src,
        country: country(get("cf-ipcountry")),
        city: place(get("cf-ipcity"), false),
        region: place(get("cf-region"), false),
      };
    case "vercel":
      return {
        src,
        country: country(get("x-vercel-ip-country")),
        city: place(get("x-vercel-ip-city"), true),
        region: place(get("x-vercel-ip-country-region"), true),
      };
    case "cloudfront":
      return {
        src,
        country: country(get("cloudfront-viewer-country")),
        city: place(get("cloudfront-viewer-city"), false),
        region: place(get("cloudfront-viewer-country-region-name"), false),
      };
  }
}

/**
 * Works out who is visiting from the incoming request's headers, or returns
 * null when nothing can be verified (the API then uses its own fallback).
 */
export function resolveVisitor(h: Headers, env: Env = process.env): Visitor | null {
  const onVercel = env.VERCEL === "1";
  // Off Vercel this server can't see its own TCP peer, so forwarding headers
  // are believed only when the operator says a trusted proxy sits in front.
  if (!onVercel && !flag(env.TRUST_PROXY_HEADERS)) return null;

  const trust = parseTrust(env.TRUSTED_PROXY_CIDRS?.trim() || DEFAULT_TRUSTED);
  const providers = new Set(
    (env.TRUSTED_GEO_PROVIDERS ?? "cloudflare")
      .toLowerCase()
      .split(/[\s,]+/)
      .filter(Boolean),
  );
  if (onVercel) providers.add("vercel");

  const rawChain = onVercel
    ? (h.get("x-vercel-forwarded-for") ?? h.get("x-forwarded-for"))
    : h.get("x-forwarded-for");
  const chain = parseChain(rawChain); // null: malformed, ignore the whole header
  const hops: IpBytes[] = chain && chain.length ? chain : [];
  if (!hops.length) {
    const real = parseIp(h.get("x-real-ip"));
    if (real && !isTrusted(trust, real)) hops.push(real);
  }
  if (!hops.length) return null;

  // Walk from the right past trusted hops (same rule as the Go API).
  let clientIdx = 0;
  let found = false;
  for (let i = hops.length - 1; i >= 0; i--) {
    if (!isTrusted(trust, hops[i])) {
      clientIdx = i;
      found = true;
      break;
    }
  }
  let ip = hops[clientIdx];
  let ipSource = "x-forwarded-for";

  let viaCloudflare = false;
  for (let i = hops.length - 1; i >= 0; i--) {
    if (found && i === clientIdx) break;
    if (isCloudflare(trust, hops[i])) {
      viaCloudflare = true;
      break;
    }
  }

  if (viaCloudflare) {
    const cf = parseIp(h.get("cf-connecting-ip"));
    // A visitor is never a proxy address (Cloudflare behind Cloudflare).
    if (cf && !isTrusted(trust, cf)) {
      ip = cf;
      ipSource = "cf-connecting-ip";
    }
  } else if (onVercel) {
    // Vercel's platform header carries the connecting address.
    const real = parseIp(h.get("x-real-ip"));
    if (real && !isTrusted(trust, real)) {
      ip = real;
      ipSource = "x-real-ip";
    }
  }

  const visitor: Visitor = { ip: ipToString(ip), ipSource };

  // One provider only, and only one that vouches for this very address.
  if (viaCloudflare) {
    if (ipSource === "cf-connecting-ip" && providers.has("cloudflare")) {
      const g = geo(h, "cloudflare");
      if (g.country) Object.assign(visitor, g);
    }
  } else {
    for (const src of ["vercel", "cloudfront"] as const) {
      if (!providers.has(src)) continue;
      const g = geo(h, src);
      if (g.country) {
        Object.assign(visitor, g);
        break;
      }
    }
  }
  return visitor;
}

const enc = new TextEncoder();

function b64u(bytes: Uint8Array): string {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/** Signs a visitor description. Exported for tests. */
export async function signVisitor(
  v: Visitor,
  secret: string,
  nowMs: number = Date.now(),
): Promise<string> {
  const claims: Record<string, string | number> = {
    v: 1,
    ip: v.ip,
    ts: Math.floor(nowMs / 1000),
  };
  if (v.country) {
    claims.country = v.country;
    if (v.city) claims.city = v.city;
    if (v.region) claims.region = v.region;
    if (v.src) claims.src = v.src;
  }
  const body = b64u(enc.encode(JSON.stringify(claims)));
  const key = await crypto.subtle.importKey(
    "raw",
    enc.encode(secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const mac = await crypto.subtle.sign("HMAC", key, enc.encode(body));
  return `${body}.${b64u(new Uint8Array(mac))}`;
}

/**
 * The value for the x-sf-client header, or null when there is nothing
 * verifiable to say or no CLIENT_FORWARD_SECRET to sign it with.
 */
export async function signedVisitorHeader(
  h: Headers,
  env: Env = process.env,
): Promise<string | null> {
  const secret = env.CLIENT_FORWARD_SECRET;
  if (!secret || secret.length < 32) return null;
  const v = resolveVisitor(h, env);
  if (!v) return null;
  if (flag(env.CLIENT_FORWARD_DEBUG)) {
    // Restricted diagnostics: no cookies, tokens or other headers.
    console.log(
      JSON.stringify({
        msg: "client-forward",
        ip: v.ip,
        ip_source: v.ipSource,
        geo_provider: v.src ?? "",
        city: v.city ?? "",
        country: v.country ?? "",
      }),
    );
  }
  return signVisitor(v, secret);
}

/** Removes every header that claims to describe the visitor. */
export function stripVisitorHeaders(h: Headers): void {
  for (const name of VISITOR_HEADERS) h.delete(name);
}
