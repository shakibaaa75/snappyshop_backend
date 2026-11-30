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
