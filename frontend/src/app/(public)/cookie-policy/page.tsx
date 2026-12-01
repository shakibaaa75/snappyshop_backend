import type { Metadata } from "next";
import { LegalPage } from "@/components/legal/LegalPage";
import { cookiePolicy } from "@/lib/legal/content";

export const metadata: Metadata = {
  title: "Cookie Policy | Snapyshops",
  description:
    "The cookies and similar technologies Snapyshops uses, and how to control them.",
};

export default function Page() {
  return <LegalPage doc={cookiePolicy} />;
}
