import { notFound } from "next/navigation";
import { storePolicy } from "@/lib/store-design/policies";
import { fetchStoreServer } from "@/lib/store-design/server";

type PageProps = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: PageProps) {
  const { slug } = await params;
  const store = await fetchStoreServer(slug);
  if (!store) notFound();
  return { title: storePolicy(store.design, "privacy").title };
}

// The persistent storefront layout renders this page with the active template.
export default function Page() {
  return null;
}
