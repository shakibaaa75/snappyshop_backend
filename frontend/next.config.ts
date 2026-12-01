import type { NextConfig } from "next";

// Docker passes API_INTERNAL_URL at build time.
const API = (process.env.API_INTERNAL_URL ?? "http://localhost:8080").replace(
  /\/+$/,
  "",
);

const r2Host = (() => {
  try {
    return new URL(process.env.NEXT_PUBLIC_R2_PUBLIC_URL ?? "").hostname;
  } catch {
    return null;
  }
})();

const imageHosts = [
  ...new Set(
    [
      "cdn.snapyshops.com",
      "pub-26505cd19886412c924eeb2ebb98afb2.r2.dev", // R2 public bucket
      r2Host, // R2 host from NEXT_PUBLIC_R2_PUBLIC_URL (custom domain later)
      "res.cloudinary.com", // older products uploaded before R2
      "lh3.googleusercontent.com", // Google sign-in profile pictures
    ].filter((h): h is string => Boolean(h)),
  ),
];

const nextConfig: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  productionBrowserSourceMaps: false,

  images: {
    remotePatterns: imageHosts.map((hostname) => ({
      protocol: "https",
      hostname,
      pathname: "/**",
    })),
  },

  async rewrites() {
    return [
      { source: "/api/v1/:path*", destination: `${API}/api/v1/:path*` },
    ];
  },

  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          {
            key: "Permissions-Policy",
            value: "camera=(), microphone=(), geolocation=(self)",
          },
          {
            key: "Strict-Transport-Security",
            value: "max-age=63072000; includeSubDomains",
          },
        ],
      },
    ];
  },
};

export default nextConfig;