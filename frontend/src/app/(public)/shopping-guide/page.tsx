import { GuideArticle } from "@/components/guides/GuideArticle";
import Link from "next/link";

export const metadata = {
  alternates: { canonical: "/shopping-guide" },
  title: "How to compare products and sellers in Bangladesh | SnapyShops",
  description: "Compare hoodie prices, find best sellers and check buyer reviews before placing an order.",
};

export default function Page() {
  return (
    <GuideArticle
      title="How to compare products and sellers in Bangladesh"
      illustration="shopping-guide"
      alt="A shopper measures a sweatshirt across the chest with a tape."
      caption="Lay a favourite sweatshirt flat and measure from one underarm seam to the other. Compare that width with the seller’s chart."
      introduction="Two hoodies can carry the same size label and fit quite differently. Before you order, there are three things worth checking: how it fits, what it costs delivered, and what happens if it arrives with a problem."
    >
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Compare hoodie prices in Bangladesh</h2>
        <p className="my-3 leading-7 text-muted-foreground">Shopping for an oversized hoodie under ৳1,500? Compare the garment measurements with a hoodie you own. Check the fabric, available sizes and delivery charge. A ৳1,400 hoodie with ৳120 delivery comes to ৳1,520.</p>
        <p className="my-3 leading-7 text-muted-foreground">Check how the seller took the measurement. If your sweatshirt measures 54 cm across the chest, that is about 108 cm around. A chart that says “chest 108 cm” may describe the same garment. If the chart gives body measurements instead, ask the seller how much room the cut allows.</p>
        <Link className="font-medium underline underline-offset-4" href="/products?q=hoodie">Compare hoodie listings</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Find best-selling products</h2>
        <p className="my-3 leading-7 text-muted-foreground">Browse products sorted by top selling. For the best fit for you, read recent buyer reviews and compare the details buyers mention, such as fabric thickness or whether a size runs small.</p>
        <p className="my-3 leading-7 text-muted-foreground">Look for reviews from people who bought your size. A customer who says the sleeves ran short and includes their height gives you more to work with than a star rating alone. If the reviews cover several versions of the item, check which one the photo shows.</p>
        <Link className="font-medium underline underline-offset-4" href="/products?sort=top_selling">Browse best sellers</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">How to check a seller before ordering</h2>
        <p className="my-3 leading-7 text-muted-foreground">Open the seller’s store and look for delivery and return information. A verified purchase review refers to a buyer’s order. To assess the seller, also check their product descriptions, recent feedback and replies.</p>
        <p className="my-3 leading-7 text-muted-foreground">Read the exchange instructions before choosing between two sizes. Can you exchange a size that fits poorly? Who pays the return delivery charge? If the listing leaves either question open, ask the shop before ordering and keep its reply with your order details.</p>
        <Link className="font-medium underline underline-offset-4" href="/sellers">Explore sellers</Link>
      </section>
    </GuideArticle>
  );
}
