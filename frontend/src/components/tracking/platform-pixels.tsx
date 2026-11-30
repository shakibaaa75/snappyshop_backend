"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { getConsent, hasPrivacySignal, subscribeConsent } from "@/lib/consent";
import { pixelRevokeConsent } from "@/lib/meta-pixel";
import { ttqRevokeConsent } from "@/lib/tiktok-pixel";
import { MetaPixel } from "./meta-pixel";
import { TikTokPixel } from "./tiktok-pixel";
import { ConsentBanner } from "./consent-banner";

/** Consent + "which pixels are loaded in this tab" use this name instead of a store slug. */
const PLATFORM = "__platform__";

// Inlined at build time, so each must be written out in full.
const META_ID = process.env.NEXT_PUBLIC_PLATFORM_META_PIXEL_ID || "";
const TIKTOK_ID = process.env.NEXT_PUBLIC_PLATFORM_TIKTOK_PIXEL_ID || "";

/**
 * The marketplace's OWN pixels (not a seller's). Render once in app/(public)/layout.tsx.
 * Set NEXT_PUBLIC_PLATFORM_META_PIXEL_ID and/or NEXT_PUBLIC_PLATFORM_TIKTOK_PIXEL_ID;
 * with neither set this renders nothing. Always waits for the visitor to press Accept,
 * and never runs when the browser sends Do Not Track / Global Privacy Control.
 */
export function PlatformPixels() {
  const hasPixels = !!META_ID || !!TIKTOK_ID;
  const [privacySignal, setPrivacySignal] = useState(false);
  const choice = useSyncExternalStore(
    subscribeConsent,
    () => getConsent(PLATFORM),
    () => "unset" as const,
  );

  useEffect(() => {
    if (!hasPixels) return;
    // A seller's pixel may still be loaded in this tab (client-side move from a
    // store to the marketplace). Start clean so its events don't follow the visitor.
    if (window.__sbdPixelStore && window.__sbdPixelStore !== PLATFORM) {
      window.location.reload();
      return;
    }
    setPrivacySignal(hasPrivacySignal());
  }, [hasPixels]);

  const allowed = hasPixels && !privacySignal && choice === "granted";

  useEffect(() => {
    if (allowed) window.__sbdPixelStore = PLATFORM;
    else if (window.__sbdPixelStore === PLATFORM) {
      pixelRevokeConsent();
      ttqRevokeConsent();
    }
  }, [allowed]);

  if (!hasPixels) return null;

  return (
    <>
      {allowed && META_ID ? <MetaPixel pixelId={META_ID} /> : null}
      {allowed && TIKTOK_ID ? <TikTokPixel pixelId={TIKTOK_ID} /> : null}
      {!privacySignal && choice === "unset" ? (
        <ConsentBanner storeSlug={PLATFORM} subject="This site" />
      ) : null}
    </>
  );
}
