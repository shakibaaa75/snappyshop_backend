import Link from "next/link";

export const metadata = {
  alternates: { canonical: "/how-to-sell" },
  title: "How to create a website for your Facebook shop in Bangladesh | SnapyShops",
  description: "Build an online store, list your products, set delivery charges for Dhaka and share your shop link with Facebook customers.",
};

export default function Page() {
  return (
    <article className="mx-auto max-w-3xl px-5 py-10 sm:px-8 sm:py-16">
      <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">Create a website for your Facebook shop in Bangladesh</h1>
      <p className="mb-8 mt-3 leading-7 text-muted-foreground">Give Facebook customers one link where they can choose a size, check the price and place an order.</p>
      <section lang="bn" className="border-t py-6">
        <h2 className="text-lg font-semibold">ফেসবুক পেজের জন্য কীভাবে অনলাইন শপ তৈরি করবেন</h2>
        <p className="mt-2 leading-7">বিক্রেতা হিসেবে নিবন্ধন করে দোকানের নাম দিন এবং একটি ডিজাইন বেছে নিন। প্রথম পণ্যের ছবি, দাম ও মজুত যোগ করুন। ঢাকার ভেতরে ও বাইরে ডেলিভারি চার্জ ঠিক করে স্টোর প্রকাশ করুন। এরপর ফেসবুক পেজে ও পণ্যের পোস্টে দোকানের লিংক দিন।</p>
      </section>
      <section id="register" className="scroll-mt-[calc(var(--market-header-height,120px)+24px)] border-t py-6">
        <h2 className="text-lg font-semibold">Create your seller account</h2>
        <p className="mb-3 mt-2 leading-7 text-muted-foreground">Choose seller registration and follow the setup steps to verify your email and add your store details.</p>
        <Link href="/register?role=seller" className="font-medium underline underline-offset-4">Register as a seller</Link>
      </section>
      <section id="listings" className="scroll-mt-[calc(var(--market-header-height,120px)+24px)] border-t py-6">
        <h2 className="text-lg font-semibold">Prepare your listings</h2>
        <p className="mb-3 mt-2 leading-7 text-muted-foreground">In your seller dashboard, add photos, prices and stock. For products with sizes or colors, set up the available combinations.</p>
        <Link href="/seller/dashboard" className="font-medium underline underline-offset-4">Open seller dashboard</Link>
      </section>
      <section id="delivery" className="scroll-mt-[calc(var(--market-header-height,120px)+24px)] border-t py-6">
        <h2 className="text-lg font-semibold">Set delivery charges</h2>
        <p className="mb-3 mt-2 leading-7 text-muted-foreground">In your delivery settings, enter rates for inside and outside Dhaka. For example, a ৳1,200 hoodie with ৳60 delivery inside Dhaka totals ৳1,260. With ৳120 delivery outside Dhaka, the total is ৳1,320. Use your own rates.</p>
        <Link href="/seller/setup" className="font-medium underline underline-offset-4">Go to your store</Link>
      </section>
      <section className="border-t py-6">
        <h2 className="text-lg font-semibold">Publish and share your store</h2>
        <p className="mt-2 leading-7">Preview the storefront on your phone and check the available sizes and delivery charge. Publish it, copy the public store link to your Facebook page, and use the product link in the post featuring that item.</p>
      </section>
      <section id="orders" className="scroll-mt-[calc(var(--market-header-height,120px)+24px)] border-t py-6">
        <h2 className="text-lg font-semibold">Manage incoming orders</h2>
        <p className="mb-3 mt-2 leading-7 text-muted-foreground">Use Orders in the dashboard to review purchases, check selected variants and update delivery and payment status.</p>
        <Link href="/seller/dashboard" className="font-medium underline underline-offset-4">View seller dashboard</Link>
      </section>
    </article>
  );
}
