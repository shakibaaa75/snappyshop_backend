import Link from "next/link";
import { notFound } from "next/navigation";
import { fetchStoreServer } from "@/lib/store-design/server";

export const metadata = { title: "Terms & Conditions" };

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
      <h1 className="text-3xl font-semibold">Terms & Conditions</h1>
      <div className="space-y-4 text-sm leading-7">
        <p>You are shopping with {name}. Review the selected items, quantities, prices, delivery charge and payment method at checkout before submitting your order.</p>
        <p>Use accurate contact and delivery details so the store can fulfil your order. For a change, cancellation or problem with a delivery, contact the store with your order number.</p>
        {design.returnPolicy && <section><h2 className="font-semibold">Returns</h2><p>{design.returnPolicy}</p></section>}
        <Link href={`${base}/contact`} className="inline-block underline">Contact {name}</Link>
      </div>
    </main>
  );
}
