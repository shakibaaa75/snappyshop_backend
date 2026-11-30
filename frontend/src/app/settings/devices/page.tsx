"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { authApi } from "@/lib/api/auth";
import { teamHome } from "@/lib/api/team";
import { qk } from "@/lib/query/keys";

/**
 * Stable link for "New sign-in" security emails and notifications. Sends
 * each account type to its own Devices & sessions page.
 */
export default function DevicesRedirect() {
  const router = useRouter();
  const { data: me, isLoading } = useQuery({
    queryKey: qk.auth.me,
    queryFn: authApi.me,
    retry: false,
  });

  useEffect(() => {
    if (isLoading) return;
    if (!me) {
      router.replace(`/login?next=${encodeURIComponent("/settings/devices")}`);
    } else if (me.role === "SELLER" && me.storeSlug) {
      router.replace(`/seller/${me.storeSlug}/settings/devices-sessions`);
    } else if (me.role === "SELLER") {
      void teamHome().then((home) => router.replace(home ?? "/seller/setup"));
    } else if (me.role === "ADMIN") {
      router.replace("/admin");
    } else {
      router.replace("/account/settings#devices");
    }
  }, [me, isLoading, router]);

  return (
    <div className="flex min-h-screen items-center justify-center gap-2 text-sm text-neutral-500">
      <Loader2 className="h-4 w-4 animate-spin" /> Opening your devices…
    </div>
  );
}
