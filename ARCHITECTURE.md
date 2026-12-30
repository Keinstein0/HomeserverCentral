# HomeserverCentral Architecture

This document describes the complete runtime architecture of **HomeserverCentral**: how every container communicates, how Docker networks enforce containment, what HTTP endpoints and NATS JetStream subjects each service exposes, and how monitoring and off-box backups work end-to-end.

---

## 1. Container & Network Topology

In production ([`docker-compose.prod.yml`](./docker-compose.prod.yml)), **only Caddy** publishes ports to the host (`:80`, `:443/tcp`, `:443/udp`). All internal microservices, databases, Prometheus, and NATS are unreachable from outside the host and segmented across four bridge networks.

```mermaid
flowchart LR
    Internet["Internet / Clients (Browser, Matrix, GitHub)"]
    RemoteS3["Off-Box Restic Storage (R2 / B2 / SFTP)"]
    HostWebhook["Host Webhook Receiver (host.docker.internal:9000)"]

    subgraph proxy_net["proxy-net (external bridge)"]
        Tuwunel["tuwunel :8008 (Matrix Homeserver)"]
    end

    subgraph homeserver_internal["homeserver_internal (bridge)"]
        Caddy["caddy (:80/:443 public, :9100 internal metrics)"]
        Homepage["homepage nginx (:80 static, :8080 stub_status)"]
        HomepageExp["homepage-exporter :9113 (/metrics)"]
        AuthGW["matrix-auth-gateway :5000 (Flask)"]
        BackupWorker["backup-worker :5003 (Go + restic)"]
        IcsProxy["ics-proxy :8080 (Go scratch)"]
        NatsExp["nats-exporter :7777 (/metrics)"]
    end

    subgraph prometheus_metrics["prometheus_metrics (internal: true)"]
        Prometheus["prometheus :9090 (TSDB + UI)"]
    end

    subgraph nats_internal["nats_internal (internal: true)"]
        NATS["nats 2.14 JetStream (:4222 client, :8222 monitor)"]
        MatrixAdapter["matrix-adapter :5002 (Go)"]
    end

    Internet -->|"HTTPS/HTTP3 :443 (TLS 1.3 + X25519MLKEM768)"| Caddy
    Caddy -->|"matrix.keinstein0.ch"| Tuwunel
    Caddy -->|"www.keinstein0.ch, /login.html, /auth-assets/*"| Homepage
    Caddy -->|"forward_auth /verify, /login, /logout"| AuthGW
    Caddy -->|"status.keinstein0.ch, /api/status/* (gated)"| Prometheus
    Caddy -->|"calendar.keinstein0.ch (Basic Auth)"| IcsProxy
    Caddy -->|"POST /webhook/deploy"| HostWebhook

    AuthGW -->|"Matrix login, room checks, /versions probe"| Tuwunel
    HomepageExp -->|"GET :8080/stub_status"| Homepage
    NatsExp -->|"GET :8222/varz, /jsz, /connz"| NATS

    Prometheus -->|"GET :9100/metrics/*"| Caddy
    Caddy -.->|"/metrics/auth, /metrics/tuwunel"| AuthGW
    Caddy -.->|"/metrics/homepage"| HomepageExp
    Caddy -.->|"/metrics/backup"| BackupWorker
    Caddy -.->|"/metrics/matrix-adapter"| MatrixAdapter
    Caddy -.->|"/metrics/nats"| NatsExp
    Caddy -.->|"/metrics/ics-proxy"| IcsProxy

    BackupWorker <-->|"JetStream :4222 (schedules, backup.>, notify.>)"| NATS
    MatrixAdapter <-->|"JetStream :4222 (notify.>, backup.>)"| NATS
    MatrixAdapter -->|"Matrix CS API :8008 (DMs, admin room, /sync)"| Tuwunel
    BackupWorker -->|"Encrypted snapshots (outbound HTTPS/SFTP)"| RemoteS3
```

