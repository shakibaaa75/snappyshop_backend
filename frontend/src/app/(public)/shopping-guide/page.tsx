import Link from "next/link";

export const metadata = {
  alternates: { canonical: "/shopping-guide" },
  title: "How to compare products and sellers in Bangladesh | SnapyShops",
  description: "Compare hoodie prices, find best sellers and check buyer reviews before placing an order.",
};

export default function Page() {
  return (
    <article className="mx-auto max-w-3xl px-5 py-10 sm:px-8 sm:py-16">
      <h1 className="mb-6 text-3xl font-semibold tracking-tight sm:text-4xl">How to compare products and sellers in Bangladesh</h1>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Compare hoodie prices in Bangladesh</h2>
        <p className="my-3 leading-7 text-muted-foreground">Shopping for an oversized hoodie under ৳1,500? Compare the garment measurements with a hoodie you own. Check the fabric, available sizes and delivery charge. A ৳1,400 hoodie with ৳120 delivery comes to ৳1,520.</p>
        <Link className="font-medium underline underline-offset-4" href="/products?q=hoodie">Compare hoodie listings</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Find best-selling products</h2>
        <p className="my-3 leading-7 text-muted-foreground">Browse products sorted by top selling. For the best fit for you, read recent buyer reviews and compare the details buyers mention, such as fabric thickness or whether a size runs small.</p>
        <Link className="font-medium underline underline-offset-4" href="/products?sort=top_selling">Browse best sellers</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">How to check a seller before ordering</h2>
        <p className="my-3 leading-7 text-muted-foreground">Open the seller’s store and look for delivery and return information. A verified purchase review refers to a buyer’s order. To assess the seller, also check their product descriptions, recent feedback and replies.</p>
        <Link className="font-medium underline underline-offset-4" href="/sellers">Explore sellers</Link>
      </section>
    </article>
  );
}
