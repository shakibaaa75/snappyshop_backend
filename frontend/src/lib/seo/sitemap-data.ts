/**
 * Builds the URL lists for the sitemaps from the Go API's public endpoints:
 *   GET /marketplace/sellers   GET /marketplace/products   GET /store/{slug}/products
 * New stores and products show up on their own (lists are cached for ~1 hour).
 */
import "server-only";
import { SITE_URL, apiJson, type SitemapEntry } from "./site";

const API_PAGE = 60; // max page size of the /marketplace endpoints
const API_PAGES_PER_FILE = 50;
const BATCH = 10; // parallel API calls per step
/** URLs per product sitemap file (the Google limit is 50,000). */
export const PRODUCTS_PER_FILE = API_PAGE * API_PAGES_PER_FILE;

const enc = encodeURIComponent;

/* ------------------------------------------------------------------ */
/* Marketplace (snapyshops.com)                                        */
/* ------------------------------------------------------------------ */

const PLATFORM_PAGES: Array<[string, number]> = [
  ["", 1],
  ["/products", 0.8],
  ["/sellers", 0.7],
  ["/pricing", 0.5],
  ["/how-to-sell", 0.5],
  ["/shopping-guide", 0.5],
  ["/affiliate-guide", 0.5],
  ["/about", 0.4],
  ["/help", 0.4],
  ["/terms", 0.2],
  ["/privacy", 0.2],
  ["/refund-policy", 0.2],
  ["/cookie-policy", 0.2],
];

export function platformPageEntries(): SitemapEntry[] {
  return PLATFORM_PAGES.map(([path, priority]) => ({
    loc: `${SITE_URL}${path}`,
    changefreq: path === "" ? "daily" : "weekly",
    priority,
  }));
}

type SellersPage = {
  sellers?: Array<{ slug: string; productCount: number }>;
  total?: number;
};

/** Every published store that has at least one product. null = API error. */
export async function platformStoreEntries(): Promise<SitemapEntry[] | null> {
  const out: SitemapEntry[] = [];
  for (let page = 1; page <= 1000; page++) {
    const data = await apiJson<SellersPage>(
      `/marketplace/sellers?page=${page}&limit=${API_PAGE}`,
    );
    if (!data) return page === 1 ? null : out;
    const items = data.sellers ?? [];
    for (const s of items) {
      // Empty stores are thin pages: keep them out until they have products.
      if (s.slug && s.productCount > 0) {
        out.push({
          loc: `${SITE_URL}/store/${enc(s.slug)}`,
          changefreq: "daily",
          priority: 0.8,
        });
      }
    }
    if (items.length < API_PAGE || page * API_PAGE >= (data.total ?? 0)) break;
  }
  return out;
}

type ProductsPage = {
  products?: Array<{ id: string; seller?: { slug?: string } }>;
  total?: number;
};

export async function platformProductTotal(): Promise<number | null> {
  const data = await apiJson<ProductsPage>(`/marketplace/products?page=1&limit=1`);
  return data ? (data.total ?? 0) : null;
}

/** File n (1-based) of the product sitemaps. Throws when the API fails. */
export async function platformProductChunk(n: number): Promise<SitemapEntry[]> {
  const first = (n - 1) * API_PAGES_PER_FILE + 1;
  const last = first + API_PAGES_PER_FILE - 1;
  const out: SitemapEntry[] = [];
  const seen = new Set<string>(); // a product can move between pages mid-run

  for (let start = first; start <= last; start += BATCH) {
    const pages: number[] = [];
    for (let p = start; p < start + BATCH && p <= last; p++) pages.push(p);

    const results = await Promise.all(
      pages.map((p) =>
        apiJson<ProductsPage>(`/marketplace/products?page=${p}&limit=${API_PAGE}`),
      ),
    );

    let finished = false;
    for (const r of results) {
      if (!r) throw new Error("products API failed");
      const items = r.products ?? [];
      for (const p of items) {
        if (p.id && p.seller?.slug) {
          const loc = `${SITE_URL}/products/${enc(p.seller.slug)}/${enc(p.id)}`;
          if (seen.has(loc)) continue;
          seen.add(loc);
          out.push({ loc, changefreq: "weekly", priority: 0.7 });
        }
      }
      if (items.length < API_PAGE) finished = true;
    }
    if (finished) break;
  }
  return out;
}

/* ------------------------------------------------------------------ */
/* One seller's own domain                                             */
/* ------------------------------------------------------------------ */

type StoreProductsPage = {
  products?: Array<{ id: string }>;
  hasMore?: boolean;
};

/**
 * Everything on a seller's own domain. `origin` is https://<their domain>;
 * paths are the ones the middleware maps to /store/<slug>/...
 * null = the API failed before anything could be listed.
 */
export async function customDomainEntries(
  slug: string,
  origin: string,
): Promise<SitemapEntry[] | null> {
  const out: SitemapEntry[] = [
    { loc: `${origin}/`, changefreq: "daily", priority: 1 },
    { loc: `${origin}/products`, changefreq: "daily", priority: 0.8 },
    { loc: `${origin}/about`, changefreq: "monthly", priority: 0.4 },
    { loc: `${origin}/contact`, changefreq: "monthly", priority: 0.4 },
    { loc: `${origin}/privacy`, changefreq: "monthly", priority: 0.2 },
    { loc: `${origin}/terms`, changefreq: "monthly", priority: 0.2 },
  ];

  for (let page = 1; page <= 1000; page++) {
    const data = await apiJson<StoreProductsPage>(
      `/store/${enc(slug)}/products?page=${page}&limit=200`,
      600,
    );
    if (!data) return page === 1 ? null : out;
    for (const p of data.products ?? []) {
      if (p.id) {
        out.push({
          loc: `${origin}/products/${enc(p.id)}`,
          changefreq: "weekly",
          priority: 0.7,
        });
      }
    }
    if (!data.hasMore) break;
  }
  return out;
}
