# Deploying OpenHarness (Coolify, single server)

OpenHarness runs as one Docker Compose stack on a single Coolify server (the production plan's single-server phase). Next.js is the front door; the original Go builder keeps serving the agent builder behind it until its React port lands.

```
Internet ─▶ Cloudflare (optional) ─▶ Coolify proxy (Traefik, HTTPS) ─▶ web :3000 (Next.js)
                                                                       ├─ /, /status       Next.js pages (nonce CSP)
                                                                       ├─ server code ───▶ api :8080 (Go) ───▶ Neon Postgres
                                                                       └─ /build and everything else ─▶ builder :7070 (Go)
migrate (one-shot) ─▶ applies ./apps/web/drizzle migrations before api starts
```

| Service | What | Port | Memory limit |
|---|---|---|---|
| `migrate` | Applies database migrations, then exits | none | 256 MB |
| `api` | Go control-plane API (`services/api`); internal only | 8080 | 256 MB |
| `builder` | The original Go builder (`cmd/openharness`): builder UI, previews, binary builds | 7070 | 2 GB |
| `web` | Next.js app (`apps/web`); the only service with a domain | 3000 | 512 MB |

## Server size

- **Today:** 2 vCPU / 4 GB with **4 GB of swap** runs the whole stack for an alpha or early beta. Idle use is about 1.6–2 GB including Coolify; a build overlapping several previews leans on swap.
  ```bash
  sudo fallocate -l 4G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile
  echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
  ```
- **Resize to 4 vCPU / 8 GB** before a public beta, or when swap stays above 1 GB, p95 latency passes 300 ms, or builds queue for more than 30 s. Then raise the builder to `cpus: "3"`, `memory: 4g` and `OPENHARNESS_BUILD_CONCURRENCY: "2"`.
- **CPU limits must never add up past what one service could use alone on the host:** a single limit above the host's CPU count stops Docker from starting that container.
- **Disk:** about 1 GB for the build cache (≈600 MB once all six targets are warm), plus images (~1.5 GB for the builder, which carries the Go toolchain; ~250 MB for web).

## Database (Neon)

1. Create a project at [neon.tech](https://neon.tech) (free tier), in the region closest to your server.
2. From **Connection details**, copy two strings:
   - the **pooled** connection string (host contains `-pooler`) → `DATABASE_URL`
   - the **direct** connection string (pooling off) → `DATABASE_URL_UNPOOLED`
3. Paste them only into Coolify's environment variables (below). They are secrets: never commit them or send them anywhere else.

Migrations live in `apps/web/drizzle` (generated from `apps/web/src/db/schema.ts` with `npm run db:generate`). The `migrate` service applies them on every deploy; if it fails, `api` and `web` do not start and the deploy is marked failed, leaving the previous containers running.

## Coolify setup

1. **DNS:** add an A record for each domain, pointing at the server: `app.staging.openharness.tech` (and the existing `openharness.prakhargurunani.com`).
2. **Resource:** Docker Compose build pack, `docker-compose.yml`, branch `main`. After pulling a new version of the compose file, click **Reload Compose File**.
3. **Domains:** only on the **`web`** service, port **3000**: `https://app.staging.openharness.tech:3000` and `https://openharness.prakhargurunani.com:3000` (the port is the container port; visitors use plain HTTPS). Remove any domain still attached to the old `openharness` service.
4. **Environment variables** (Coolify lists them after the compose file is loaded):

   | Variable | Value | Secret |
   |---|---|---|
   | `DATABASE_URL` | Neon pooled connection string | yes |
   | `DATABASE_URL_UNPOOLED` | Neon direct connection string | yes |
   | `SITE_URL` | `https://app.staging.openharness.tech` | no |
   | `OPENHARNESS_GA_ID` | your GA4 Measurement ID, or empty | no |

   Enable **"Include Source Commit in Build"** so `SOURCE_COMMIT` reaches the status page.
5. **Volume:** `openharness-data` is created from the compose file and mounted at `/data` in `builder` (Go build cache).
6. **Deploy**, then check `https://app.staging.openharness.tech/status`: Web app, Control-plane API and Database should all read **Operational**, with `1 migrations`.

Health checks come from the Dockerfiles: `web` → `/healthz`, `api` → `/healthz` (liveness; `/readyz` also checks the database), `builder` → `/healthz`.

## Running the stack locally

```bash
docker compose -f docker-compose.yml -f docker-compose.local.yml up --build   # http://localhost:3000
```

The local override adds a throwaway Postgres in place of Neon. CI runs exactly this and checks the status page, the builder bridge and the security headers.

Without Docker, run the three services directly:

```bash
go run ./cmd/openharness --addr 127.0.0.1:7070
```

```bash
(cd services/api && PORT=8080 DATABASE_URL=postgres://… go run .)
```

```bash
(cd apps/web && BUILDER_INTERNAL_URL=http://127.0.0.1:7070 API_INTERNAL_URL=http://127.0.0.1:8080 npm run dev)
```

### Builder service settings

The `builder` image already sets everything it needs; `docker-compose.yml` passes these through:

| Variable | Default in image | Meaning |
|---|---|---|
| `OPENHARNESS_PUBLIC` | `1` | Public mode (see below). Set `0` only for a private, trusted deployment. |
| `OPENHARNESS_TRUST_PROXY` | `1` | Read the client IP from `X-Forwarded-For`. Correct behind Coolify's proxy. Set `0` if the container port is exposed directly. |
| `OPENHARNESS_ADDR` | `0.0.0.0:7070` | Listen address (`PORT` also works). |
| `OPENHARNESS_PUBLIC_URL` | unset | Absolute site URL used in link-preview tags (WhatsApp, Slack, X), e.g. `https://harness.example.com`. When unset, it's taken from the proxy's `X-Forwarded-Proto`/`X-Forwarded-Host`. |
| `OPENHARNESS_GA_ID` | unset | Google Analytics 4 Measurement ID (`G-…`). When set, the site loads the GA4 tag and reports step views plus a few product events; when unset, no Google script loads. See [Analytics](#analytics). |
| `OPENHARNESS_BUILD_CONCURRENCY` | `2` (`1` in compose) | Parallel binary builds. Each is CPU-bound and uses a few hundred MB of RAM. |

**Do not put model API keys in Coolify's environment.** Public mode never reads server environment variables for visitors' agents anyway.

## What public mode does

Previews run a stranger's spec on your server, so public mode applies these rules:

| Risk | Mitigation |
|---|---|
| A spec reads server secrets (`apiKeyEnv`, `${VAR}` in tool/MCP headers) and sends them to a URL the visitor chose | Server env lookups always return empty. Visitors paste their own key in the Test step; it is held in memory for that instance only. |
| Running commands on the server | The `shell` tool and stdio MCP servers are removed from previews. The visitor sees a note saying so, and the downloaded binary keeps them. |
| SSRF into Coolify's internal network or cloud metadata (`169.254.169.254`) | Every outbound connection is checked **after DNS resolution**. Loopback, private, link-local, CGNAT and multicast addresses are refused. |
| Writing files anywhere | Workspace, memory, sessions and traces are redirected to a per-preview temp dir, deleted when the preview ends. |
| Abuse and cost | Per-IP token buckets: 20 builds/h, 30 test instances/h, 120 messages/h. At most 2 test instances per visitor and 40 overall. Idle instances close after 30 min. |
| Clickjacking / MIME sniffing | `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` |

**Not covered:**
- Previews still run *in-process*. `read_file`/`list_dir`/`write_file` are confined to the preview's temp directory, but a bug in that path check would expose the container.
- For stronger isolation, run each preview in its own microVM (e.g. Fly Machines or Firecracker) and keep the builder as the router.
- Container-level limits (Coolify resource limits, a non-root user, which the image already uses) are your second line of defense.

## Running elsewhere

Any Docker host that runs Compose works the same way (a plain VPS, Render, Railway): route HTTPS to `web` on port 3000, mount a volume at `/data` for `builder`, and set the variables above. Serverless platforms (Vercel, Cloudflare Workers) don't fit the builder: it needs a Go toolchain at runtime, long-lived previews and multi-second builds.

## Analytics

Google Analytics 4 is opt-in. `OPENHARNESS_GA_ID` is passed to both `web` (landing and status pages) and `builder` (the builder at `/build`):

1. In Google Analytics, go to **Admin → Create → Property**. Then **Data streams → Web**, enter your domain, and copy the **Measurement ID** (`G-…`).
2. In Coolify, add the environment variable `OPENHARNESS_GA_ID=G-…` to the resource and redeploy.
3. Open the site and check **Reports → Realtime**. Ad blockers hide some visitors, which is expected.

What gets reported:

| Event | When | Parameters |
|---|---|---|
| `page_view` | page load, and each builder step (as `/step/<id>`) | page title and location |
| `select_preset` | a preset or "Start from defaults" is chosen | `preset_id` |
| `test_start`, `test_message` | a test instance starts / a test message is sent | `provider`, `strategy` (start only) |
| `build_download`, `build_error` | a build finishes or fails | `target_os`, `target_arch`, `docker`, `size_mb` |
| `import_spec`, `export_spec`, `theme_toggle` | those actions | `theme` |

No spec contents, prompts, chat text, agent names, URLs or API keys are ever sent. Parameters are fixed values and numbers only. GA4 sets first-party cookies (`_ga`), so if you have visitors in regions that require consent (EU/UK, and India under the DPDP Act), add a consent banner or a short privacy notice.

