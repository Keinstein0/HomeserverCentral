# Testing Specification & QA Strategy

This document outlines the testing strategy for HomeserverCentral, detailing the pre-testing project adjustments, unit testing instructions per component, and integration test scenarios across the full container stack.

---

## 1. Pre-Testing Preparations & Project Adjustments

Before running automated unit and integration test suites, the following configuration and environment setup is in place.

### 1.1 Caddyfile Configuration
1. **Protect Prometheus via Forward Auth**:
   Wrap `status.keinstein0.ch` and `/api/status/*` with `import matrix_gate "status-viewers"` so unauthorized visitors cannot inspect infrastructure metrics.
2. **Local HTTP-friendly Redirects**:
   In the `(matrix_gate)` snippet, use a relative redirect (`/login.html?redirect={http.request.orig_uri}&room={args[0]}`) instead of hardcoded `https://{host}/...`. This prevents connection timeouts when running automated tests locally over plain HTTP (`AUTO_HTTPS=off`).
3. **Local Route for Prometheus Testing**:
   Map `handle_path /api/status/*` on the `www`/`localhost` vhost to `prometheus:9090` (in addition to `status.keinstein0.ch`) so integration tests can exercise gated Prometheus access on both hostnames without custom host DNS overrides.
4. **Static Auth & Error Pages**:
   Serve `login.html`, `401.html`, `403.html`, `404.html`, and `/auth-assets/*` from the `homepage` container so `forward_auth` redirects and `handle_errors` resolve valid HTML pages while preserving HTTP status codes.

### 1.2 Docker Compose Configuration
1. **Tuwunel Mock Service with Profile**:
   `docker-compose.yml` defines a lightweight Matrix homeserver mock container under the `dev` and `test` profiles:
   ```yaml
   tuwunel-mock:
     build:
       context: ./tests/mock-tuwunel
     container_name: tuwunel-mock
     networks:
       homeserver_internal:
         aliases:
           - tuwunel
     profiles:
       - dev
       - test
   ```
   *Behavior*:
   - In **Production** (`docker-compose.prod.yml`): The mock does not exist; services connect to the real Tuwunel homeserver over `proxy-net`.
   - In **Test / Dev** (`docker compose --profile test up -d`): The mock starts and resolves as `tuwunel:8008` over `homeserver_internal`.

2. **Test Environment File (`.env.test`)**:
   Provides deterministic, non-secret dummy values for CI and local test runs (covering Auth Gateway, Matrix Adapter, Backup Worker local restic repo, cookie domain, and `AUTO_HTTPS=off`).

---

## 2. Unit Testing Instructions (Phase 1)

Unit tests run isolated from the network, with zero external dependencies, executing in seconds.

### 2.1 Auth Service (Python / Flask)
- **Scope**:
  - Session cookie generation, cryptographic signing, and expiration verification.
  - Route authorization logic (`/verify`) and login/logout using mocked HTTP responses (`responses`).
  - Room membership caching and cache eviction behavior.
  - Tuwunel health probe (`/metrics/tuwunel`) exporting `tuwunel_up` and `tuwunel_probe_duration_seconds`.
  - Negative tests: invalid signatures, expired sessions, malformed room IDs.
- **Execution Command**:
  ```bash
  cd AuthService
  pip install -r requirements-dev.txt
  pytest -v tests/
  ```

### 2.2 Homepage (SvelteKit / Vite)
- **Scope**:
  - Svelte component rendering and reactive state updates.
  - Auth helper unit tests (`loginForm.test.js`) via Vitest.
  - Type/template check and static build validation (`npm run check` and `npm run build`).
- **Execution Command**:
  ```bash
  cd Homepage
  npm run check
  npm run build
  npm run test
  ```

### 2.3 Matrix Adapter (Go)
- **Scope**:
  - `cmd/matrixadapter`: `/healthz` readiness (`200` when connected to NATS, `503` when disconnected) and Prometheus `/metrics` exposition (`client_golang` custom + Go/process metrics).
  - `internal/matrix`: Client config validation, user ID normalization, room alias caching, DM room creation & `m.direct` persistence across restarts, and `/_matrix/client/v3/sync` reply polling (ignoring bot self-echo).
  - `internal/notify`: JSON and plain-text payload parsing, `DEFAULT_NOTIFY_TARGET` fallback, invalid-payload rejection (`ErrInvalidPayload` -> JetStream `Term`), and transient error propagation (`Nak`).
  - `internal/backup`: Hardcoded `!admin server backup-database` command dispatch, `backup.tuwunel.snapshot_ready` emission on success, and `notify.backup` alert emission on Tuwunel error or timeout.
