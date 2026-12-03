import Image from "next/image";
import { MARKETPLACE_ILLUSTRATIONS } from "@/lib/cdn";
import Link from "next/link";
import { LEGAL_META, type LegalDoc } from "@/lib/legal/content";

const LINKS = [
  { href: "/terms", label: "Terms & Conditions" },
  { href: "/privacy", label: "Privacy Policy" },
  { href: "/refund-policy", label: "Return & Refund Policy" },
  { href: "/cookie-policy", label: "Cookie Policy" },
];

/** Renders one legal document. */
export function LegalPage({ doc }: { doc: LegalDoc }) {
  return (
    <div className="mx-auto w-full max-w-[var(--market-width)] px-[var(--gutter)] py-8 sm:py-12">
      <header className="grid items-center gap-5 border-b pb-6 sm:grid-cols-[1fr_auto]">
        <div>
          <h1 className="text-3xl font-extrabold text-primary">{doc.title}</h1>
          <p className="mt-1 text-xs text-muted-foreground">
            Effective date: {LEGAL_META.effectiveDate} · Last updated:{" "}
            {LEGAL_META.lastUpdated}
          </p>
          <p className="mt-4 max-w-[72ch] leading-7 text-muted-foreground">{doc.intro}</p>
        </div>
        <Image src={`${MARKETPLACE_ILLUSTRATIONS}/${doc.slug}.webp`} alt="" width={623} height={623}
          unoptimized className="w-40 rounded-2xl sm:w-52 lg:w-64" />
      </header>

      <div className="mt-8 grid gap-8 md:grid-cols-[minmax(190px,1fr)_minmax(0,3fr)]">
        <nav
          aria-label="On this page"
          className="text-sm md:sticky md:top-[calc(var(--market-header-height,120px)+20px)] md:max-h-[calc(100dvh-var(--market-header-height,120px)-40px)] md:self-start md:overflow-y-auto md:pr-2"
        >
          <p className="mb-2 font-semibold">On this page</p>
          <ul className="space-y-1.5">
            {doc.sections.map((s) => (
              <li key={s.id}>
                <a
                  href={`#${s.id}`}
                  className="text-muted-foreground hover:text-primary"
                >
                  {s.title}
                </a>
              </li>
            ))}
          </ul>
        </nav>

        <article className="max-w-[83ch] space-y-8 text-base leading-7">
          {doc.sections.map((s) => (
            <section key={s.id} id={s.id} className="scroll-mt-[calc(var(--market-header-height,120px)+20px)]">
              <h2 className="mb-2 text-lg font-bold">{s.title}</h2>
              <div className="space-y-2">
                {s.body.map((line, i) =>
                  line.startsWith("- ") ? (
                    <ul key={i} className="list-disc pl-5">
                      <li>{line.slice(2)}</li>
                    </ul>
                  ) : (
                    <p key={i}>{line}</p>
                  ),
                )}
              </div>
            </section>
          ))}
        </article>
      </div>

      <div className="mt-12 border-t pt-6 text-sm">
        <p className="mb-2 font-semibold">Related policies</p>
        <div className="flex flex-wrap gap-4">
          {LINKS.filter((l) => l.href !== `/${doc.slug}`).map((l) => (
            <Link
              key={l.href}
              href={l.href}
              className="underline underline-offset-2 hover:text-primary"
            >
              {l.label}
            </Link>
          ))}
        </div>
      </div>
    </div>
  );
}
