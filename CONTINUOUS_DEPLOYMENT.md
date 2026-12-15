# Continuous Deployment Architecture & Roadmap

This document outlines the architecture, security model, and implementation roadmap for Continuous Deployment (CD) to the homeserver.

---

## 1. High-Level Concept

The deployment pipeline is built around an **asymmetric hybrid model**:
* **Heavy work happens on GitHub Actions:** Linting, automated testing, asset compilation, and Docker image builds are performed in GitHub's cloud environment to conserve homeserver CPU and RAM.
* **Minimal work happens on the homeserver:** The homeserver (an 8 GB RAM gateway/router machine) only pulls pre-built container images and static configs, keeping local resource usage and deployment latency minimal.
* **Super Caddy stays online:** Caddy manages ingress for the Matrix server, other physical LAN machines, and central services. It remains continuously running to prevent dropping connections or tearing down TLS tunnels.

---

## 2. Selected Architecture: Micro-Frontend Hybrid

Rather than baking static files into Caddy (which forces a gateway restart) or moving loose files over the filesystem (which creates state and sync complexity), we adopt a micro-container approach:

1. **`caddy` (Super Reverse Proxy):**
   - Continuously running front door (`caddy:2.11`).
   - Terminates TLS, proxies to Matrix, Prometheus, Homepage, and local services, and exposes the internal `:9100` read-only metrics proxy.
   - Applies zero-downtime hot-reloads (`caddy reload`) when route configurations change.

2. **`homepage` (Lightweight Frontend Container):**
   - Packaged as a dedicated `nginx:alpine` container serving the compiled SvelteKit static bundle and shared auth/error pages (`/login.html`, `/401.html`, `/403.html`, `/404.html`, `/auth-assets/*`).
   - Runs with a minimal memory footprint (~5–8 MB RAM) and can be restarted independently in less than a second without touching Caddy.

3. **Custom Backend Microservices (GHCR):**
   - `matrix-auth-gateway` (Python / Flask / Gunicorn) — Matrix room-membership `forward_auth` gateway and Tuwunel health probe.
   - `matrix-adapter` (Go) — Two-way NATS JetStream ↔ Matrix bridge (alerts + Tuwunel admin backup trigger).
   - `backup-worker` (Go + `restic`) — NATS-scheduled off-box encrypted backup worker.
   - All four custom images (`homepage`, `matrix-auth-gateway`, `matrix-adapter`, `backup-worker`) are built on GitHub Actions and pushed to GitHub Container Registry (GHCR) tagged with both `:latest` and the 12-character commit SHA.

4. **Infrastructure & Sidecar Images (Docker Hub):**
   - `prom/prometheus:latest`, `nats:2.14-alpine`, `nginx/nginx-prometheus-exporter:latest`, and `natsio/prometheus-nats-exporter:latest` are pulled directly from Docker Hub and configured via mounted repo config files (`Prometheus/prometheus.yml`, `NATS/nats-server.conf`).

---

## 3. Security & Webhook Model

Because SSH and VPN tunnels are prohibited by network policy, the deployment trigger is an inbound HTTPS webhook call hardened with defense-in-depth:

1. **Cryptographic Request Authentication:**
   - **Current implementation (`.github/workflows/deploy.yml`):** HMAC-SHA256 signature (`X-Hub-Signature-256`) computed over the JSON payload using a high-entropy `DEPLOY_WEBHOOK_SECRET` and verified by the host webhook receiver.
   - **Planned upgrade (GitHub OIDC Cryptographic Attestation):** GitHub Actions requests a short-lived OIDC JWT signed by GitHub (`token.actions.githubusercontent.com`) containing verified repository, branch (`refs/heads/main`), and actor claims, verified against GitHub's public JWKS.

2. **Zero Command Injection (Static Action):**
   - The webhook endpoint accepts no execution arguments or commands from the network.
   - Any valid incoming trigger executes one predefined, static, `flock`-guarded shell script (`scripts/deploy.sh`) on the host filesystem.

3. **Network & Proxy Hardening in Caddy:**
   - Method restriction (`POST` only; non-`POST` returns `405 Method Not Allowed`).
   - Planned hardening: obscure webhook route path, IP restriction limiting calls to GitHub's public runner IP ranges (via GitHub's meta API), and strict rate-limiting (e.g., max 2 triggers per minute).

---

## 4. End-to-End Workflow

