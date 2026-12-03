import type { NextRequest } from "next/server";
import { platformProductChunk } from "@/lib/seo/sitemap-data";
import {
  cleanHost,
  isPlatformHost,
  notFoundResponse,
  unavailableResponse,
  urlsetXml,
  xmlResponse,
} from "@/lib/seo/site";

export const dynamic = "force-dynamic";

/** One slice of the marketplace's product URLs (3,000 per file). */
export async function GET(
  req: NextRequest,
  { params }: { params: Promise<{ page: string }> },
) {
  if (!isPlatformHost(cleanHost(req.headers.get("host")))) return notFoundResponse();

  const { page } = await params;
  const n = Number(page);
  if (!Number.isInteger(n) || n < 1 || n > 1000) return notFoundResponse();

  try {
    const entries = await platformProductChunk(n);
    if (entries.length === 0 && n > 1) return notFoundResponse();
    return xmlResponse(urlsetXml(entries));
  } catch {
    return unavailableResponse();
  }
}
