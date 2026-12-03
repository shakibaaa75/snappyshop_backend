"use client";

import { useState } from "react";
import { Share2 } from "lucide-react";

export function ShareLink({ href, title, label, compact = false }: {
  href?: string;
  title: string;
  label: string;
  compact?: boolean;
}) {
  const [status, setStatus] = useState("");
  const [manualUrl, setManualUrl] = useState("");
  async function share() {
    const url = new URL(href ?? window.location.pathname, window.location.origin).href;
    setStatus("");
    setManualUrl("");
    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ title, url });
        return;
      } catch (error) {
        if (error instanceof Error && error.name === "AbortError") return;
      }
    }
    try {
      await navigator.clipboard.writeText(url);
      setStatus("Link copied");
    } catch {
      setManualUrl(url);
    }
  }
  return (
    <span className="inline-flex max-w-full flex-wrap items-center gap-1.5">
      <button type="button" title={label} aria-label={label} onClick={share}
        className={compact ? "inline-flex h-9 w-9 items-center justify-center rounded-full border" : "inline-flex items-center gap-1.5 text-sm hover:underline"}>
        <Share2 aria-hidden="true" className="h-4 w-4" />{!compact && label}
      </button>
      <span role="status" className="text-xs">{status}</span>
      {manualUrl && <input aria-label="Link to copy" readOnly value={manualUrl} autoFocus
        onFocus={(event) => event.currentTarget.select()} className="min-w-0 max-w-full rounded border px-2 py-1 text-sm text-black bg-white" />}
    </span>
  );
}
