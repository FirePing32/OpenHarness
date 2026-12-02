import type { NextConfig } from "next";

// The pre-Next.js builder (Go, cmd/openharness) keeps serving the agent
// builder until its React port lands in Phase 1. Next.js is the front door:
// `/build` and every path Next.js does not handle itself fall through to it.
// Rewrites are fixed at build time, so the default is the compose service name.
const builder = process.env.BUILDER_INTERNAL_URL ?? "http://builder:7070";

const securityHeaders = [
  { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains; preload" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=()" },
  { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
];

const nextConfig: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  // Coolify's proxy and Cloudflare compress; compressing here would buffer
  // the builder's streamed chat responses (server-sent events).
  compress: false,
  // Pages render per request so each gets a fresh CSP nonce (see src/proxy.ts).
  cacheComponents: false,
  turbopack: {
    // The repo root has other lockfiles (Go, QA); this app is its own workspace.
    root: process.cwd(),
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  experimental: {
    // Proxied builder requests include multi-second builds and long streamed
    // chats; the default 30 s would cut them off.
    proxyTimeout: 600_000,
  },
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
  async rewrites() {
    return {
      beforeFiles: [{ source: "/build", destination: `${builder}/` }],
      afterFiles: [],
      fallback: [{ source: "/:path*", destination: `${builder}/:path*` }],
    };
  },
};

export default nextConfig;
