# HomeserverCentral

A self-hosted homeserver stack built around a **Matrix homeserver (tuwunel)**, with a **Matrix room-membership authentication gateway** protecting routes behind a **Caddy** reverse proxy, a **SvelteKit static homepage**, **Prometheus** monitoring, and a **NATS JetStream** event bus driving **Matrix notifications** and **automated off-box `restic` backups** — all wired into an automated **GitHub Actions CI/CD pipeline** with zero-downtime deploys.

```
                          ┌───────────────────────────────────────────┐
   Browser ──HTTPS──▶     │                Caddy (:443)               │
                          │  matrix.keinstein0.ch  → tuwunel:8008     │
                          │  status.keinstein0.ch  → prometheus:9090  │
                          │  www.keinstein0.ch     → homepage:80      │
                          │        └── forward_auth ──▶               │
                          │        matrix-auth-gateway:5000 /verify   │
                          └───────────────────────────────────────────┘
                                                │ (internal :9100 metrics proxy)
                                                ▼
                          Prometheus ◀── scrapes Caddy, Auth, Tuwunel,
                                         Homepage, NATS, MatrixAdapter, BackupWorker

   NATS 2.14 JetStream (internal bus, cron schedules)
     ├── matrix-adapter  ──▶ Tuwunel CS API (Matrix DMs + !admin backup trigger)
     └── backup-worker   ──▶ Encrypted off-box restic backups + retention prune
```

For full container/network topology diagrams, sequence diagrams, JetStream stream contracts, and the Prometheus scrape matrix, see **[ARCHITECTURE.md](./ARCHITECTURE.md)**.

## Architecture Overview

| Component | What it does | Location | Stack |
|---|---|---|---|
| **Caddy** | Reverse proxy, TLS 1.3 (with post-quantum `X25519MLKEM768`) termination, `forward_auth` Matrix gates, Matrix `.well-known` discovery, deploy webhook proxy, and internal `:9100` read-only metrics proxy. | `Caddy/Caddyfile` | Caddy 2.11 |
| **Matrix Auth Gateway** | Headless auth service. Validates credentials against Tuwunel, issues signed session cookies, exposes `/verify` for Caddy `forward_auth` (checking room membership via an unprivileged bot), and probes Tuwunel health at `/metrics/tuwunel`. | `AuthService/` | Python 3.12 / Flask / Gunicorn |
| **Homepage** (+ exporter) | SvelteKit static frontend served by Nginx (micro-frontend pattern), also hosting shared auth & error pages (`login.html`, `401.html`, `403.html`, `404.html`, `/auth-assets/*`) for all vhosts. Paired with `nginx-prometheus-exporter`. | `Homepage/` | SvelteKit 2 / Vite 5 / Nginx |
| **Prometheus** | Scrapes 8 monitoring jobs through Caddy's internal `:9100` proxy on an isolated `prometheus_metrics` network; UI/API exposed behind the `status-viewers` Matrix gate. | `Prometheus/` | `prom/prometheus:latest` |
| **NATS** (+ exporter) | Strictly internal JetStream message broker (`nats_internal`) providing durable event delivery, retries, and native NATS 2.14 cron scheduling. Paired with `prometheus-nats-exporter`. | `NATS/` | `nats:2.14-alpine` |
| **Matrix Adapter** | Two-way NATS ↔ Matrix bridge: delivers `notify.>` alerts as Matrix DMs/room messages and triggers Tuwunel's online RocksDB backup (`!admin server backup-database`) on `backup.tuwunel.requested`. | `MatrixAdapter/` | Go 1.26 / `nats.go` |
| **Backup Worker** | Registers the daily NATS 2.14 backup schedule, consumes `backup.tuwunel.snapshot_ready`, runs encrypted off-box `restic` backups & retention pruning on `:ro` mounts, and emits `notify.backup` summaries. Manual-only CLI `restore`. | `BackupWorker/` | Go 1.26 / `restic` |
| **tuwunel** | External Matrix homeserver running in its own Compose project and connected to `proxy-net` (`tuwunel:8008`). | external | tuwunel (Rust / RocksDB) |
| **tuwunel-mock** | Dependency-free Python stdlib Matrix homeserver mock used by dev/integration tests (`dev`/`test` compose profiles). | `tests/mock-tuwunel/` | Python (`http.server`) |

