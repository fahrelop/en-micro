import type { NextConfig } from "next";

// The public site has no backend of its own. It proxies ONLY the public lens
// API to the controller: the admin API (/api/v1) is not reachable through it.
// Rewrites are baked in at build time, so EM_API_URL must be set for build and dev.
const apiURL = process.env.EM_API_URL?.replace(/\/+$/, "");
if (!apiURL && process.env.NODE_ENV !== "test") {
  throw new Error("EM_API_URL is required: the controller URL the site proxies /api/lens/* to (e.g. http://127.0.0.1:8080)");
}

const config: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  env: { NEXT_PUBLIC_ABUSE_EMAIL: process.env.LENS_ABUSE_EMAIL ?? "abuse@en-micro.online" },
  async rewrites() {
    return {
      beforeFiles: [{ source: "/api/lens/:path*", destination: `${apiURL}/api/lens/:path*` }],
      afterFiles: [],
      fallback: [],
    };
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Frame-Options", value: "DENY" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
        ],
      },
    ];
  },
};

export default config;
