"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { LooksManager } from "@/components/seller/looks/LooksManager";
import { featureQueryKey, sellerFeatures } from "@/lib/features";

export default function TryTheLookClient() {
  const { slug } = useParams<{ slug: string }>();
  const { data, isLoading, isError } = useQuery({
    queryKey: [...featureQueryKey("try_the_look"), slug],
    queryFn: () => sellerFeatures.get("try_the_look"),
    refetchOnMount: "always",
  });

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-2xl font-semibold">Try the Look</h1>
        <p className="mt-1 text-sm text-muted-foreground">Create shoppable outfits using products from your store.</p>
      </header>
      {isLoading ? <p>Checking access…</p> : isError || !data ? (
        <p role="alert">Couldn’t load access for this store. Please try again.</p>
      ) : data.unlocked ? <LooksManager /> : data.status === "locked" ? (
        <div className="space-y-3 rounded-2xl border bg-card p-5">
          <p>Try the Look is included with Pro and Business.</p>
          <Link className="text-primary underline" href={`/seller/${slug}/subscription`}>View plans</Link>
        </div>
      ) : <p>Access has been disabled for this store. Contact support for help.</p>}
    </div>
  );
}
