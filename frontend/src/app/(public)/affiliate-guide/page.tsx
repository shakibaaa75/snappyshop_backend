import Link from "next/link";

export const metadata = {
  alternates: { canonical: "/affiliate-guide" },
  title: "Affiliate marketing for fashion creators in Bangladesh | SnapyShops",
  description: "Learn how to choose a product, write a useful comparison and share an affiliate link with your Facebook audience.",
};

export default function Page() {
  return (
    <article className="mx-auto max-w-3xl px-5 py-10 sm:px-8 sm:py-16">
      <h1 className="mb-6 text-3xl font-semibold tracking-tight sm:text-4xl">Affiliate marketing for fashion creators in Bangladesh</h1>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Choose one buying question</h2>
        <p className="my-3 leading-7 text-muted-foreground">Start with a question your audience already asks, such as which hoodie fits a ৳1,500 budget. Choose two comparable listings and check their sizes, materials, prices and delivery charges.</p>
        <Link className="font-medium underline underline-offset-4" href="/products">Browse marketplace products</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Show how the products compare</h2>
        <p className="my-3 leading-7 text-muted-foreground">If you tried the hoodie, share your measurements and the size you wore. If you used the seller’s listing, say so. Explain who each option suits and add the date you checked the prices.</p>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Share an affiliate link on Facebook</h2>
        <p className="my-3 leading-7 text-muted-foreground">If a merchant accepts you into its affiliate program, use the tracking link it provides. Tell readers when you may earn a commission. For a SnapyShops partnership question, select Business Partnerships in the Help Center.</p>
        <Link className="font-medium underline underline-offset-4" href="/help">Ask about a partnership</Link>
      </section>
    </article>
  );
}
