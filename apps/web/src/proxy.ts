import { NextResponse, type NextRequest } from "next/server";

// Strict, per-request nonce CSP for pages Next.js renders. Paths served by
// the legacy builder are excluded (see `config.matcher`): it sends its own
// headers and has inline scripts that predate this policy.
export function proxy(request: NextRequest) {
  const nonce = Buffer.from(crypto.randomUUID()).toString("base64");
  const isDev = process.env.NODE_ENV === "development";
  const ga = "https://*.googletagmanager.com https://*.google-analytics.com https://*.analytics.google.com";
  const csp = [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${isDev ? " 'unsafe-eval'" : ""}`,
    `style-src 'self' 'nonce-${nonce}'${isDev ? " 'unsafe-inline'" : ""}`,
    `img-src 'self' blob: data: ${ga}`,
    "font-src 'self'",
    `connect-src 'self' ${ga}`,
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
    ...(isDev ? [] : ["upgrade-insecure-requests"]),
  ].join("; ");

  const requestHeaders = new Headers(request.headers);
  requestHeaders.set("x-nonce", nonce);
  requestHeaders.set("Content-Security-Policy", csp);
  if (!/^[A-Za-z0-9-]{8,64}$/.test(requestHeaders.get("x-request-id") ?? "")) {
    requestHeaders.set("x-request-id", crypto.randomUUID());
  }

  const response = NextResponse.next({ request: { headers: requestHeaders } });
  response.headers.set("Content-Security-Policy", csp);
  return response;
}

export const config = {
  matcher: [
    {
      // Everything except static assets and the legacy builder's paths
      // (/build, /api, /preview and the files its page loads).
      source:
        "/((?!_next/static|_next/image|favicon.ico|apple-icon.png|og.png|robots.txt|healthz|build|api|preview|app\\.js|styles\\.css|apple-touch-icon\\.png|icon-512\\.png).*)",
      missing: [
        { type: "header", key: "next-router-prefetch" },
        { type: "header", key: "purpose", value: "prefetch" },
      ],
    },
  ],
};
