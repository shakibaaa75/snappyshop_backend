import { notFound } from "next/navigation";
import { DeviceHintProvider } from "@/components/store-design/shared/device-hint";
import { getMobileHint } from "@/lib/store-design/device-hint-server";
import { fetchStoreServer } from "@/lib/store-design/server";
import { TrackingProvider } from "@/components/tracking/tracking-provider";
import StoreShell from "./store-shell";

export default async function StoreSlugLayout({
  children,
  params,
}: {
  children: React.ReactNode;
  params: Promise<{ slug: string }>;
}) {
  // Every storefront route (home, products, cart, checkout, order, wishlist)
  // goes through this check, so a retired or unknown address is a plain 404.
  // fetchStoreServer is memoized per request, so this adds no extra call for
  // pages that load the store anyway.
  const { slug } = await params;
  const store = await fetchStoreServer(slug);
  if (!store) notFound();

  const mobile = await getMobileHint();
  return (
    <DeviceHintProvider value={mobile}>
      <TrackingProvider storeSlug={slug}>
        <StoreShell>{children}</StoreShell>
      </TrackingProvider>
    </DeviceHintProvider>
  );
}
