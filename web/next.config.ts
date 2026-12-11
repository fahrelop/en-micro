import type { NextConfig } from "next";

// The UI has no backend of its own: /api/* is proxied to the Go controller, so the
// browser stays same-origin and the HttpOnly em_session cookie works without CORS.
// Next.js bakes rewrites in at build time, so EM_API_URL must be set for `next build`
// as well as `next dev` (e.g. EM_API_URL=http://127.0.0.1:8080). Uploads go through
// this rewrite (streamed), never through a route handler (buffered, size-limited).
const apiURL = process.env.EM_API_URL?.replace(/\/+$/, "");
if (!apiURL && process.env.NODE_ENV !== "test") {
  throw new Error("EM_API_URL is required: the controller URL the UI proxies /api/* to (e.g. http://127.0.0.1:8080)");
}

const config: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  experimental: { proxyTimeout: 30 * 60 * 1000 }, // multi-GB dataset uploads
  async rewrites() {
    return {
      beforeFiles: [{ source: "/api/:path*", destination: `${apiURL}/api/:path*` }],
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
          { key: "Referrer-Policy", value: "same-origin" },
        ],
      },
    ];
  },
};

export default config;
