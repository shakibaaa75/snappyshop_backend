import type { NextRequest } from "next/server";
import {
  SITE_URL,
  cleanHost,
  isAdminHost,
  isPlatformHost,
  notFoundResponse,
  resolveCustomDomain,
  textResponse,
  unavailableResponse,
} from "@/lib/seo/site";

export const dynamic = "force-dynamic";

const lines = (xs: string[]) => xs.join("\n") + "\n";

/** Paths that are private or useless in search results, on every host. */
const PLATFORM_BLOCKED = [
  "/admin",
  "/seller",
  "/account",
  "/orders",
  "/settings",
  "/session",
  "/cart",
  "/checkout",
  "/wishlist",
  "/recently-viewed",
  "/search",
  "/login",
  "/register",
  "/forgot-password",
  "/reset-password",
  "/team-invitation",
  "/internal",
  "/api/",
  "/store/*/cart",
  "/store/*/checkout",
  "/store/*/order",
  "/store/*/wishlist",
];

const STORE_BLOCKED = [
  "/cart",
  "/checkout",
  "/order",
  "/wishlist",
  "/account",
  "/orders",
  "/login",
  "/register",
  "/forgot-password",
  "/reset-password",
  "/session",
  "/internal",
  "/api/",
];

/**
 * Like the sitemap, robots.txt answers per host, so a seller's own domain gets
 * its own file that points at its own /sitemap.xml.
 */
export async function GET(req: NextRequest) {
  const host = cleanHost(req.headers.get("host"));

  // The admin host must never be indexed.
  if (isAdminHost(host)) {
    return textResponse(lines(["User-agent: *", "Disallow: /"]));
  }

  if (isPlatformHost(host)) {
    return textResponse(
      lines([
        "User-agent: *",
        "Allow: /",
        ...PLATFORM_BLOCKED.map((p) => `Disallow: ${p}`),
        "",
        `Sitemap: ${SITE_URL}/sitemap.xml`,
      ]),
    );
  }

  const target = await resolveCustomDomain(host);
  if (target === undefined) return unavailableResponse();
  if (target === null) return notFoundResponse();

  return textResponse(
    lines([
      "User-agent: *",
      "Allow: /",
      ...STORE_BLOCKED.map((p) => `Disallow: ${p}`),
      "",
      `Sitemap: https://${target.domain}/sitemap.xml`,
    ]),
  );
}