### How authentication works

1. A visitor hits a protected route (e.g. `status.keinstein0.ch`).
2. Caddy calls `GET /verify?room=status-viewers` on `matrix-auth-gateway` (`import matrix_gate "status-viewers"` in the Caddyfile).
3. **No session cookie** → `401` → Caddy redirects to `/login.html?redirect=…&room=…`.
   **Not a member of the required room** → `403` → Caddy serves the static `403.html` with a `403` status.
4. `/login.html` (served by the `homepage` container) posts credentials to `POST /login` on the gateway, which validates them against Tuwunel, creates a server-side session, and sets a signed cookie (`matrix_auth_session`).
5. On subsequent requests the gateway checks room membership via the unprivileged bot account (cached for `MEMBERSHIP_CACHE_TTL` seconds) and returns `200` + `X-Auth-User` / `X-Auth-Power-Level` headers to Caddy.

The auth bot only ever sees membership of rooms it has been invited into and joined — no admin tokens, no OIDC.

### How scheduled backups & Matrix alerts work

1. On startup, `backup-worker` registers a recurring NATS 2.14 cron schedule (`schedules.backup.tuwunel`, default `0 3 * * * Europe/Zurich`).
2. When triggered, NATS publishes `backup.tuwunel.requested`; `matrix-adapter` sends the hardcoded `!admin server backup-database` command to Tuwunel's admin room, awaits Tuwunel's `/sync` confirmation, and publishes `backup.tuwunel.snapshot_ready`.
3. `backup-worker` runs `restic backup` + `restic forget --prune` against the off-box repository and publishes the outcome to `notify.backup`.
4. `matrix-adapter` delivers the `notify.backup` summary as a Matrix DM.

## Repository Layout

```
HomeserverCentral/
├── AuthService/             # Matrix Auth Gateway (Flask) + pytest unit tests
├── BackupWorker/            # NATS-scheduled restic backup service (Go) + unit tests
├── Caddy/                   # Caddyfile with matrix_gate forward_auth & :9100 metrics proxy
├── Homepage/                # SvelteKit frontend + Vitest tests + shared auth/error pages
├── MatrixAdapter/           # Two-way NATS <-> Matrix bridge (Go) + unit tests
├── NATS/                    # NATS 2.14 JetStream configuration (nats-server.conf)
├── Prometheus/              # Prometheus scrape configuration (prometheus.yml)
├── tests/
│   ├── integration/         # In-network end-to-end pytest suite (INT-*)
│   └── mock-tuwunel/        # Matrix homeserver mock (dev/test profiles only)
├── docker-compose.yml       # Dev/test stack (local builds, AUTO_HTTPS=off)
├── docker-compose.prod.yml  # Production stack (GHCR images, external proxy-net, internal buses)
├── .env.example             # Environment variable template
├── .env.test                # Deterministic dummy secrets for CI/local test runs
├── scripts/
│   ├── ci.sh                # Local CI runner — mirrors .github/workflows/ci.yml
│   └── deploy.sh            # Idempotent host-side deploy script (webhook target)
├── .github/workflows/
│   ├── ci.yml               # Lint → unit tests → integration tests
│   ├── build.yml            # Build & push 4 images to GHCR (after CI passes on main)
│   └── deploy.yml           # Triggers the homeserver HMAC-signed webhook after build
├── ARCHITECTURE.md          # Full topology diagrams, event flows, security model & metrics
├── TESTING.md               # Testing specification, unit scopes & integration scenario matrix
└── CONTINUOUS_DEPLOYMENT.md # CD architecture, security model & roadmap
```

## Virtual Hosts

| Host | Purpose | Auth |
|---|---|---|
| `matrix.keinstein0.ch` | Matrix client + federation traffic → `tuwunel:8008`; `.well-known/matrix/*` discovery | none (Matrix API) |
| `status.keinstein0.ch` | Prometheus UI/API → `prometheus:9090` | gated: room `status-viewers` |
| `www.keinstein0.ch` | Public homepage → `homepage:80`; `POST /webhook/deploy` (HMAC-signed); `POST /login` / `GET /logout`; `/api/status/*` → `prometheus:9090` | homepage public; `/api/status/*` gated |

