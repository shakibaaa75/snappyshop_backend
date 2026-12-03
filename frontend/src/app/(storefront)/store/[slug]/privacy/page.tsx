import Link from "next/link";
import { notFound } from "next/navigation";
import { storePolicy } from "@/lib/store-design/policies";
import { fetchStoreServer } from "@/lib/store-design/server";
import { StorePrivacyChoices } from "@/components/tracking/tracking-provider";

type PageProps = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: PageProps) {
  const { slug } = await params;
  const store = await fetchStoreServer(slug);
  if (!store) notFound();
  return { title: storePolicy(store.design, "privacy").title };
}

export default async function Page({ params }: PageProps) {
  const { slug } = await params;
  const store = await fetchStoreServer(slug);
  if (!store) notFound();
  const { title, body } = storePolicy(store.design, "privacy");
  const base = `/store/${encodeURIComponent(slug)}`;
  return (
    <main className="mx-auto max-w-2xl space-y-5 px-5 py-8">
      <Link href={base} className="text-sm underline">Back to {store.design.storeName}</Link>
      <h1 className="break-words text-3xl font-semibold">{title}</h1>
      <div className="whitespace-pre-wrap break-words text-sm leading-7">{body}</div>
      <StorePrivacyChoices />
      <Link href={`${base}/contact`} className="inline-block text-sm underline">Contact {store.design.storeName}</Link>
    </main>
  );
}
