import type { Metadata } from "next";
import { MARKETPLACE_MASCOT } from "@/lib/cdn";
import { Inter } from "next/font/google";
import { Providers } from "@/components/Providers";
import "./globals.css";

const fontSans = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
});

// Base for relative URLs in metadata (Open Graph images etc.).
const SITE_URL = (
  process.env.NEXT_PUBLIC_SITE_URL || "https://snapyshops.com"
).replace(/\/+$/, "");

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: "Snapyshops — Bangladesh Multi-Vendor Marketplace",
  icons: { icon: { url: MARKETPLACE_MASCOT, type: "image/svg+xml" } },
  description:
    "Discover unique products from trusted local sellers across Bangladesh.",
  openGraph: {
    type: "website",
    siteName: "Snapyshops",
    locale: "en_BD",
  },
  // Optional: only needed if you verify Search Console with the HTML-tag
  // method. The DNS (Domain property) method needs no code at all.
  verification: process.env.NEXT_PUBLIC_GOOGLE_SITE_VERIFICATION
    ? { google: process.env.NEXT_PUBLIC_GOOGLE_SITE_VERIFICATION }
    : undefined,
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className={`${fontSans.variable} font-sans antialiased`}>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
