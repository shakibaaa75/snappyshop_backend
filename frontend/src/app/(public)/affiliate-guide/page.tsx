import { GuideArticle } from "@/components/guides/GuideArticle";
import Link from "next/link";

export const metadata = {
  alternates: { canonical: "/affiliate-guide" },
  title: "Affiliate marketing for fashion creators in Bangladesh | SnapyShops",
  description: "Learn how to choose a product, write a useful comparison and share an affiliate link with your Facebook audience.",
};

export default function Page() {
  return (
    <GuideArticle
      title="Affiliate marketing for fashion creators in Bangladesh"
      illustration="affiliate-guide"
      alt="A creator holds two hoodies up to her phone camera."
      caption="Film the two garments side by side so viewers can see the cut and colour in the same light."
      introduction="“Which one would you buy?” is a good place to start a fashion review. Give readers a budget, show them what you checked, and explain when you earn a commission."
    >
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Choose one buying question</h2>
        <p className="my-3 leading-7 text-muted-foreground">Start with a question your audience already asks, such as which hoodie fits a ৳1,500 budget. Choose two comparable listings and check their sizes, materials, prices and delivery charges.</p>
        <p className="my-3 leading-7 text-muted-foreground">Take a ৳1,500 gift budget. One hoodie costs ৳1,350 plus ৳120 delivery. Another costs ৳1,450 plus ৳100 delivery. The first leaves ৳30 to spare. The second goes ৳50 over. Include delivery to the buyer’s area so they can use your comparison.</p>
        <Link className="font-medium underline underline-offset-4" href="/products">Browse marketplace products</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Show how the products compare</h2>
        <p className="my-3 leading-7 text-muted-foreground">If you tried the hoodie, share your measurements and the size you wore. If you used the seller’s listing, say so. Explain who each option suits and add the date you checked the prices.</p>
        <p className="my-3 leading-7 text-muted-foreground">Try filming both pieces by the same window. Hold the cuffs up to the camera, turn the fabric inside out, and show where the hem falls. If you only have the listing photos, share what the size chart tells you and leave the feel of the fabric an open question.</p>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Share an affiliate link on Facebook</h2>
        <p className="my-3 leading-7 text-muted-foreground">If a merchant accepts you into its affiliate program, use the tracking link it provides. Tell readers when you may earn a commission. For a SnapyShops partnership question, select Business Partnerships in the Help Center.</p>
        <p className="my-3 leading-7 text-muted-foreground">Put the disclosure beside the link where a reader will see it before tapping. A simple line works: “If you buy through this link, I may earn a commission.” Check that the link opens the exact item you reviewed. If the price changes or the size sells out, update the post.</p>
        <Link className="font-medium underline underline-offset-4" href="/help">Ask about a partnership</Link>
      </section>
    </GuideArticle>
  );
}
