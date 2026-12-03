import Image from "next/image";
import Link from "next/link";
import { MARKETPLACE_ILLUSTRATIONS } from "@/lib/cdn";
import { marketplaceContact } from "@/lib/marketplace-contact";

export const metadata = {
  title: "About SnapyShops | Independent shops in Bangladesh",
  description: "Meet SnapyShops, a marketplace based in Dhaka where shoppers discover independent stores and sellers build a storefront of their own.",
  alternates: { canonical: "/about" },
};

export default function Page() {
  return (
    <article className="mx-auto w-full max-w-[var(--market-width)] px-[var(--gutter)] py-8 sm:py-12">
      <header className="grid items-center gap-6 pb-8 lg:grid-cols-2 lg:gap-12">
        <div>
          <h1 className="text-3xl font-semibold tracking-tight sm:text-5xl">About SnapyShops</h1>
          <p className="mt-4 max-w-[56ch] text-lg leading-8">We’re a marketplace based in Dhaka, Bangladesh. Independent sellers run their own shops here. You can browse them together, then step into a shop to see the rest of its collection.</p>
          <p className="mt-3 max-w-[60ch] leading-7 text-muted-foreground">You might find a hoodie through a Facebook post and come back a week later for another colour. The product link takes you to that item, and the shop name gives you a way back to the people who sold it.</p>
        </div>
        <Image src={MARKETPLACE_ILLUSTRATIONS + "/34d22d85-8a55-4aba-9b62-c44d8fa3ef95.png"} alt="A seller photographs a hoodie, a shopper checks its measurements, and a creator shows two colours." width={1536} height={1024} unoptimized className="h-auto w-full rounded-2xl" />
      </header>

      <div className="grid gap-x-12 md:grid-cols-2 [&_section]:border-t [&_section]:py-6 [&_h2]:text-xl [&_h2]:font-semibold [&_p]:my-3 [&_p]:max-w-[65ch] [&_p]:leading-7 [&_p]:text-muted-foreground [&_a]:font-medium [&_a]:underline [&_a]:underline-offset-4">
        <section id="shopping" className="scroll-mt-[calc(var(--market-header-height,120px)+20px)]">
          <h2>Shop across independent stores</h2>
          <p>Open a product to see who sells it, which sizes or colours are available, and what it costs. Use the heart to save a shortlist. Before choosing, compare the measurements, delivery charge to your area and the shop’s exchange terms.</p>
          <Link href="/products">Explore the marketplace</Link>
        </section>
        <section id="selling" className="scroll-mt-[calc(var(--market-header-height,120px)+20px)]">
          <h2>Bring your own shop online</h2>
          <p>Start with something you already sell. Add photos, enter the stock for each size, and set delivery charges inside and outside Dhaka. Once your storefront is published, share its link on your Facebook page so customers can order directly.</p>
          <Link href="/how-to-sell">Read the selling guide</Link>
        </section>
        <section>
          <h2>Get to know a seller</h2>
          <p>A shop’s collection can tell you more than a single listing. Open the seller’s storefront to see what else they carry. When reading reviews, look for details that matter to you, such as whether the fabric feels heavy or how a sleeve fits.</p>
          <Link href="/sellers">Explore sellers</Link>
        </section>
        <section>
          <h2>Get help with an order</h2>
          <p>If the wrong size arrives or a parcel is missing an item, have your order number handy. In the Help Center, choose the topic that matches your question. For a general question about SnapyShops, email us at <a href={`mailto:${marketplaceContact.email}`}>{marketplaceContact.email}</a>.</p>
          <Link href="/help">Visit the Help Center</Link>
        </section>
      </div>
    </article>
  );
}