> **Note on multi-homed containers:** `caddy` bridges `proxy-net`, `homeserver_internal`, and `prometheus_metrics`; `matrix-auth-gateway` and `matrix-adapter` bridge their respective internal networks to `proxy-net` to reach `tuwunel:8008`; `backup-worker` and `nats-exporter` bridge `nats_internal` and `homeserver_internal` (giving `backup-worker` outbound egress for remote restic uploads and letting Caddy `:9100` scrape both).

---

## 2. Key End-to-End Flows

### 2.1 Forward-Auth Gate (`matrix_gate`)

```mermaid
sequenceDiagram
    actor User
    participant Caddy
    participant AuthGW as matrix-auth-gateway
    participant Tuwunel as tuwunel
    participant Homepage as homepage (nginx)
    participant Prom as prometheus

    User->>Caddy: GET https://status.keinstein0.ch/
    Caddy->>AuthGW: GET /verify?room=status-viewers (Cookie)
    alt No / invalid session
        AuthGW-->>Caddy: 401 Unauthorized
        Caddy-->>User: 302 -> /login.html?redirect=/&room=status-viewers
        User->>Caddy: GET /login.html & /auth-assets/*
        Caddy->>Homepage: Proxy static login page
        User->>Caddy: POST /login (username, password)
        Caddy->>AuthGW: POST /login
        AuthGW->>Tuwunel: POST /_matrix/client/v3/login
        Tuwunel-->>AuthGW: 200 OK (canonical user_id)
        AuthGW-->>User: 302 -> / (Set-Cookie: matrix_auth_session, .keinstein0.ch)
    else Valid session, not in room
        AuthGW->>Tuwunel: GET /joined_members (as unprivileged bot, cached 60s)
        AuthGW-->>Caddy: 403 Forbidden
        Caddy->>Homepage: Rewrite /403.html (preserves 403 status)
        Caddy-->>User: 403 Access Denied
    else Valid session & room member
        AuthGW-->>Caddy: 200 OK (X-Auth-User, X-Auth-Power-Level)
        Caddy->>Prom: Proxy request to prometheus:9090
        Prom-->>User: 200 OK
    end
```

### 2.2 Nightly Off-Box Backup Choreography (NATS 2.14 + Matrix + Restic)

```mermaid
sequenceDiagram
    participant NATS as NATS 2.14 (JetStream)
    participant Adapter as matrix-adapter
    participant Tuwunel as tuwunel
    participant Worker as backup-worker (restic)
    participant Remote as Off-Box Repo (R2 / B2 / SFTP)

    Note over Worker,NATS: On startup, backup-worker registers schedules.backup.tuwunel (0 3 * * * Europe/Zurich)
    NATS->>Adapter: Fires backup.tuwunel.requested
    Adapter->>Tuwunel: GET /_matrix/client/v3/sync?timeout=0 (capture next_batch)
    Adapter->>Tuwunel: PUT /send/m.room.message ("!admin server backup-database")
    Adapter->>Tuwunel: Long-poll /_matrix/client/v3/sync?since=...
    Tuwunel-->>Adapter: Reply: "Database backup created successfully"
    Adapter->>NATS: Publish backup.tuwunel.snapshot_ready
    NATS->>Worker: Deliver backup.tuwunel.snapshot_ready
    Worker->>Remote: restic backup (:ro db backup + media) & forget --keep-daily 7 --prune
    Remote-->>Worker: Snapshot saved & pruned
    Worker->>NATS: Publish notify.backup ("Tuwunel backup succeeded in X.Xs")
    NATS->>Adapter: Deliver notify.backup
    Adapter->>Tuwunel: Send Matrix DM to DEFAULT_NOTIFY_TARGET
```

*(If any step fails, `matrix-adapter` or `backup-worker` publishes a failure message to `notify.backup`, and JetStream retries delivery according to consumer backoff.)*

---

## 3. Network Isolation & Security Model