## Development Setup

### Prerequisites

- Docker + Docker Compose
- Go 1.26, Python 3.12, Node.js 24 (for running unit tests locally — or use the included Dev Container / `scripts/ci.sh`)

### 1. Environment

Copy `.env.example` to `.env` and fill in the required values:

```bash
cp .env.example .env
```

See [`.env.example`](./.env.example) for the complete annotated list. Key variable groups:

| Group | Variables |
|---|---|
| **Matrix & Auth Gateway** | `HOMESERVER_URL`, `MATRIX_SERVER_NAME`, `BOT_ACCESS_TOKEN`, `GATEWAY_SECRET_KEY`, `COOKIE_DOMAIN`, `SESSION_MAX_AGE`, `MEMBERSHIP_CACHE_TTL` |
| **Matrix Adapter** | `MATRIX_ADAPTER_BOT_TOKEN`, `DEFAULT_NOTIFY_TARGET`, `TUWUNEL_ADMIN_ROOM` |
| **Backup Worker** | `RESTIC_REPOSITORY`, `RESTIC_PASSWORD`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `BACKUP_SCHEDULE`, `BACKUP_TZ`, `BACKUP_KEEP_DAILY`, `TUWUNEL_BACKUP_DIR`, `TUWUNEL_MEDIA_DIR` |
| **Frontend Dev** | `VITE_API_URL` |

### 2. Dev / Test stack (local builds)

```bash
docker compose --profile test --env-file .env.test up -d --build
```

- `matrix-auth-gateway` on `:5000`, `prometheus` on `:9090`, `nats` on `:4222` / `:8222`, `tuwunel-mock` on `:8008`
- `homepage` serves the compiled SvelteKit bundle via Nginx; `matrix-adapter` (`:5002`) and `backup-worker` (`:5003`) run on the internal networks
- Caddy serves plain HTTP on `:80` (`AUTO_HTTPS=off`)

### 3. Production stack (GHCR images)

```bash
docker compose -f docker-compose.prod.yml --env-file .env up -d
```

Pulls pre-built images (`ghcr.io/keinstein0/{homepage,matrix-auth-gateway,matrix-adapter,backup-worker}:latest`) alongside official `caddy:2.11`, `prom/prometheus:latest`, `nats:2.14-alpine`, and Prometheus exporter sidecars. Attaches to the external `proxy-net` shared with Tuwunel, isolates Prometheus and NATS on `internal: true` networks, and enables automatic TLS for `*.keinstein0.ch`.

### 4. Homepage live-reload (optional `dev` profile)

```bash
docker compose --profile dev up homepage-dev
```

Vite dev server on `:5173`, preview on `:4173`, source bind-mounted from `./Homepage`.

## Running Services Locally (without Docker)

```bash
# Auth Service (Flask)
cd AuthService   && pip install -r requirements.txt && python app.py     # :5000

# Matrix Adapter (Go)
cd MatrixAdapter && go run ./cmd/matrixadapter                           # :5002

# Backup Worker (Go)
cd BackupWorker  && go run ./cmd/backupworker                            # :5003

# Homepage (SvelteKit dev server)
cd Homepage      && npm install && npm run dev                           # :5173
```

## Testing

Full details, test-scenario tables, and per-component instructions: see **[TESTING.md](./TESTING.md)**.

### One command for everything

```bash
bash scripts/ci.sh
```

Mirrors `.github/workflows/ci.yml`: **lint → unit tests → integration tests** (spins up the containerized stack with `tuwunel-mock`, runs the pytest suite *inside* the compose network against the production hostnames via Docker DNS aliases, then tears everything down).

### Unit tests per component

```bash
cd MatrixAdapter && go test -v -race ./...                                             # Go unit tests
cd BackupWorker  && go test -v -race ./...                                             # Go unit tests
cd AuthService   && pip install -r requirements-dev.txt && pytest -v tests/            # Flask tests
cd Homepage      && npm run check && npm run build && npm run test                     # SvelteKit + Vitest
```

