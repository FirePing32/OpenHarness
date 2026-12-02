import "server-only";
import { headers } from "next/headers";
import { env } from "@/env";

export type ApiStatus = {
  service: string;
  version: string;
  commit: string;
  uptimeSeconds: number;
  db: { status: "ok" | "down" | "not_configured"; latencyMs?: number; migrations?: number };
};

export type Reachability<T> = { ok: true; data: T } | { ok: false; error: string };

// Calls the internal control-plane API from server code only. The browser
// never talks to the API directly; Phase 1 adds a short-lived JWT here.
export async function getApiStatus(): Promise<Reachability<ApiStatus>> {
  const requestId = (await headers()).get("x-request-id") ?? undefined;
  try {
    const res = await fetch(`${env().API_INTERNAL_URL}/v1/status`, {
      cache: "no-store",
      signal: AbortSignal.timeout(3000),
      headers: requestId ? { "X-Request-Id": requestId } : undefined,
    });
    if (!res.ok) return { ok: false, error: `API answered HTTP ${res.status}` };
    return { ok: true, data: (await res.json()) as ApiStatus };
  } catch {
    // Network details stay in server logs; the page only says it is unreachable.
    return { ok: false, error: "API unreachable" };
  }
}