| Network | Driver / Flags | Attached Containers (Prod) | Purpose & Containment Rule |
|---|---|---|---|
| `proxy-net` | external bridge | `caddy`, `tuwunel`, `matrix-auth-gateway`, `matrix-adapter` | Shared bridge with the external `tuwunel` compose project. Neither `prometheus` nor `nats` attaches here. |
| `homeserver_internal` | bridge | `caddy`, `homepage`, `homepage-exporter`, `matrix-auth-gateway`, `backup-worker`, `ics-proxy`, `nats-exporter` | App-tier internal network. Provides outbound egress for `backup-worker` uploads and `ics-proxy` feed fetches, and lets Caddy `:9100` scrape metrics. |
| `prometheus_metrics` | bridge, **`internal: true`** | `caddy`, `prometheus` | Strict containment: **only Caddy** can reach `prometheus:9090`. No app container can query Prometheus, and Prometheus has no outbound internet egress. |
| `nats_internal` | bridge, **`internal: true`** | `nats`, `nats-exporter`, `matrix-adapter`, `backup-worker` | Strict message-bus containment: `caddy`, `homepage`, `tuwunel`, and `prometheus` cannot connect to NATS, and NATS has no internet egress. |

### Additional Security Controls
* **Post-Quantum TLS 1.3:** Caddy 2.11 (Go 1.24+) negotiates hybrid post-quantum key exchange (`X25519MLKEM768`) by default on `:443`, with HSTS (`preload`) and stripped `Server` headers.
* **Admin API Lockdown:** Caddy does **not** expose `admin :2019` on any container network (metrics are served via the read-only `:9100` listener instead).
* **Read-Only Backup Mounts & Manual-Only Restore:** `backup-worker` mounts Tuwunel's backup and media directories `:ro` and exposes **no** HTTP or NATS restore endpoint. Restoring requires an explicit operator CLI invocation (`docker compose -f docker-compose.prod.yml run --rm -v <dir>:/restore:rw backup-worker restore --snapshot latest --target /restore`).
* **Hardcoded Admin Command Allowlist:** `matrix-adapter` never forwards arbitrary NATS text to Tuwunel's admin room; `backup.tuwunel.requested` only ever sends the literal string `!admin server backup-database`.
* **Bot Privilege Separation:** `matrix-auth-gateway` uses an unprivileged bot (`BOT_ACCESS_TOKEN`) invited only to gated rooms; `matrix-adapter` uses a separate bot (`MATRIX_ADAPTER_BOT_TOKEN`).

---

## 4. Component Reference

### 4.1 Caddy (`caddy`)
* **Image / Config:** `caddy:2.11`, [`Caddy/Caddyfile`](./Caddy/Caddyfile)
* **Networks:** `proxy-net`, `homeserver_internal`, `prometheus_metrics`
* **Ports:** `80:80`, `443:443`, `443:443/udp` (public); `:9100` (internal-only metrics proxy, never published)
* **Responsibilities:** TLS termination (auto-HTTPS + `X25519MLKEM768`), virtual-host routing, `matrix_gate` forward-auth enforcement, Matrix `.well-known` discovery, static error page rewriting (`401`/`403`/`404`), deploy webhook forwarding, and centralized internal metrics proxying.

