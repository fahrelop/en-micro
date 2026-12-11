import type { NextConfig } from "next";

// EM_API_URL set   -> /api/* is proxied to the real controller (same-origin for the browser).
// EM_API_URL unset -> /api/v1/* is served by the in-process mock (app/api/v1/[...path]/route.ts).
const apiURL = process.env.EM_API_URL?.replace(/\/+$/, "");

const config: NextConfig = {
  reactStrictMode: true,
  env: { NEXT_PUBLIC_EM_MOCK: apiURL ? "0" : "1" },
  async rewrites() {
    if (!apiURL) return { beforeFiles: [], afterFiles: [], fallback: [] };
    return {
      beforeFiles: [{ source: "/api/:path*", destination: `${apiURL}/api/:path*` }],
      afterFiles: [],
      fallback: [],
    };
  },
};

export default config;
