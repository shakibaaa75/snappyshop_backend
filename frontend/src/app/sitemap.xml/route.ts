import type { NextRequest } from "next/server";
import {
  PRODUCTS_PER_FILE,
  customDomainEntries,
  platformProductTotal,
} from "@/lib/seo/sitemap-data";
import {
  SITE_URL,
  cleanHost,
  indexXml,
  isAdminHost,
  isPlatformHost,
  notFoundResponse,
  resolveCustomDomain,
  unavailableResponse,
  urlsetXml,
  xmlResponse,
} from "@/lib/seo/site";

export const dynamic = "force-dynamic";

/**
 * /sitemap.xml answers for whichever host asked:
 *   snapyshops.com        -> sitemap index (pages + stores + product files)
 *   a seller's own domain -> that store's pages and products only
 * A domain is picked up as soon as the API says it is connected, so no
 * per-domain setup is needed.
 */
export async function GET(req: NextRequest) {
  const host = cleanHost(req.headers.get("host"));

  if (isAdminHost(host)) return notFoundResponse();

  if (isPlatformHost(host)) {
    const total = await platformProductTotal();
    if (total === null) return unavailableResponse();
    const files = Math.max(1, Math.ceil(total / PRODUCTS_PER_FILE));
    return xmlResponse(
      indexXml([
        `${SITE_URL}/sitemaps/main`,
        ...Array.from({ length: files }, (_, i) => `${SITE_URL}/sitemaps/products/${i + 1}`),
      ]),
    );
  }

  const target = await resolveCustomDomain(host);
  if (target === undefined) return unavailableResponse();
  if (target === null) return notFoundResponse();

  const entries = await customDomainEntries(target.slug, `https://${target.domain}`);
  if (!entries) return unavailableResponse();
  return xmlResponse(urlsetXml(entries));
}