| Listener / Host | Route | Auth | Target / Behavior |
|---|---|---|---|
| `matrix.keinstein0.ch` | `/.well-known/matrix/client` | Public | Static JSON client discovery (`base_url`) |
| `matrix.keinstein0.ch` | `/.well-known/matrix/server` | Public | Static JSON S2S delegation (`matrix.keinstein0.ch:443`) |
| `matrix.keinstein0.ch` | `/*` | Matrix API | Reverse proxy → `tuwunel:8008` |
| `status.keinstein0.ch` | `/login`, `/logout`, `/login.html`, `/auth-assets/*` | Public | Auth routes (`matrix-auth-gateway:5000` / `homepage:80`) |
| `status.keinstein0.ch` | `/*` | `matrix_gate "status-viewers"` | Reverse proxy → `prometheus:9090` |
| `calendar.keinstein0.ch` | `/trello.ics`, `/schulnetz-lessons.ics`, `/schulnetz-events.ics` | HTTP Basic Auth (`bcrypt`) | Reverse proxy → `ics-proxy:8080` (all other paths return `404`) |
| `www.keinstein0.ch` | `POST /webhook/deploy*` | HMAC-SHA256 (host) | Rewrites to `/hooks/deploy-homeserver` → `host.docker.internal:9000` |
| `www.keinstein0.ch` | `/login`, `/logout`, `/login.html`, `/auth-assets/*` | Public | Auth routes (`matrix-auth-gateway:5000` / `homepage:80`) |
| `www.keinstein0.ch` | `/api/status/*` | `matrix_gate "status-viewers"` | Strips `/api/status` → `prometheus:9090` |
| `www.keinstein0.ch` | `/*` | Public | Reverse proxy → `homepage:80` |
| `http://:9100` *(internal)* | `/metrics/caddy` | Internal | Caddy's own Prometheus metrics handler |
| `http://:9100` *(internal)* | `/metrics/auth` | Internal | Rewrites to `/metrics` → `matrix-auth-gateway:5000` |
| `http://:9100` *(internal)* | `/metrics/tuwunel` | Internal | Proxies `/metrics/tuwunel` → `matrix-auth-gateway:5000` |
| `http://:9100` *(internal)* | `/metrics/homepage` | Internal | Rewrites to `/metrics` → `homepage-exporter:9113` |
| `http://:9100` *(internal)* | `/metrics/backup` | Internal | Rewrites to `/metrics` → `backup-worker:5003` |
| `http://:9100` *(internal)* | `/metrics/matrix-adapter` | Internal | Rewrites to `/metrics` → `matrix-adapter:5002` |
| `http://:9100` *(internal)* | `/metrics/nats` | Internal | Rewrites to `/metrics` → `nats-exporter:7777` |
| `http://:9100` *(internal)* | `/metrics/ics-proxy` | Internal | Rewrites to `/metrics` → `ics-proxy:8080` |

---

### 4.2 Matrix Auth Gateway (`matrix-auth-gateway`)
* **Image / Stack:** `ghcr.io/keinstein0/matrix-auth-gateway:latest` — Python 3.12, Flask, Gunicorn, `itsdangerous`, `prometheus-flask-exporter` ([`AuthService/`](./AuthService/))
* **Networks:** `homeserver_internal`, `proxy-net`
* **Ports:** `:5000` (internal only in prod; `5000:5000` in dev)
* **Responsibilities:** Headless Matrix login, HMAC-signed `HttpOnly; Secure; SameSite=Lax` session cookies (scoped to `.keinstein0.ch`), cached Matrix room-membership verification for Caddy `forward_auth`, and active Tuwunel health probing (since Tuwunel lacks native `/metrics`).

| Endpoint | Method | Purpose |
|---|---|---|
| `/login` | `POST` | Authenticates against `tuwunel:8008/_matrix/client/v3/login`, creates server-side session, sets signed `matrix_auth_session` cookie, redirects back to target |
| `/logout` | `GET` | Deletes server-side session, expires cookie, redirects to `/login.html` |
| `/verify?room=<room>` | `GET` | Called by Caddy `forward_auth`; returns `200` (+ `X-Auth-User`, `X-Auth-Power-Level`), `401` (no/expired session), or `403` (not in room) |
| `/healthz` | `GET` | Container healthcheck (`200 ok`) |
| `/metrics` | `GET` | Prometheus Flask request/latency metrics |
| `/metrics/tuwunel` | `GET` | Probes `GET {HOMESERVER_URL}/_matrix/client/versions` and returns `tuwunel_up` (`1`/`0`) + `tuwunel_probe_duration_seconds` |

* **Key Env Vars:** `HOMESERVER_URL`, `BOT_ACCESS_TOKEN`, `GATEWAY_SECRET_KEY`, `MATRIX_SERVER_NAME`, `SESSION_MAX_AGE`, `MEMBERSHIP_CACHE_TTL`, `COOKIE_DOMAIN`.

---