### Integration tests

```bash
docker compose --profile test --env-file .env.test up -d --build
docker compose --profile test --profile runner --env-file .env.test run --rm test-runner
```

Scenarios are grouped by ID (`INT-CAD-*` Caddy, `INT-AUT-*` auth gateway, `INT-PRM-*` Prometheus, `INT-NAT-*` NATS, `INT-ADP-*` Matrix adapter, `INT-BKP-*` backup worker, `INT-HOM-01` homepage, `INT-CMP-*` compose config) — see `tests/integration/`.

## CI/CD

See **[CONTINUOUS_DEPLOYMENT.md](./CONTINUOUS_DEPLOYMENT.md)** for the full architecture and security model. Heavy work (lint, tests, image builds) runs on GitHub Actions; the homeserver only pulls pre-built images.

```
git push main
  └─▶ CI (ci.yml): lint + unit + integration tests
        └─▶ Build (build.yml): build & push 4 images to GHCR
              └─▶ Deploy (deploy.yml): HMAC-signed webhook POST to
                    https://www.keinstein0.ch/webhook/deploy
                          └─▶ host webhook runner executes scripts/deploy.sh:
                                git pull → docker compose pull → up -d --remove-orphans → caddy reload (0 ms downtime)
```

- **Images published to GHCR:** `homepage`, `matrix-auth-gateway`, `matrix-adapter`, `backup-worker` (tagged `latest` + 12-char commit SHA), with GitHub Actions layer caching.
- **Webhook security:** HMAC-SHA256 signature (`X-Hub-Signature-256`) verified by the host receiver; GitHub OIDC attestation is the planned upgrade.
- **Deploy script** (`scripts/deploy.sh`): idempotent, `flock`-guarded, recreates only changed containers, and hot-reloads Caddy with zero downtime.

## Documentation

| Document | Contents |
|---|---|
| [`ARCHITECTURE.md`](./ARCHITECTURE.md) | Full container/network topology graphs, event flows, security model, and per-service endpoint/NATS/metrics reference |
| [`TESTING.md`](./TESTING.md) | Testing strategy, unit-test scopes, and the full integration-scenario table |
| [`CONTINUOUS_DEPLOYMENT.md`](./CONTINUOUS_DEPLOYMENT.md) | CD architecture (micro-frontend hybrid), webhook security model, roadmap |
| [`AuthService/whatisthis.md`](./AuthService/whatisthis.md) | Auth Gateway deep-dive: routes, flow, metrics probe, key design decisions |
| [`tests/mock-tuwunel/README.md`](./tests/mock-tuwunel/README.md) | Mock homeserver endpoints, test fixtures, admin controls, and enabled scenarios |
| [`LB/`](./LB/) | Module project documentation (`M234`, `M321`) and assets (German) |

## Roadmap

Completed:
- ✅ Matrix Auth Gateway with room-membership `forward_auth` and Tuwunel `/metrics/tuwunel` probe
- ✅ Prometheus monitoring stack with isolated `prometheus_metrics` network and Caddy `:9100` metrics proxy
- ✅ NATS 2.14 JetStream internal event bus + `MatrixAdapter` + `BackupWorker` (automated off-box `restic` backups & Matrix alerts)
- ✅ SvelteKit homepage serving shared auth/error pages (micro-frontend) + Nginx metrics exporter
- ✅ Full CI pipeline (lint → unit → integration) locally (`scripts/ci.sh`) and on GitHub Actions
- ✅ Automated GHCR image publishing pipeline + production Compose definition
- ✅ HMAC-signed deploy webhook workflow (`deploy.yml`), Caddy route, and idempotent `scripts/deploy.sh`

Remaining (see `CONTINUOUS_DEPLOYMENT.md` §5 for details):
- [ ] GitHub OIDC attestation as an upgrade from HMAC signatures
- [ ] Caddy-side GitHub runner IP range filtering & rate-limiting for the webhook route
- [ ] End-to-end verification of automated deploy on `main` with zero Matrix disruption
