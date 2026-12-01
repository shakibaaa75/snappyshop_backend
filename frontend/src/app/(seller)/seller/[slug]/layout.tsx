import { notFound } from "next/navigation";
import { getMemberships, requireUser } from "@/lib/server/session";
import { StorePageAccess, StoreWorkspace } from "@/components/seller/store-workspace";
import { SellerShell } from "./SellerShell";

export const dynamic = "force-dynamic";

export default async function SellerSlugLayout({
  children,
  params,
}: {
  children: React.ReactNode;
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const [me, stores] = await Promise.all([
    requireUser("/login"),
    getMemberships(),
  ]);
  const store = stores.find((item) => item.slug === slug);
  if (!store) notFound();
  const owner = store.id === me.id;
  return (
    <StoreWorkspace
      key={me.id + ":" + store.id}
      store={store}
      stores={stores}
      owner={owner}
    >
      <SellerShell initialMe={me}><StorePageAccess>{children}</StorePageAccess></SellerShell>
    </StoreWorkspace>
  );
}