- **Execution Command**:
  ```bash
  cd MatrixAdapter
  go test -v -race ./...
  golangci-lint run --config .golangci.yml ./...
  ```

### 2.4 Backup Worker (Go + restic)
- **Scope**:
  - `cmd/backupworker`: `/healthz` readiness and Prometheus `/metrics` exposition (`client_golang` custom + Go/process metrics).
  - `internal/restic`: `restic` CLI wrapper validation, automatic `restic init` when repository is uninitialized, source-path filtering, `backup`/`forget --prune`/`restore` argument construction.
  - `internal/worker`: NATS 2.14 schedule normalization (`5-field` -> `6-field` cron, `@daily`, `@every`), `backup.tuwunel.snapshot_ready` execution flow, Prometheus metric updates (`backup_runs_total`, `backup_last_status`, `backup_last_duration_seconds`), and `notify.backup` notifications on success/failure.
- **Execution Command**:
  ```bash
  cd BackupWorker
  go test -v -race ./...
  golangci-lint run --config .golangci.yml ./...
  ```

### 2.5 ICS Proxy (Go)
- **Scope**:
  - `internal/config`: Environment variable validation (`TRELLO_ICS_URL`, `SCHULNETZ_ICS_URL`, `TZ`, `PORT`, `CACHE_TTL`, `UPSTREAM_TIMEOUT`).
  - `internal/cache`: Thread-safe TTL hits/expiry, concurrent fetch coalescing, caller-cancel isolation, stale-on-error fallback, cold-cache failure propagation, and bounded HTTP fetcher.
  - `internal/ical`: Trello UTC/`TZID`/floating-to-all-day conversion (CET/CEST midnight crossing, `DURATION` stripping), Schulnetz Centerboard UID classification (lessons vs. `P_*`/`T_*`/`T_frn_*`), today-only lesson filtering, secret `URL:` header stripping, and round-trip RFC 5545 validity.
  - `cmd/icsproxy`: HTTP handlers, cold `502` vs. stale `200` behavior, URL redaction in error logs, `-healthcheck` probe, and Prometheus `/metrics` exposition (`ics_proxy_*` + Go/process metrics).
- **Execution Command**:
  ```bash
  cd IcsProxy
  go test -v -race ./...
  golangci-lint run --config .golangci.yml ./...
  ```

---

## 3. Integration Testing Scenarios (Phase 2)

Integration tests spin up the containerized stack using `docker compose --profile test --env-file .env.test up -d --build` and execute end-to-end scenarios inside the compose network via the `test-runner` service (`tests/integration/`).

### Integration Test Scenarios Table

