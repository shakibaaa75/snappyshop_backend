/**
 * Host-aware canonical URLs for storefront pages.
 *
 * The same storefront page is served on the marketplace (snapyshops.com/store/<slug>)
 * and, when a seller connected one, on the seller's own domain (/ and /products/<id>).
 * Each version must point to itself, so a seller's domain can be indexed.
 *
 * Reads the Host header, so use it only on pages that are already dynamic
 * (everything under app/(storefront)/store/[slug], whose layout reads headers).
 */
import "server-only";
import { headers } from "next/headers";
import { SITE_URL, cleanHost, isPlatformHost } from "./site";

export async function requestOrigin(): Promise<{
  origin: string;
  custom: boolean;
}> {
  const h = await headers();
  const host = cleanHost(h.get("host"));
  if (isPlatformHost(host)) return { origin: SITE_URL, custom: false };
  return { origin: `https://${host}`, custom: true };
}

/** `sub` is "" for the store home, "/products", or `/products/<id>`. */
export async function storefrontUrl(slug: string, sub = ""): Promise<string> {
  const { origin, custom } = await requestOrigin();
  if (custom) return `${origin}${sub || "/"}`;
  return `${origin}/store/${encodeURIComponent(slug)}${sub}`;
}

/** Marketplace product page: the preferred address on the platform host. */
export async function productUrl(slug: string, id: string): Promise<string> {
  const { origin, custom } = await requestOrigin();
  if (custom) return `${origin}/products/${encodeURIComponent(id)}`;
  return `${SITE_URL}/products/${encodeURIComponent(slug)}/${encodeURIComponent(id)}`;
}
