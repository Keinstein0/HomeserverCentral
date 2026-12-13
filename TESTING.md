# Testing Specification & QA Strategy

This document outlines the testing strategy for HomeserverCentral, detailing the pre-testing project adjustments, unit testing instructions per component, and integration test scenarios across the full container stack.

---

## 1. Pre-Testing Preparations & Project Adjustments

Before running automated unit and integration test suites, the following configuration and environment adjustments are required.

### 1.1 Caddyfile Adjustments
1. **Protect Status API Endpoint via Forward Auth**:
   Wrap the Status API route with `import matrix_gate "status-viewers"` so that unauthorized visitors cannot inspect infrastructure status.
2. **Local HTTP-friendly Redirects**:
   In the `(matrix_gate)` snippet, change the hardcoded `https://{host}/login.html...` redirect to a scheme-aware or relative redirect (`/login.html?redirect={http.request.orig_uri}&room={args[0]}`). This prevents connection timeouts when running automated tests locally over plain HTTP (`http://localhost` with `AUTO_HTTPS=off`).
3. **Local Route for Status Testing**:
   Ensure a local path (such as `handle /api/status/*` or `status.localhost`) is mapped to `prometheus:9090` so test runners can execute integration requests against `localhost` without requiring custom DNS overrides.
4. **Static Auth & Error Pages**:
   Ensure `login.html`, `403.html`, and `404.html` exist in `Homepage/static` so forward_auth error and redirect handlers resolve valid HTML pages.