| Scenario ID | Test File | Component / Area | Test Scenario | Description / Verification | Expected Result |
|---|---|---|---|---|---|
| **INT-CAD-01** | `test_caddy.py` | Caddy | Ingress & Matrix Client Discovery | Verify Caddy starts cleanly and serves `GET /.well-known/matrix/client` on `matrix.keinstein0.ch`. | HTTP 200 OK with valid `m.homeserver.base_url` JSON payload. |
| **INT-CAD-02** | `test_caddy.py` | Caddy | Public Static Assets | Request public auth files (`/login.html`, `/auth-assets/style.css`, `/auth-assets/loginForm.js`). | HTTP 200 OK; no `forward_auth` redirect triggered. |
| **INT-CAD-03** | `test_caddy.py` | Caddy | Forward Auth Redirection | Request a gated Prometheus route (`/api/status/-/healthy`) without session cookies. | HTTP 302 Redirect to `/login.html?redirect=...&room=status-viewers`. |
| **INT-CAD-04** | `test_caddy.py` | Caddy | Header Security | Inspect response headers from Caddy on `www.keinstein0.ch`. | `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Server` header stripped. |
| **INT-CAD-05** | `test_caddy.py` | Caddy | Matrix S2S Federation Discovery | Request `GET /.well-known/matrix/server` on `matrix.keinstein0.ch`. | HTTP 200 OK with `{"m.server": "matrix.keinstein0.ch:443"}`. |
| **INT-AUT-01** | `test_auth_gateway.py` | Auth Gateway | Gateway Self-Health | Probe `GET http://matrix-auth-gateway:5000/healthz`. | HTTP 200 OK; body `"ok"`. |
| **INT-AUT-02** | `test_auth_gateway.py` | Auth Gateway | Valid Login Flow | `POST /login` with valid credentials (`alice` / `password`) against `tuwunel-mock`. | HTTP 302 redirect with signed `HttpOnly` `matrix_auth_session` cookie. |
| **INT-AUT-03** | `test_auth_gateway.py` | Auth Gateway | Invalid Credentials | `POST /login` with wrong password. | HTTP 302 redirect to `/login.html?error=invalid_credentials&...`; no session cookie issued. |
| **INT-AUT-04** | `test_auth_gateway.py` | Auth Gateway | Unauthorized Member (403) | Access `/api/status/-/healthy` as `bob` (valid login, NOT in `status-viewers`). | `forward_auth` returns HTTP 403 Forbidden; Caddy serves `403.html` with status 403. |
| **INT-AUT-05** | `test_auth_gateway.py` | Auth Gateway | Logout Flow | `GET /logout` with an active session cookie. | Session invalidated; cookie expired (`Max-Age=0`); subsequent protected requests redirect to `/login.html`. |
| **INT-PRM-01** | `test_prometheus.py` | Prometheus | Service Self-Health | Probe `GET http://prometheus:9090/-/healthy`. | HTTP 200 OK; Prometheus reports healthy. |
| **INT-PRM-02** | `test_prometheus.py` | Prometheus | Service Readiness | Probe `GET http://prometheus:9090/-/ready`. | HTTP 200 OK; Prometheus reports ready. |
| **INT-PRM-03** | `test_prometheus.py` | Prometheus | Query API | Query `GET /api/v1/query?query=up` on Prometheus. | HTTP 200 OK; `"status": "success"` with non-empty `result`. |
| **INT-PRM-04** | `test_prometheus.py` | Prometheus | Targets API | Query `GET /api/v1/targets` on Prometheus. | HTTP 200 OK; all 9 jobs (`prometheus`, `matrix-auth-gateway`, `homepage`, `caddy`, `tuwunel`, `backup-worker`, `matrix-adapter`, `nats`, `ics-proxy`) registered in `activeTargets`. |
| **INT-PRM-05** | `test_prometheus.py` | Prometheus | Protected Prometheus Access | Access Prometheus via Caddy protected route (`/api/status/-/healthy`) without and with a valid `status-viewers` cookie. | HTTP 302 Redirect to `/login.html` without cookie; HTTP 200 OK with valid session cookie. |
| **INT-PRM-06** | `test_prometheus.py` | Prometheus / Auth Gateway | Tuwunel Health Probe | Verify `tuwunel-mock` returns `404` on `/metrics` (matching real Tuwunel), probe `/metrics/tuwunel` directly and through Caddy `:9100`, toggle `tuwunel-mock` failure mode, and recover. | Exports `tuwunel_up 1` when healthy, flips to `tuwunel_up 0` under failure, and returns to `tuwunel_up 1` after recovery. |
| **INT-NAT-01** | `test_nats.py` | NATS | Broker Self-Health | Probe `GET http://nats:8222/healthz`. | HTTP 200 OK with `{"status": "ok"}`. |
| **INT-NAT-02** | `test_nats.py` | NATS | JetStream Readiness | Query `/varz` and `/jsz` on NATS monitoring port `8222`. | `server_name == "homeserver-nats"`, JetStream enabled, `store_dir == "/data/jetstream"`, non-zero memory/storage limits. |
| **INT-NAT-03** | `test_nats.py` | NATS | TCP Protocol & Pub/Sub | Open raw TCP socket to `nats:4222`, inspect `INFO` banner, subscribe and publish a ping message. | `INFO` advertises `"jetstream": true`; published `MSG` + `PONG` returned cleanly. |
| **INT-NAT-04** | `test_nats.py` | NATS Exporter | Sidecar Prometheus Metrics | Probe `http://nats-exporter:7777/metrics` and `http://caddy:9100/metrics/nats`. | HTTP 200 OK exposing `gnatsd_varz_connections` and `jetstream_*` metrics. |
| **INT-ADP-01** | `test_matrix_adapter.py` | Matrix Adapter | NATS `notify` -> Matrix DM & Metrics | Probe `/healthz`, publish JSON `{"target":"alice","message":"..."}` to NATS `notify`, inspect `tuwunel-mock` `/__admin/messages` and `/metrics` (direct + Caddy `:9100`). | MatrixAdapter creates/reuses DM room, delivers message to `tuwunel-mock`, and exposes `matrix_adapter_*` + Go/process metrics. |
| **INT-ADP-02** | `test_matrix_adapter.py` | Matrix Adapter | Tuwunel Backup Trigger | Subscribe to `backup.tuwunel.snapshot_ready`, publish `backup.tuwunel.requested` on NATS. | MatrixAdapter posts `!admin server backup-database` in `!admins:keinstein0.ch`, reads Tuwunel's `/sync` reply, and emits `backup.tuwunel.snapshot_ready`. |
| **INT-BKP-01** | `test_backup_worker.py` | Backup Worker | Health, Metrics & Schedule | Probe `/healthz`, `/metrics` (direct and via `caddy:9100/metrics/backup`), and NATS `/jsz?streams=true`. | HTTP 200 with `backup_last_status` + Go/process metrics; JetStream `BACKUPS` stream exists with `allow_msg_schedules: true` and registered schedule message. |
| **INT-BKP-02** | `test_backup_worker.py` | Backup Worker + Matrix Adapter | End-to-End Backup Pipeline | Publish `backup.tuwunel.requested` on NATS; wait for restic run and completion DM. | Full choreography succeeds: Tuwunel admin backup -> `snapshot_ready` -> real `restic` init/backup/prune -> `backup_last_status{job="tuwunel"} 1` -> Matrix completion DM delivered to `tuwunel-mock`. |
| **INT-ICS-01** | `test_ics_proxy.py` | ICS Proxy | Health & Internal Metrics | Probe `http://ics-proxy:8080/health`, `http://ics-proxy:8080/metrics`, and `http://caddy:9100/metrics/ics-proxy`. | HTTP 200 `ok`; metrics expose `ics_proxy_*`, `go_goroutines`, and `process_resident_memory_bytes`. |
| **INT-ICS-02** | `test_ics_proxy.py` | ICS Proxy / Caddy | Basic Auth & Surface Isolation | Request `calendar.keinstein0.ch` without credentials, with wrong password, and for internal paths (`/health`, `/metrics`, `/`) with valid credentials. | `401` with `WWW-Authenticate: Basic` when unauthenticated/wrong password; `404` for non-`.ics` paths. |
| **INT-ICS-03** | `test_ics_proxy.py` | ICS Proxy / Caddy | Trello All-Day Conversion | Authenticated `GET http://calendar.keinstein0.ch/trello.ics`. | HTTP 200 `text/calendar`; midnight UTC crossing lands on correct `Europe/Zurich` `VALUE=DATE`; `DURATION` stripped. |
| **INT-ICS-04** | `test_ics_proxy.py` | ICS Proxy / Caddy | Schulnetz Filtering & Cache | Authenticated `GET /schulnetz-lessons.ics` and `/schulnetz-events.ics` on `calendar.keinstein0.ch`, then inspect `caddy:9100/metrics/ics-proxy`. | Today's lessons only on lessons feed; exams/events/vacations on events feed; secret `URL:` stripped; second call hits cache (`state="fresh"`). |
| **INT-HOM-01** | `test_homepage.py` | Homepage | Static Build Delivery | Caddy serves static production build of Homepage from the `homepage` nginx container. | HTTP 200 OK for `/`, `/auth-assets/style.css`, and `/auth-assets/loginForm.js` with correct MIME types. |
| **INT-CMP-01** | `test_compose.py` | Docker Compose | Compose Config Validation | Run `docker compose config` and `docker compose --profile test config`. | Configuration validates with exit code 0; volume/network references resolve cleanly. |
| **INT-CMP-02** | `test_compose.py` | Docker Compose | Healthcheck Cascading | Poll `docker compose ps` until all healthchecked containers report healthy (`matrix-auth-gateway`, `prometheus`, `caddy`, `nats`, `matrix-adapter`, `backup-worker`, `ics-proxy`) and `tuwunel-mock` is up. | All services transition to `healthy` state without restarting or crashing. |

