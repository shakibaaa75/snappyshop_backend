/**
 * Base URL for files stored in the R2 bucket (logos, card backgrounds, ...).
 *
 * Point NEXT_PUBLIC_R2_PUBLIC_URL at a custom domain connected to the bucket
 * (for example https://cdn.yourdomain.com) so pages never show the bucket's
 * own "pub-xxxx.r2.dev" address. Without the variable it falls back to the
 * old address, so nothing breaks before you set it up.
 */
const FALLBACK = "https://pub-26505cd19886412c924eeb2ebb98afb2.r2.dev";

export const CDN_BASE = (process.env.NEXT_PUBLIC_R2_PUBLIC_URL || FALLBACK).replace(/\/$/, "");

const MARKETPLACE_CDN = "https://cdn.snapyshops.com";
export const MARKETPLACE_ILLUSTRATIONS = MARKETPLACE_CDN + "/homepage_images_";
export const MARKETPLACE_LOGO = MARKETPLACE_CDN + "/logs/snapy.png";
export const MARKETPLACE_MASCOT = MARKETPLACE_CDN + "/logs/snapy-mascot.svg";

/** Old public R2 links and the custom domain address the same object keys. */
export function marketplacePhoto(url: string): string {
  const src = url.trim();
  return src.startsWith(FALLBACK + "/") ? MARKETPLACE_CDN + src.slice(FALLBACK.length) : src;
}

export function isMarketplaceCdnPhoto(url: string): boolean {
  return url.startsWith(MARKETPLACE_CDN + "/");
}
