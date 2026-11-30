"use client";

import { useParams } from "next/navigation";
import { CartProvider } from "@/components/store-design/shared/cart";
import { ScrollToTop } from "@/components/store/ScrollToTop";

export default function StoreSlugLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const params = useParams<{ slug: string }>();
  const slug = params?.slug ?? "unknown";

  return (
    <CartProvider slug={slug}>
      <ScrollToTop />
      {children}
    </CartProvider>
  );
}
