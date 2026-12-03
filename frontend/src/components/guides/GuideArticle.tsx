import { MARKETPLACE_ILLUSTRATIONS } from "@/lib/cdn";
import Image from "next/image";
import type { ReactNode } from "react";

type Props = {
  title: string;
  introduction: string;
  illustration: "how-to-sell" | "shopping-guide" | "affiliate-guide";
  alt: string;
  caption: string;
  children: ReactNode;
};

export function GuideArticle({ title, introduction, illustration, alt, caption, children }: Props) {
  return (
    <article className="mx-auto grid w-full max-w-[var(--market-width)] gap-x-12 px-[var(--gutter)] py-8 sm:py-12 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)] lg:gap-x-16">
      <header className="mb-6">
        <h1 className="max-w-[28ch] text-3xl font-semibold tracking-tight sm:text-4xl lg:text-5xl">{title}</h1>
        <p className="mt-4 max-w-[68ch] text-lg leading-8 text-muted-foreground">{introduction}</p>
      </header>
      <figure className="mb-6 self-start lg:col-start-2 lg:row-span-2 lg:row-start-1">
        <div className="overflow-hidden rounded-2xl bg-[#fff0df]">
          <Image src={`${MARKETPLACE_ILLUSTRATIONS}/${illustration}.webp`} width={496} height={835} unoptimized alt={alt}
            className="mx-auto h-auto max-h-[22rem] w-full object-contain lg:max-h-none" />
        </div>
        <figcaption className="mt-3 text-sm leading-6 text-muted-foreground">{caption}</figcaption>
      </figure>
      <div className="min-w-0 lg:col-start-1 [&_p]:max-w-[76ch]">{children}</div>
    </article>
  );
}
