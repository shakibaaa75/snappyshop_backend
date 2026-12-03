import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { fetchProductServer } from "@/lib/store-design/server";
import { productUrl } from "@/lib/seo/canonical";
import { productJsonLd } from "@/lib/seo/product-jsonld";
import { JsonLd } from "@/components/seo/json-ld";
import ProductClient from "./product-client";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string; productId: string }>;
}): Promise<Metadata> {
  const { slug, productId } = await params;
  const data = await fetchProductServer(slug, productId);
  if (!data) return { title: `${slug} · Snapyshops` };

  const { product, store } = data;
  const url = await productUrl(slug, productId);
  const description = product.description?.trim().slice(0, 160) || undefined;
  const image = product.imageUrl || product.imageUrls?.[0];

  return {
    title: `${product.name} · ${store.design.storeName || slug}`,
    description,
    alternates: { canonical: url },
    robots: { index: true, follow: true },
    openGraph: {
      type: "website",
      url,
      title: product.name,
      description,
      images: image ? [image] : undefined,
    },
  };
}

export default async function ProductPage({
  params,
}: {
  params: Promise<{ slug: string; productId: string }>;
}) {
  const { slug, productId } = await params;
  const data = await fetchProductServer(slug, productId);

  if (!data) {
    notFound();
  }

  const { product, store } = data;
  const inStock =
    !store.design.vacationMode &&
    (product.combinations?.length
      ? product.combinations.some((c) => c.stock > 0)
      : product.stock > 0);

  return (
    <>
      <JsonLd
        data={productJsonLd({
          name: product.name,
          description: product.description,
          images: product.imageUrls?.length
            ? product.imageUrls
            : product.imageUrl
              ? [product.imageUrl]
              : [],
          url: await productUrl(slug, productId),
          price: product.price,
          inStock,
          sellerName: store.design.storeName,
          rating: product.rating,
          reviews: product.reviews,
        })}
      />
      <ProductClient
        slug={slug}
        productId={productId}
        initialStore={data.store}
        initialProduct={data.product}
      />
    </>
  );
}
