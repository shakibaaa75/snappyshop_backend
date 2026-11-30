import { currentPath, requireUser } from "@/lib/server/session";

export const dynamic = "force-dynamic";

export default async function SellerAreaLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const path = await currentPath("/seller/dashboard");
  await requireUser(`/login?next=${encodeURIComponent(path)}`);
  return <>{children}</>;
}