```
[ Developer ]
      │
      │ git push origin main
      ▼
┌────────────────────────────────────────────────────────┐
│ GitHub Actions                                         │
│  ├─ 1. ci.yml: lint, unit tests, integration tests     │
│  ├─ 2. build.yml: build & push Docker images to GHCR:  │
│  │     • ghcr.io/keinstein0/homepage                   │
│  │     • ghcr.io/keinstein0/matrix-auth-gateway        │
│  │     • ghcr.io/keinstein0/matrix-adapter             │
│  │     • ghcr.io/keinstein0/backup-worker              │
│  └─ 3. deploy.yml: sign payload (HMAC-SHA256) & POST   │
│        to https://www.keinstein0.ch/webhook/deploy     │
└───────────────────────────┬────────────────────────────┘
                            │
                            │ HTTPS POST /webhook/deploy
                            │ (X-Hub-Signature-256: sha256=...)
                            ▼
┌────────────────────────────────────────────────────────┐
│ Homeserver: Super Caddy Ingress                        │
│  ├─ Enforces POST method (405 otherwise)               │
│  ├─ (Planned) Verifies IP range & applies rate limit   │
│  └─ Rewrites to /hooks/deploy-homeserver -> :9000      │
└───────────────────────────┬────────────────────────────┘
                            │
                            ▼
┌────────────────────────────────────────────────────────┐
│ Homeserver: Webhook Runner (e.g. adnanh/webhook)       │
│  ├─ Validates HMAC-SHA256 signature (or OIDC JWT)      │
│  └─ Executes local static deploy script                │
└───────────────────────────┬────────────────────────────┘
                            │
                            ▼
┌────────────────────────────────────────────────────────┐
│ Homeserver: scripts/deploy.sh (flock-guarded)          │
│  ├─ 1. git fetch & pull --ff-only origin main          │
│  │     (updates Caddyfile, prometheus.yml, nats conf)  │
│  ├─ 2. docker compose -f docker-compose.prod.yml pull  │
│  ├─ 3. docker compose -f docker-compose.prod.yml       │
│  │     up -d --remove-orphans                          │
│  └─ 4. docker compose exec -T caddy caddy reload       │
│        (0 ms downtime, no dropped Matrix connections)  │
└────────────────────────────────────────────────────────┘
```

---

## 5. Roadmap & Tasks to Complete

### Phase 1: Container & Build Preparations
- [x] **Frontend Production Dockerfile**: Create a minimal production Dockerfile for `Homepage` (`nginx:alpine`) serving static files built from SvelteKit.
- [x] **GHCR Publishing Pipeline**: Build and push all four custom container images (`homepage`, `matrix-auth-gateway`, `matrix-adapter`, `backup-worker`) to GHCR in `.github/workflows/build.yml` after CI passes on `main`.
- [x] **Production Compose Definition**: Create `docker-compose.prod.yml` referencing GHCR images, official infra images (`caddy`, `prometheus`, `nats`, exporters), external `proxy-net`, and `internal: true` networks.

### Phase 2: Webhook Runner & Host Hardening
- [x] **Host Deploy Script**: Create the idempotent, `flock`-guarded host script (`scripts/deploy.sh`) running `git pull --ff-only`, `docker compose pull`, `docker compose up -d --remove-orphans`, and `caddy reload`.
- [ ] **Webhook Receiver Hardening**: Ensure the host webhook daemon (e.g. `adnanh/webhook`) runs under an unprivileged user with minimal Docker permissions.
- [ ] **OIDC Attestation Upgrade**: Upgrade signature verification from static HMAC-SHA256 (`DEPLOY_WEBHOOK_SECRET`) to short-lived GitHub OIDC JWTs verified against GitHub JWKS.

### Phase 3: Ingress & Caddy Routing
- [x] **Internal Routing Update**: Route `www.keinstein0.ch` and shared auth/error pages to the `homepage` container, and `status.keinstein0.ch` to `prometheus:9090`.
- [x] **Webhook Route Definition**: Proxy `POST /webhook/deploy*` in `Caddy/Caddyfile` to `host.docker.internal:9000/hooks/deploy-homeserver` (rejecting non-POST with `405`).
- [ ] **Access Restrictions**: Apply Caddy filters (GitHub IP range checks, rate-limiting rules, and optionally an obscure route path) to protect the webhook route.

### Phase 4: CI/CD Wiring & Verification
- [x] **CD Trigger Job in GitHub Actions**: Add `.github/workflows/deploy.yml` triggered after `Build & Publish Images` succeeds on `main` (plus manual `workflow_dispatch`), sending the HMAC-signed POST to `/webhook/deploy`.
- [ ] **Dry Run & Verification**: Perform an end-to-end test on `main` to verify the automated update process and confirm zero disruption to active Matrix traffic.