---

## 4. Execution Workflow

### Automated CI Pipeline Sequence
1. **Lint & Static Analysis**:
   - `golangci-lint` (Matrix Adapter, Backup Worker, ICS Proxy)
   - `flake8` / `black --check` (Auth Service)
   - `svelte-check` (Homepage)
2. **Run Unit Tests**:
   - Go unit tests with `-race` (`MatrixAdapter`, `BackupWorker`, `IcsProxy`)
   - Python unit tests (`pytest` in `AuthService`)
   - SvelteKit build + Vitest (`Homepage`)
3. **Build & Spin Up Test Containers**:
   ```bash
   docker compose --profile test --env-file .env.test up -d --build
   ```
4. **Wait for Healthchecks**:
   `tests/integration/conftest.py` waits until `tuwunel-mock`, `matrix-auth-gateway`, `prometheus`, `nats`, `nats-exporter`, `matrix-adapter`, `backup-worker`, `ics-proxy`, and `caddy` are all reachable.
5. **Run Integration Suite**:
   Execute the in-network `test-runner` container asserting `INT-CAD-*`, `INT-AUT-*`, `INT-PRM-*`, `INT-NAT-*`, `INT-ADP-*`, `INT-BKP-*`, `INT-ICS-*`, `INT-HOM-01`, and `INT-CMP-*`.
6. **Teardown**:
   ```bash
   docker compose --profile test --env-file .env.test down -v
   ```
