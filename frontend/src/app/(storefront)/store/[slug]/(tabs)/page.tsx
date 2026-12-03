import type { Metadata } from "next";
import { fetchStoreServer } from "@/lib/store-design/server";
import { storefrontUrl } from "@/lib/seo/canonical";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  // The layout loads the store too; the result is shared within the request.
  const [store, url] = await Promise.all([
    fetchStoreServer(slug),
    storefrontUrl(slug),
  ]);

  const d = store?.design;
  const name = d?.storeName?.trim() || slug.replace(/-/g, " ");
  const description =
    d?.description?.trim().slice(0, 160) ||
    `Shop ${name} - products from a trusted seller on Snapyshops.`;

  return {
    title: name,
    description,
    alternates: { canonical: url },
    robots: { index: true, follow: true },
    openGraph: {
      type: "website",
      url,
      title: name,
      description,
      siteName: name,
      images: d?.logoUrl ? [d.logoUrl] : undefined,
    },
  };
}

// Rendered by the persistent shell in ./layout.tsx.
export default function StorePage() {
  return null;
}
