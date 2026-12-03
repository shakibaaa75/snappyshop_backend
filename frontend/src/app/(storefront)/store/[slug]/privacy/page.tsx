import Link from "next/link";
import { notFound } from "next/navigation";
import { fetchStoreServer } from "@/lib/store-design/server";

export const metadata = { title: "Privacy Policy" };

export default async function Page({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const store = await fetchStoreServer(slug);
  if (!store) notFound();
  const design = store.design;
  const name = design.storeName;
  const base = `/store/${encodeURIComponent(slug)}`;

  return (
    <main className="mx-auto max-w-2xl space-y-5 px-5 py-8">
      <Link href={base} className="text-sm underline">Back to {name}</Link>
      <h1 className="text-3xl font-semibold">Privacy Policy</h1>
      <div className="space-y-4 text-sm leading-7">
        <p>When you place an order, {name} uses the contact details, delivery address and items you submit to process your purchase, arrange delivery and respond to order questions.</p>
        <p>Order details are shared with the services involved in fulfilling your order, such as the payment provider or courier. You can review optional measurement and advertising settings under Privacy choices.</p>
        <Link href={`${base}/contact`} className="inline-block underline">Contact {name}</Link>
      </div>
    </main>
  );
}
