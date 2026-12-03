"use client";

import { useSyncExternalStore } from "react";
import { getConsent, hasPrivacySignal, setConsent, subscribeConsent } from "@/lib/consent";

export function PrivacyChoicesButton({storeSlug, requireConsent = false}: {
  storeSlug: string;
  requireConsent?: boolean;
}) {
  const allowed = useSyncExternalStore(subscribeConsent, () => {
    const choice = getConsent(storeSlug);
    return !hasPrivacySignal() && (requireConsent ? choice === "granted" : choice !== "denied");
  }, () => false);
  return <details className="px-4 py-1.5 text-center text-xs">
    <summary className="cursor-pointer underline">Privacy choices</summary>
    <label className="mt-2 inline-flex items-center gap-2">
      <input type="checkbox" checked={allowed} onChange={e => setConsent(storeSlug, e.target.checked ? "granted" : "denied")} />
      Allow optional measurement and advertising for this store
    </label>
  </details>;
}
