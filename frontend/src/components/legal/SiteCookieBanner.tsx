"use client";

import { useSyncExternalStore } from "react";
import { getSiteConsent, setSiteConsent, subscribeSiteConsent } from "@/lib/site-consent";
import { getConsent, hasPrivacySignal, setConsent, subscribeConsent } from "@/lib/consent";

export function usePlatformTracking() {
  return useSyncExternalStore(subscribe, () => !hasPrivacySignal() &&
    getSiteConsent() !== "denied" && getConsent("__platform__") !== "denied", () => false);
}

function subscribe(listener: () => void) {
  const site = subscribeSiteConsent(listener);
  const platform = subscribeConsent(listener);
  return () => { site(); platform(); };
}

export function CookieSettingsButton({className}: {className?: string}) {
  const allowed = usePlatformTracking();
  return <details className={className}>
    <summary className="cursor-pointer">Cookie settings</summary>
    <label className="mt-2 inline-flex items-center gap-2">
      <input type="checkbox" checked={allowed} onChange={event => {
        const choice = event.target.checked ? "granted" : "denied";
        setSiteConsent(choice);
        setConsent("__platform__", choice);
      }} />
      Allow marketplace measurement and advertising
    </label>
  </details>;
}