### 4.3 Homepage (`homepage`) & Exporter (`homepage-exporter`)
* **Images / Stack:**
  * `ghcr.io/keinstein0/homepage:latest` — SvelteKit 2 static bundle (`@sveltejs/adapter-static`) served by `nginx:1.30.7-alpine` ([`Homepage/`](./Homepage/))
  * `nginx/nginx-prometheus-exporter:latest` (sidecar)
* **Networks:** `homeserver_internal`
* **Ports:** `homepage` listens on `:80` (site) and `:8080` (`stub_status`, internal); `homepage-exporter` listens on `:9113` (`/metrics`).
* **Responsibilities:** Serves the compiled SvelteKit homepage and acts as the single static micro-frontend serving shared auth/error pages (`/login.html`, `/401.html`, `/403.html`, `/404.html`) and `/auth-assets/*` (`style.css`, `loginForm.js`) for all virtual hosts (namespaced under `/auth-assets/*` so they never collide with backend apps like Prometheus's `/assets/*`).

| Service / Port | Endpoint | Purpose |
|---|---|---|
| `homepage:80` | `/`, `/_app/immutable/*` | Prerendered SvelteKit site & immutable hashed assets |
| `homepage:80` | `/login.html`, `/401.html`, `/403.html`, `/404.html` | Shared auth & status-preserving error pages (`Cache-Control: no-store`) |
| `homepage:80` | `/auth-assets/*` | Shared CSS/JS for login & error pages |
| `homepage:8080` | `/stub_status` | Nginx internal metrics scraped by `homepage-exporter` |
| `homepage-exporter:9113` | `/metrics` | Prometheus metrics (`nginx_connections_*`, `nginx_http_requests_total`) |

---

### 4.4 Prometheus (`prometheus`)
* **Image / Config:** `prom/prometheus:latest`, [`Prometheus/prometheus.yml`](./Prometheus/prometheus.yml)
* **Networks:** `prometheus_metrics` (`internal: true` in prod)
* **Ports:** `:9090` (internal only in prod; `9090:9090` in dev)
* **Volumes:** `prometheus_data:/prometheus` (TSDB persistence)
* **Responsibilities:** Scrapes all 8 monitoring jobs every 60s (all remote targets routed through Caddy `:9100`), stores time-series data, and serves the web UI/HTTP query API behind Caddy's `status-viewers` Matrix gate.

| Endpoint | Purpose |
|---|---|
| `/-/healthy`, `/-/ready` | Container healthcheck & readiness |
| `/api/v1/query`, `/api/v1/query_range` | PromQL instant and range query APIs |
| `/api/v1/targets` | Active scrape target status |
| `/` *(via `status.keinstein0.ch`)* | Web UI (gated behind `status-viewers` room) |

---

### 4.5 NATS (`nats`) & Exporter (`nats-exporter`)
* **Images / Config:**
  * `nats:2.14-alpine`, [`NATS/nats-server.conf`](./NATS/nats-server.conf)
  * `natsio/prometheus-nats-exporter:latest` (sidecar)
* **Networks:** `nats` on `nats_internal` (`internal: true` in prod); `nats-exporter` on `nats_internal` + `homeserver_internal`.
* **Ports:** `nats` `:4222` (client TCP), `:8222` (HTTP JSON monitoring — internal only in prod; published in dev); `nats-exporter` `:7777` (`/metrics`).
* **Volumes:** `nats_data:/data` (JetStream persisted at `/data/jetstream`, capped at `128M` RAM / `1G` disk).
* **Responsibilities:** Event bus, durable JetStream delivery/retry queues, and **native server-side cron scheduling** (`allow_msg_schedules: true` in NATS 2.14).

| Service / Port | Endpoint | Purpose |
|---|---|---|
| `nats:4222` | NATS TCP protocol | Client pub/sub + JetStream API |
| `nats:8222` | `/healthz`, `/varz`, `/connz`, `/subsz`, `/jsz` | JSON server & JetStream monitoring endpoints |
| `nats-exporter:7777` | `/metrics` | Prometheus exporter (`-varz -connz -subz -jsz=all`) |

---

### 4.6 Matrix Adapter (`matrix-adapter`)
* **Image / Stack:** `ghcr.io/keinstein0/matrix-adapter:latest` — Go 1.26, `nats.go`, stdlib Matrix Client-Server v3 HTTP client ([`MatrixAdapter/`](./MatrixAdapter/))
* **Networks:** `nats_internal`, `proxy-net` (prod) / `homeserver_internal` (dev/test)
* **Ports:** `:5002` (internal only)
* **Responsibilities:** Two-way bridge between NATS JetStream and Tuwunel:
  1. Consumes `notify` / `notify.>` and delivers Matrix messages to rooms (`!id`/`#alias`) or users (reusing/creating persistent DM rooms tracked in `m.direct` account data).
  2. Consumes `backup.tuwunel.requested`, sends the hardcoded `!admin server backup-database` command to `TUWUNEL_ADMIN_ROOM`, long-polls `/_matrix/client/v3/sync` for Tuwunel's reply, and emits `backup.tuwunel.snapshot_ready` (or a failure alert on `notify.backup`).

| Interface | Endpoint / Subject | Purpose |
|---|---|---|
| HTTP `:5002` | `GET /healthz` | `200 ok` when NATS is connected, `503` when disconnected |
| HTTP `:5002` | `GET /metrics` | Exports `matrix_adapter_nats_connected`, `matrix_adapter_notify_messages_total`, `matrix_adapter_backup_triggers_total`, `matrix_adapter_backup_last_duration_seconds` |
| NATS (Sub) | `notify`, `notify.>` | Consumes JSON `{"target":"...","message":"..."}` or plain text and sends Matrix message |
| NATS (Sub) | `backup.tuwunel.requested` | Triggers Tuwunel online RocksDB backup in `TUWUNEL_ADMIN_ROOM` |
| NATS (Pub) | `backup.tuwunel.snapshot_ready` | Emitted once Tuwunel confirms snapshot creation |
| NATS (Pub) | `notify.backup` | Emitted if the Tuwunel admin command fails or times out |

* **Key Env Vars:** `PORT`, `NATS_URL`, `HOMESERVER_URL`, `MATRIX_SERVER_NAME`, `MATRIX_ADAPTER_BOT_TOKEN`, `DEFAULT_NOTIFY_TARGET`, `TUWUNEL_ADMIN_ROOM`.

---

### 4.7 Backup Worker (`backup-worker`)
* **Image / Stack:** `ghcr.io/keinstein0/backup-worker:latest` — Go 1.26, `nats.go`, `restic` on `alpine:3` ([`BackupWorker/`](./BackupWorker/))
* **Networks:** `nats_internal`, `homeserver_internal`
* **Ports:** `:5003` (internal only)
* **Volumes:** `${TUWUNEL_BACKUP_DIR}:/backup-sources/tuwunel-db:ro`, `${TUWUNEL_MEDIA_DIR}:/backup-sources/tuwunel-media:ro` (prod); local `backup_test_repo:/restic-repo` volume in dev/test.
* **Responsibilities:**
  1. On startup, idempotently registers the NATS 2.14 recurring cron schedule (`schedules.backup.tuwunel` → `backup.tuwunel.requested`).
  2. Sleeps idle (~0% CPU) until `backup.tuwunel.snapshot_ready` arrives.
  3. Runs `restic cat config` (auto-running `restic init` if uninitialized) → `restic backup --tag tuwunel <sources>` → `restic forget --tag tuwunel --keep-daily N --prune`.
  4. Updates Prometheus metrics and publishes a success/failure summary to `notify.backup`.
  5. Provides a manual-only `restore` CLI subcommand (never exposed on HTTP or NATS).

| Interface | Endpoint / Subject / CLI | Purpose |
|---|---|---|
| HTTP `:5003` | `GET /healthz` | `200 ok` when NATS is connected, `503` when disconnected |
| HTTP `:5003` | `GET /metrics` | Exports `backup_runs_total`, `backup_last_status`, `backup_last_success_timestamp_seconds`, `backup_last_duration_seconds` |
| NATS (Pub on boot) | `schedules.backup.tuwunel` | Registers recurring NATS 2.14 schedule targeting `backup.tuwunel.requested` |
| NATS (Sub) | `backup.tuwunel.snapshot_ready` | Runs encrypted off-box restic backup + retention prune |
| NATS (Pub) | `notify.backup` | Sends completion/failure summary for Matrix delivery |
| CLI *(manual only)* | `backupworker restore --snapshot <id> --target <dir>` | Restores a snapshot to a mounted `:rw` directory |

* **Key Env Vars:** `PORT`, `NATS_URL`, `RESTIC_REPOSITORY`, `RESTIC_PASSWORD`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `BACKUP_SCHEDULE`, `BACKUP_TZ`, `BACKUP_KEEP_DAILY`, `BACKUP_SOURCE_PATHS`, `TUWUNEL_BACKUP_DIR`, `TUWUNEL_MEDIA_DIR`.

---

### 4.8 ICS Proxy (`ics-proxy`)
* **Image / Stack:** `ghcr.io/keinstein0/ics-proxy:latest` — Go 1.27 static binary (`CGO_ENABLED=0`), `golang-ical`, `prometheus/client_golang`, `FROM scratch` ([`IcsProxy/`](./IcsProxy/), [`IcsProxy/SPEC.md`](./IcsProxy/SPEC.md))
* **Networks:** `homeserver_internal`
* **Ports:** `:8080` (internal only; `.ics` routes exposed publicly via Caddy `calendar.keinstein0.ch` with HTTP Basic Auth)
* **Responsibilities:** Fetches upstream Trello and Schulnetz `.ics` feeds with a thread-safe in-memory TTL cache (concurrent request coalescing + stale-on-error fallback), strips upstream secret `URL:` headers and Trello `DURATION:` fields, converts Trello cards to all-day `VALUE=DATE` events in `TZ`, and splits Schulnetz into today's regular lessons vs. full-timeline exams/events/vacations.

| Interface | Endpoint | Purpose |
|---|---|---|
| HTTP `:8080` | `GET /trello.ics` | All Trello cards converted to single-day all-day events in `TZ` (`X-WR-CALNAME: Trello`) |
| HTTP `:8080` | `GET /schulnetz-lessons.ics` | Regular Schulnetz timetable lessons occurring today in `TZ` (`X-WR-CALNAME: Schulnetz (Today)`) |
| HTTP `:8080` | `GET /schulnetz-events.ics` | All Schulnetz exams (`P_*`), events (`T_*`), and vacations (`T_frn_*`) (`X-WR-CALNAME: Schulnetz (Events)`) |
| HTTP `:8080` *(internal)* | `GET /health`, `GET /healthz` | Container healthcheck (`200 ok`, probed by `/icsproxy -healthcheck`) |
| HTTP `:8080` *(internal)* | `GET /metrics` | Exports `ics_proxy_*` HTTP/cache/upstream/event metrics + standard Go/process collectors |

* **Key Env Vars:** `TRELLO_ICS_URL`, `SCHULNETZ_ICS_URL`, `TZ`, `PORT`, `CACHE_TTL` (plus Caddy's `CALENDAR_SITE`, `CALENDAR_BASIC_AUTH_USER`, `CALENDAR_BASIC_AUTH_HASH`).

---

### 4.9 External & Test-Only Components
* **`tuwunel` (external prod service):** Rust Matrix homeserver (RocksDB backend) running in its own Compose project and attached to `proxy-net` as `tuwunel:8008`.
* **`tuwunel-mock` (`dev`/`test` profiles, [`tests/mock-tuwunel/`](./tests/mock-tuwunel/)):** Lightweight Python stdlib Matrix homeserver mock implementing login, room alias/member/power-level lookups, `/_matrix/client/versions`, `/account/whoami`, `m.direct`, `/createRoom`, `/send/m.room.message`, `/sync` (with simulated admin-room backup replies), and `/__admin/*` test controls.
* **`test-runner` (`runner` profile, [`tests/integration/`](./tests/integration/)):** In-network pytest container attached to `homeserver_internal`, `prometheus_metrics`, and `nats_internal` that exercises all integration scenarios (`INT-*`) against the live container stack. See [`TESTING.md`](./TESTING.md).

---

## 5. NATS JetStream Streams & Contracts

| Stream | Subjects | Config | Durable Consumers |
|---|---|---|---|
| `NOTIFICATIONS` | `notify`, `notify.>` | FileStorage, `MaxAge: 7d` | `matrix-adapter-notify` (`>`, `AckExplicit`, `MaxDeliver: 10`, backoff `5s/15s/60s`) |
| `BACKUPS` | `backup.>`, `schedules.backup.>` | FileStorage, `MaxMsgsPerSubject: 50` *(no `MaxAge` so schedules never expire)*, **`AllowMsgSchedules: true`**, `AllowRollup: true` | `matrix-adapter-backup-tuwunel` (`backup.tuwunel.requested`, `AckWait: 5m`, `MaxDeliver: 3`)<br/>`backup-worker-tuwunel` (`backup.tuwunel.snapshot_ready`, `AckWait: 10m`, `MaxDeliver: 3`) |

### Message Payload Contracts
* **`notify` / `notify.>`:** `{"target": "vincent", "message": "Text here"}` (`target` optional when `DEFAULT_NOTIFY_TARGET` is set; plain-text payloads also accepted).
* **`backup.tuwunel.requested`:** `{}` (emitted by NATS 2.14 scheduler from `schedules.backup.tuwunel`).
* **`backup.tuwunel.snapshot_ready`:** `{"service": "tuwunel", "completed_at": "2026-12-13T03:00:02Z", "reply": "Database backup created successfully"}`.

---

## 6. Prometheus Scrape Matrix

All 9 jobs defined in [`Prometheus/prometheus.yml`](./Prometheus/prometheus.yml) (60s scrape interval):

| Job | Scrape Target & Path | Upstream Service | Notable Metrics |
|---|---|---|---|
| `prometheus` | `localhost:9090/metrics` | Prometheus itself | `up`, `prometheus_tsdb_*` |
| `caddy` | `caddy:9100/metrics/caddy` | Caddy built-in `metrics` | `caddy_http_requests_total`, `caddy_reverse_proxy_upstreams_healthy` |
| `matrix-auth-gateway` | `caddy:9100/metrics/auth` | `matrix-auth-gateway:5000/metrics` | `flask_http_request_total`, `flask_http_request_duration_seconds` |
| `tuwunel` | `caddy:9100/metrics/tuwunel` | `matrix-auth-gateway:5000/metrics/tuwunel` | `tuwunel_up`, `tuwunel_probe_duration_seconds` |
| `homepage` | `caddy:9100/metrics/homepage` | `homepage-exporter:9113/metrics` | `nginx_connections_active`, `nginx_http_requests_total` |
| `backup-worker` | `caddy:9100/metrics/backup` | `backup-worker:5003/metrics` | `backup_runs_total`, `backup_last_status`, `backup_last_success_timestamp_seconds`, `backup_last_duration_seconds` |
| `matrix-adapter` | `caddy:9100/metrics/matrix-adapter` | `matrix-adapter:5002/metrics` | `matrix_adapter_nats_connected`, `matrix_adapter_notify_messages_total`, `matrix_adapter_backup_triggers_total` |
| `nats` | `caddy:9100/metrics/nats` | `nats-exporter:7777/metrics` | `gnatsd_varz_*`, `jetstream_stream_*`, `jetstream_consumer_*` |
| `ics-proxy` | `caddy:9100/metrics/ics-proxy` | `ics-proxy:8080/metrics` | `ics_proxy_http_requests_total`, `ics_proxy_cache_lookups_total`, `ics_proxy_upstream_fetches_total`, `ics_proxy_events_served`, `go_*`, `process_*` |