### 1.2 Docker Compose Configuration
1. **Tuwunel Mock Service with Profile**:
   Add a lightweight Matrix homeserver mock container to `docker-compose.yml` configured under the `test` (and/or `dev`) profile:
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
       - test
   ```
   *Behavior*:
   - In **Production** (`docker compose up -d`): The mock container is ignored; services connect to the real Matrix homeserver.
   - In **Test / Dev** (`docker compose --profile test up -d`): The mock starts and resolves as `tuwunel:8008` over the internal network.

2. **Test Environment File (`.env.test`)**:
   Provide deterministic dummy secrets for CI and local test runs:
   ```env
   GATEWAY_SECRET_KEY=test_secret_key_12345
   BOT_ACCESS_TOKEN=test_bot_token_abcde
   HOMESERVER_URL=http://tuwunel:8008
   AUTO_HTTPS=off
   ```

---

## 2. Unit Testing Instructions (Phase 1)

Unit tests run isolated from the network, with zero external dependencies, executing in seconds.

### 2.1 Status API (Go)
- **Scope**:
  - `internal/checker`: Unit tests using `httptest.Server` verifying `UP`, `DOWN`, and timeout parsing.
  - `internal/cache`: Stampede prevention and TTL expiry tests using `singleflight`.
  - `internal/registry`: Registration, lookup, and duplicate ID handling.
  - `internal/server`: HTTP status handlers for `/healthz`, `/services`, and `/services/{id}`.
- **Execution Command**:
  ```bash
  cd StatusAPI
  go test -v -race ./...
  ```
  *(Or inside Docker if Go is not installed on the host runner):*
  ```bash
  docker run --rm -v "$PWD/StatusAPI:/app" -w /app golang:1.24-alpine go test -v -race ./...
  ```

### 2.2 Auth Service (Python / Flask)
- **Scope**:
  - Session cookie generation, cryptographic signing, and expiration verification.
  - Route authorization logic (`/verify`) using mocked HTTP responses (via `unittest.mock` or `responses`).
  - Room membership caching and cache eviction behavior.
  - Negative tests: invalid signatures, expired sessions, malformed room IDs.
- **Execution Command**:
  ```bash
  cd AuthService
  pytest -v tests/
  ```

### 2.3 Homepage (SvelteKit / Vite)
- **Scope**:
  - Svelte component rendering and reactive state updates.
  - Store and helper utility unit tests via Vitest.
  - Static build validation (`npm run check` and `npm run build`).
- **Execution Command**:
  ```bash
  cd Homepage
  npm run check
  npm run test # (Vitest suite)
  ```

### 2.4 Matrix Adapter (Go)
- **Scope**:
  - `cmd/matrixadapter`: `/healthz` readiness (`200` when connected to NATS, `503` when disconnected).
  - `internal/matrix`: Client config validation, user ID normalization, room alias caching, DM room creation & `m.direct` persistence across restarts, and `/_matrix/client/v3/sync` reply polling (ignoring bot self-echo).
  - `internal/notify`: JSON and plain-text payload parsing, `DEFAULT_NOTIFY_TARGET` fallback, invalid-payload rejection (`ErrInvalidPayload` -> JetStream `Term`), and transient error propagation (`Nak`).
  - `internal/backup`: Hardcoded `!admin server backup-database` command dispatch, `backup.tuwunel.snapshot_ready` emission on success, and `notify.backup` alert emission on Tuwunel error or timeout.
- **Execution Command**:
  ```bash
  cd MatrixAdapter
  go test -v -race ./...
  golangci-lint run --config .golangci.yml ./...
  ```

### 2.5 Backup Worker (Go + restic)
- **Scope**:
  - `cmd/backupworker`: `/healthz` readiness and Prometheus `/metrics` exposition.
  - `internal/restic`: `restic` CLI wrapper validation, automatic `restic init` when repository is uninitialized, source-path filtering, `backup`/`forget --prune`/`restore` argument construction.
  - `internal/worker`: NATS 2.14 schedule normalization (`5-field` -> `6-field` cron, `@daily`, `@every`), `backup.tuwunel.snapshot_ready` execution flow, Prometheus metric updates (`backup_runs_total`, `backup_last_status`, `backup_last_duration_seconds`), and `notify.backup` notifications on success/failure.
- **Execution Command**:
  ```bash
  cd BackupWorker
  go test -v -race ./...
  golangci-lint run --config .golangci.yml ./...
  ```

---

## 3. Integration Testing Scenarios (Phase 2)

Integration tests spin up the containerized stack using `docker compose --profile test up -d` and execute end-to-end HTTP scenarios through Caddy and internal networks.

### Integration Test Scenarios Table

| Scenario ID | Component / Area | Test Scenario | Description / Verification | Expected Result |
|---|---|---|---|---|
| **INT-CAD-01** | Caddy | Ingress & Startup Health | Verify Caddy parses Caddyfile and starts without syntax errors. Probe `GET /_matrix/client/.well-known/matrix/client`. | HTTP 200 OK with valid Matrix discovery JSON payload. |
| **INT-CAD-02** | Caddy | Public Static Assets | Request public files (`/login.html`, `/auth-assets/*`). | HTTP 200 OK; no forward_auth redirection triggered. |
| **INT-CAD-03** | Caddy | Forward Auth Redirection | Request a protected route without session cookies (e.g. `/` or protected `/status`). | HTTP 302 Redirect to `/login.html?redirect=...`. |
| **INT-CAD-04** | Caddy | Header Security | Inspect response headers from Caddy on `localhost`. | `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Server` header stripped. |
| **INT-AUT-01** | Auth Gateway | Gateway Self-Health | Probe `GET http://matrix-auth-gateway:5000/healthz` (or via Caddy `/healthz` if mapped). | HTTP 200 OK; response status `"ok"`. |
| **INT-AUT-02** | Auth Gateway | Valid Login Flow | `POST /login` with valid credentials of a user belonging to the required room (against `tuwunel-mock`). | HTTP 302 redirect with valid signed session cookie in `Set-Cookie`. |
| **INT-AUT-03** | Auth Gateway | Invalid Credentials | `POST /login` with incorrect password or invalid username. | HTTP 302 redirect to `/login.html?error=1` (or 401/403); no session cookie issued. |
| **INT-AUT-04** | Auth Gateway | Unauthorized Member (403) | Attempt access to protected route with session of a user NOT in the required room. | Forward auth returns HTTP 403 Forbidden; Caddy displays `403.html`. |
| **INT-AUT-05** | Auth Gateway | Logout Flow | `GET /logout` with an active session cookie. | Session invalidated in gateway; `Set-Cookie` expired; subsequent protected requests redirect to `/login.html`. |
| **INT-PRM-01** | Prometheus | Service Self-Health | Probe `GET http://prometheus:9090/-/healthy`. | HTTP 200 OK; Prometheus reports healthy. |
| **INT-PRM-02** | Prometheus | Service Readiness | Probe `GET http://prometheus:9090/-/ready`. | HTTP 200 OK; Prometheus reports ready. |
| **INT-PRM-03** | Prometheus | Query API | Query `GET /api/v1/query?query=up` on Prometheus. | HTTP 200 OK; `"status": "success"` with non-empty `result`. |
| **INT-PRM-04** | Prometheus | Targets API | Query `GET /api/v1/targets` on Prometheus. | HTTP 200 OK; `"status": "success"` with all 8 jobs (`prometheus`, `matrix-auth-gateway`, `homepage`, `caddy`, `tuwunel`, `backup-worker`, `matrix-adapter`, `nats`) registered in `activeTargets`. |
| **INT-PRM-05** | Prometheus | Protected Status Access | Attempt to access Prometheus through Caddy protected route (`/api/status/-/healthy`) without login cookie. | HTTP 302 Redirect to `/login.html`. Access granted (HTTP 200 OK) with valid session cookie. |
| **INT-PRM-06** | Prometheus / Auth Gateway | Tuwunel Health Probe | Verify `tuwunel-mock` returns `404` on `/metrics` (matching real Tuwunel), probe `GET /metrics/tuwunel` directly and through Caddy `:9100`, toggle `mock-tuwunel` failure mode, and recover. | Exports `tuwunel_up 1` when healthy, flips to `tuwunel_up 0` under failure, and returns to `tuwunel_up 1` after recovery. |
| **INT-NAT-01** | NATS | Broker Self-Health | Probe `GET http://nats:8222/healthz`. | HTTP 200 OK with `{"status": "ok"}`. |
| **INT-NAT-02** | NATS | JetStream Readiness | Query `/varz` and `/jsz` on NATS monitoring port `8222`. | `server_name == "homeserver-nats"`, JetStream enabled, `store_dir == "/data/jetstream"`, non-zero memory/storage limits. |
| **INT-NAT-03** | NATS | TCP Protocol & Pub/Sub | Open raw TCP socket to `nats:4222`, inspect `INFO` banner, subscribe and publish a ping message. | `INFO` advertises `"jetstream": true`; published `MSG` + `PONG` returned cleanly. |
| **INT-NAT-04** | NATS Exporter | Sidecar Prometheus Metrics | Probe `http://nats-exporter:7777/metrics` and `http://caddy:9100/metrics/nats`. | HTTP 200 OK exposing `gnatsd_varz_connections` and `jetstream_*` metrics. |
| **INT-ADP-01** | Matrix Adapter | NATS `notify` -> Matrix DM | Probe `/healthz`, publish JSON `{"target":"alice","message":"..."}` to NATS `notify`, inspect `tuwunel-mock` `/__admin/messages`. | MatrixAdapter creates/reuses DM room and delivers the message to `tuwunel-mock`. |
| **INT-ADP-02** | Matrix Adapter | Tuwunel Backup Trigger | Subscribe to `backup.tuwunel.snapshot_ready`, publish `backup.tuwunel.requested` on NATS. | MatrixAdapter posts `!admin server backup-database` in `!admins:keinstein0.ch`, reads Tuwunel's `/sync` reply, and emits `backup.tuwunel.snapshot_ready`. |
| **INT-BKP-01** | Backup Worker | Health, Metrics & Schedule | Probe `/healthz`, `/metrics` (direct and via `caddy:9100/metrics/backup`), and NATS `/jsz?streams=true`. | HTTP 200 with `backup_last_status` metric; JetStream `BACKUPS` stream exists with `allow_msg_schedules: true` and registered schedule message. |
| **INT-BKP-02** | Backup Worker + Matrix Adapter | End-to-End Backup Pipeline | Publish `backup.tuwunel.requested` on NATS; wait for restic run and completion DM. | Full choreography succeeds: Tuwunel admin backup -> `snapshot_ready` -> real `restic` init/backup/prune -> `backup_last_status{job="tuwunel"} 1` -> Matrix completion notification delivered to `tuwunel-mock`. |
| **INT-HOM-01** | Homepage | Static Build Delivery | Caddy serves static production build of Homepage from the `homepage` nginx container. | HTTP 200 OK for `/`, `/auth-assets/style.css`, and `/auth-assets/loginForm.js` with correct MIME types. |
| **INT-CMP-01** | Docker Compose | Compose Config Validation | Run `docker compose config` and `docker compose --profile test config`. | Configuration validates with exit code 0; volume/network references resolve cleanly. |
| **INT-CMP-02** | Docker Compose | Healthcheck Cascading | Poll `docker compose ps` until all healthchecked containers report healthy (`matrix-auth-gateway`, `prometheus`, `caddy`, `nats`, `matrix-adapter`, `backup-worker`) and `tuwunel-mock` is up. | All services transition to `healthy` state without restarting or crashing. |

---

## 4. Execution Workflow

### Automated CI Pipeline Sequence
1. **Lint & Static Analysis**:
   - `golangci-lint` (Matrix Adapter, Backup Worker)
   - `flake8` / `black` (Auth Service)
   - `svelte-check` (Homepage)
2. **Run Unit Tests**:
   - Go unit tests with `-race` (`MatrixAdapter`, `BackupWorker`)
   - Python unit tests (`pytest` in `AuthService`)
   - SvelteKit build + Vitest (`Homepage`)
3. **Build & Spin Up Test Containers**:
   ```bash
   docker compose --profile test --env-file .env.test up -d --build
   ```
4. **Wait for Healthchecks**:
   `conftest.py` waits until `tuwunel-mock`, `matrix-auth-gateway`, `prometheus`, `nats`, `matrix-adapter`, `backup-worker`, and `caddy` are all reachable.
5. **Run Integration Suite**:
   Execute the in-network `test-runner` container asserting `INT-CAD-*`, `INT-AUT-*`, `INT-PRM-*`, `INT-NAT-*`, `INT-ADP-*`, `INT-BKP-*`, `INT-HOM-01`, and `INT-CMP-*`.
6. **Teardown**:
   ```bash
   docker compose --profile test --env-file .env.test down -v
   ```
