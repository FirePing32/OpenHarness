# Threat model

Scope: the Phase 0 stack on a single Coolify server (`web`, `api`, `builder`, `migrate`, Neon Postgres). It is reviewed again at the start of each phase. Phase 1 adds accounts and stored secrets, so the "planned" rows become blocking for that release.

## Assets

| Asset | Why it matters |
|---|---|
| Server and Coolify host | Root here means every container, every secret and the deploy pipeline |
| Neon connection strings | Full read/write access to all platform data |
| Visitors' model API keys (pasted into the Test step) | Their money; held in builder memory only |
| Platform data (Phase 1+: users, orgs, saved harnesses) | Privacy and integrity of customers' agents |
| Build pipeline and agent binaries | A tampered binary runs on users' machines with their keys |
| Availability on a 2 vCPU / 4 GB box | One noisy visitor can starve everyone |

## Trust boundaries

```
Visitor browser ─[1]─▶ Coolify proxy (TLS) ─▶ web ─[2]─▶ api ─[3]─▶ Neon
                                               └──[2]──▶ builder ─[4]─▶ the internet (model APIs, MCP, fetch tool)
GitHub (main) ─[5]─▶ Coolify build ─▶ images
```

1. **Internet → web.** Everything a visitor sends is untrusted, including headers.
2. **web → api / builder.** Docker network only; neither service has a domain or host port.
3. **api → Neon.** TLS (`sslmode=require`); credentials from Coolify env.
4. **builder → internet.** Visitor-chosen specs make outbound calls; this is the SSRF boundary.
5. **Source → deploy.** Whatever lands on `main` deploys to staging.

## STRIDE

| # | Threat | Where | Mitigation (now) | Planned |
|---|---|---|---|---|
| S1 | Spoofed client IP to dodge rate limits | builder | Client IP from the last `X-Forwarded-For` hop (the one Coolify's proxy appended); Next.js's proxy passes XFF through without adding to it | Rate limits move to the edge (Cloudflare) |
| S2 | Spoofed `Host` for poisoned OG/canonical URLs | web | `SITE_URL` pins `metadataBase`; header fallback is regex-validated | — |
| S3 | Account takeover | — | No accounts yet | Phase 1: Better Auth, Argon2id, email verification, TOTP/passkeys, session rotation |
| T1 | Tampered migration or schema drift | migrate | Migrations are committed SQL; CI fails on drift and applies them twice | Migration review in PR template |
| T2 | Malicious change reaches staging | CI/CD | CI must pass; deploys only from `main` | Branch protection with required checks and reviews |
| T3 | Tampered agent binary | builder | Built from embedded, pinned source with no network (`GOPROXY=off`); spec embedded at build time | Signed binaries and SBOMs (Phase 2) |
| R1 | No record of who did what | all | Structured JSON logs with request IDs, passed web → api | Phase 1: append-only audit log table per org |
| I1 | Neon credentials leak | api, migrate | Only in Coolify env; never logged (migrate logs no URL; api logs driver errors server-side only and returns generic errors) | Separate least-privilege roles for migrate and api |
| I2 | Server secrets exfiltrated by a visitor's spec | builder | Public mode: env lookups return empty; no shell or stdio MCP in previews | Previews in gVisor sandboxes |
| I3 | SSRF to cloud metadata or internal services (`api:8080`, Coolify) | builder | Destination checked after DNS: loopback, private, link-local, CGNAT and multicast refused | Egress proxy with an allowlist |
| I4 | XSS steals data or acts as the user | web | Nonce-based CSP with `strict-dynamic`, no inline scripts; React escaping; `frame-ancestors 'none'`, `object-src 'none'`, `base-uri 'self'` | Port the builder UI so it gets the same CSP (it has its own, older headers) |
| I5 | Visitor's API key leaks | builder | Held in memory per test instance; never written or logged; HTTPS only; `Referrer-Policy` | Phase 1: encrypted vault (envelope encryption) for saved keys |
| I6 | Status page leaks internals | web, api | Shows version, latency and migration count only; `noindex` | Behind auth once there are admins |
| D1 | Build or preview floods exhaust the server | builder | Per-IP buckets (20 builds/h, 30 previews/h, 120 messages/h), global caps, `BUILD_CONCURRENCY=1`, container CPU/memory limits | Cloudflare WAF and rate rules; job queue (River) |
| D2 | Large or slow request bodies | api, web | API caps bodies at 1 MB and sets read/write timeouts | Edge body limits |
| D3 | One service's crash cascades | all | Liveness checks don't depend on the DB; `/status` degrades per component | — |
| E1 | Container escape from a preview | builder | Non-root user, in-process path confinement, resource limits | gVisor (`runsc`) for previews; Phase 4 moves them to their own server |
| E2 | Privilege inside the database | api | Single app role today | Phase 1: Postgres RLS keyed by org, separate owner/migrate roles |

## Security headers (as served)

- **web:** HSTS (2 years, preload), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy` (camera, microphone, geolocation, payment and USB off), `Cross-Origin-Opener-Policy: same-origin`, and a per-request nonce CSP from `src/proxy.ts`.
- **api:** `default-src 'none'; frame-ancestors 'none'` CSP, `nosniff`, `DENY`, `no-referrer`, `Cache-Control: no-store`.
- **builder** (`/build` and its assets): its own headers from public mode.

## Secrets handling

- Secrets live only in Coolify environment variables (encrypted at rest by Coolify). They are never committed; `.env*` files are excluded from Git and from every Docker build context.
- Images contain no secrets. The agent spec and binaries never contain secrets; agents read keys from their own environment at run time.
- Pooled (`DATABASE_URL`) and direct (`DATABASE_URL_UNPOOLED`) Neon strings are separate variables, so the direct one can later be limited to `migrate`.
- Rotation: reset the Neon role password, update both variables in Coolify, redeploy. No code change is needed.
- `npm audit --omit=dev --audit-level=high` runs in CI; Go modules are pinned by `go.sum`.

## Known gaps (accepted for Phase 0)

- No WAF or CDN in front yet: the origin IP is public.
- The legacy builder serves its own HTML with its own, looser headers until the React port.
- No error tracking or tracing yet (structured logs and health checks only). Sentry and OpenTelemetry arrive with Phase 1.
- Previews run in-process in the builder container, not in a sandbox.
