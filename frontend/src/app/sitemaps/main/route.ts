import type { NextRequest } from "next/server";
import { platformPageEntries, platformStoreEntries } from "@/lib/seo/sitemap-data";
import {
  cleanHost,
  isPlatformHost,
  notFoundResponse,
  unavailableResponse,
  urlsetXml,
  xmlResponse,
} from "@/lib/seo/site";

export const dynamic = "force-dynamic";

/** Marketplace pages + every published store that has products. */
export async function GET(req: NextRequest) {
  if (!isPlatformHost(cleanHost(req.headers.get("host")))) return notFoundResponse();

  const stores = await platformStoreEntries();
  if (!stores) return unavailableResponse();
  return xmlResponse(urlsetXml([...platformPageEntries(), ...stores]));
}
