/** schema.org Product data, for Google rich results (price, stock, rating). */
export type ProductLdInput = {
  name: string;
  description?: string;
  images?: string[];
  url: string;
  price: number;
  inStock: boolean;
  sellerName?: string;
  rating?: number;
  reviews?: number;
};

export function productJsonLd(p: ProductLdInput): Record<string, unknown> {
  const images = (p.images ?? []).filter((u) => /^https?:\/\//.test(u));
  return {
    "@context": "https://schema.org",
    "@type": "Product",
    name: p.name,
    ...(p.description ? { description: p.description.slice(0, 500) } : {}),
    ...(images.length ? { image: images.slice(0, 6) } : {}),
    url: p.url,
    ...(p.sellerName
      ? { brand: { "@type": "Brand", name: p.sellerName } }
      : {}),
    offers: {
      "@type": "Offer",
      url: p.url,
      price: p.price,
      priceCurrency: "BDT",
      availability: p.inStock
        ? "https://schema.org/InStock"
        : "https://schema.org/OutOfStock",
      ...(p.sellerName
        ? { seller: { "@type": "Organization", name: p.sellerName } }
        : {}),
    },
    ...(p.reviews && p.reviews > 0 && p.rating
      ? {
          aggregateRating: {
            "@type": "AggregateRating",
            ratingValue: Number(p.rating.toFixed(1)),
            reviewCount: p.reviews,
          },
        }
      : {}),
  };
}
