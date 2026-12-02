# openharness-web

The Next.js front door for OpenHarness. It serves the landing and status pages, and passes `/build` and every path it doesn't handle to the original Go builder (`cmd/openharness`) until the builder's React port lands.

| Path | What |
|---|---|
| `src/proxy.ts` | Per-request CSP nonce and request ID |
| `next.config.ts` | Security headers and the rewrites to the builder |
| `src/env.ts` | Server-only environment, validated with zod |
| `src/lib/api.ts` | Server-only client for the Go API (`services/api`) |
| `src/db/schema.ts` | Drizzle schema; migrations live in `drizzle/` |
| `scripts/migrate.mjs` | Applies migrations (the `migrate` service in Compose) |

## Develop

Node 22+. Run the builder and the API first (see [docs/DEPLOY.md](../../docs/DEPLOY.md#running-the-stack-locally)), then:

```bash
npm ci
```

```bash
BUILDER_INTERNAL_URL=http://127.0.0.1:7070 API_INTERNAL_URL=http://127.0.0.1:8080 npm run dev
```

`BUILDER_INTERNAL_URL` is read at build time (rewrites are compiled in); it defaults to `http://builder:7070`, the Compose service.

## Database

Change `src/db/schema.ts`, then:

```bash
npm run db:generate
```

Commit the generated SQL in `drizzle/`. CI fails if the schema and migrations drift. Migrations run with `DATABASE_URL_UNPOOLED` (Neon's direct connection), falling back to `DATABASE_URL`.

## Checks

```bash
npm run lint && npm run typecheck && npm run build
```
