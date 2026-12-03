/**
 * Shared SEO helpers: which host is this request for, which store does a
 * custom domain belong to, and small XML helpers for sitemaps.
 *
 * Server-only. Nothing here hard-codes a local address: the API address comes
 * from API_INTERNAL_URL and the platform hosts from PLATFORM_HOSTS (both are
 * already set in docker-compose.yml).
 */
import "server-only";

/* ------------------------------------------------------------------ */
/* Platform identity                                                   */
/* ------------------------------------------------------------------ */

export const PLATFORM_HOSTS = (process.env.PLATFORM_HOSTS ?? "")
  .split(",")
  .map((h) => h.trim().toLowerCase())
  .filter(Boolean);

/** Canonical public origin of the marketplace (no trailing slash). */
export const SITE_URL = (
  process.env.SITE_URL ||
  process.env.NEXT_PUBLIC_SITE_URL ||
  (PLATFORM_HOSTS[0] ? `https://${PLATFORM_HOSTS[0]}` : "https://snapyshops.com")
).replace(/\/+$/, "");

const SITE_HOST = new URL(SITE_URL).hostname.toLowerCase();
const ADMIN_HOST = (process.env.ADMIN_HOST ?? "").trim().toLowerCase();

export function cleanHost(raw: string | null | undefined): string {
  return (raw ?? "").toLowerCase().replace(/:\d+$/, "").replace(/\.$/, "");
}

export function isAdminHost(host: string): boolean {
  return Boolean(ADMIN_HOST) && host === ADMIN_HOST;
}

/** True for the marketplace's own hosts (and their subdomains). */
export function isPlatformHost(host: string): boolean {
  if (!host) return true;
  return [SITE_HOST, ...PLATFORM_HOSTS].some(
    (p) => host === p || host.endsWith(`.${p}`),
  );
}

/* ------------------------------------------------------------------ */
/* API access                                                          */
/* ------------------------------------------------------------------ */

export function apiBase(): string {
  const raw = process.env.API_INTERNAL_URL;
  if (!raw) throw new Error("API_INTERNAL_URL is not set");
  return `${raw.replace(/\/+$/, "")}/api/v1`;
}

/** GET a public API path. Returns null on any failure. */
export async function apiJson<T>(
  path: string,
  revalidate = 3600,
): Promise<T | null> {
  try {
    const res = await fetch(`${apiBase()}${path}`, {
      headers: { Accept: "application/json" },
      next: { revalidate },
      signal: AbortSignal.timeout(10_000),
    });
    if (!res.ok) return null;
    return (await res.json()) as T;
  } catch {
    return null;
  }
}

/* ------------------------------------------------------------------ */
/* Custom domains                                                      */
/* ------------------------------------------------------------------ */

export type CustomDomainTarget = { slug: string; domain: string };

const CACHE_MAX = 5000;
const domainCache = new Map<
  string,
  { t: CustomDomainTarget | null; exp: number }
>();

/**
 * Which store a seller's own domain serves.
 * null      -> not connected / not verified / plan lapsed (404)
 * undefined -> the API could not be reached (503, do not cache)
 */
export async function resolveCustomDomain(
  host: string,
): Promise<CustomDomainTarget | null | undefined> {
  const hit = domainCache.get(host);
  if (hit && hit.exp > Date.now()) return hit.t;

  const remember = (t: CustomDomainTarget | null, ms: number) => {
    if (domainCache.size >= CACHE_MAX) domainCache.clear();
    domainCache.set(host, { t, exp: Date.now() + ms });
    return t;
  };

  try {
    const res = await fetch(
      `${apiBase()}/domain/resolve?host=${encodeURIComponent(host)}`,
      {
        headers: { Accept: "application/json" },
        cache: "no-store",
        signal: AbortSignal.timeout(4000),
      },
    );
    if (res.status === 404) return remember(null, 30_000);
    if (!res.ok) return undefined;
    const body = (await res.json()) as Partial<CustomDomainTarget>;
    if (!body.slug || !body.domain) return undefined;
    return remember(
      { slug: body.slug, domain: body.domain.toLowerCase() },
      60_000,
    );
  } catch {
    return undefined;
  }
}

/* ------------------------------------------------------------------ */
/* XML                                                                 */
/* ------------------------------------------------------------------ */

const esc = (s: string) =>
  s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&apos;");

export type SitemapEntry = {
  loc: string;
  changefreq?: "daily" | "weekly" | "monthly";
  priority?: number;
};

export function urlsetXml(entries: SitemapEntry[]): string {
  const rows = entries
    .map(
      (e) =>
        `<url><loc>${esc(e.loc)}</loc>` +
        (e.changefreq ? `<changefreq>${e.changefreq}</changefreq>` : "") +
        (e.priority != null ? `<priority>${e.priority.toFixed(1)}</priority>` : "") +
        `</url>`,
    )
    .join("");
  return `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${rows}</urlset>`;
}

export function indexXml(locs: string[]): string {
  const rows = locs.map((l) => `<sitemap><loc>${esc(l)}</loc></sitemap>`).join("");
  return `<?xml version="1.0" encoding="UTF-8"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${rows}</sitemapindex>`;
}

const CACHE_HEADER = "public, s-maxage=3600, stale-while-revalidate=86400";

export function xmlResponse(body: string): Response {
  return new Response(body, {
    headers: {
      "Content-Type": "application/xml; charset=utf-8",
      "Cache-Control": CACHE_HEADER,
    },
  });
}

export function textResponse(body: string, status = 200): Response {
  return new Response(body, {
    status,
    headers: {
      "Content-Type": "text/plain; charset=utf-8",
      "Cache-Control": status === 200 ? CACHE_HEADER : "no-store",
    },
  });
}

export const notFoundResponse = () => textResponse("Not found", 404);
export const unavailableResponse = () =>
  new Response("Temporarily unavailable", {
    status: 503,
    headers: { "Cache-Control": "no-store", "Retry-After": "60" },
  });
