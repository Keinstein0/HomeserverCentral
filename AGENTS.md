# Agent Collaboration & Project Rules

This file defines how AI coding agents collaborate in this repository. Follow these rules in every session.

---

## 1. Collaboration Workflow (Strict Gate)

Follow this loop for every non-trivial request. **Do not edit, create, or delete project files until Step 4.**

1. **Reason & Structure First (Read-Only):**
   When I share rough paragraphs, brain-dumps, or architecture ideas, clean up and structure my thoughts, summarize the problem, challenge weak spots, and discuss trade-offs — without modifying any files.
2. **Plan & Clarify:**
   Propose a concise plan or sketch. If anything is ambiguous, has multiple reasonable options, or touches high-risk/shared interfaces, **ask clarifying questions first** instead of guessing.
3. **Wait for Explicit Approval:**
   Do not make code, config, or documentation edits until we have aligned on decisions and I give an explicit green light (e.g., *"ok proceed with that as we specified"*, *"ok go"*, *"continue"*).
   - *Exceptions:* Purely read-only exploration/audits, and logging newly spotted debt into Section 4 below (see Section 2).
4. **Execute in Commit-Sized Batches:**
   Package changes into logical, reviewable workloads (e.g., *"remove X"*, *"update comments"*, *"update docs"*) rather than one giant diff or one commit per line. After each batch:
   - Run relevant linters, syntax checks, or unit tests.
   - Briefly summarize what changed and what comes next.
   - **Pause and end the turn** so I can review and commit before continuing.

---

## 2. Debt & Stale-Doc Radar

While reading code, configs, or docs, actively watch for:
- Outdated or untrustworthy documentation that contradicts the actual code
- Chaotic interactions, tight coupling, or fragile workarounds between services/containers
- Unclean placeholders, dead config, or unused code

**Behavior when spotted:**
- **Never derail** the current task to fix unrelated debt immediately.
- **Notify** me briefly in chat (e.g., `Debt spotted: ...`).
- **Log it directly** as a concise dated checkbox item in **Section 4** below (allowed even during fast/read-only sessions so I can approve the log entry in the editor and keep a clean trail for later cleanup passes).
- **Do not blindly trust** any file listed under Section 4 — verify against the actual code first.
- Clear resolved items from Section 4 when we run a cleanup pass.

---

## 3. Project Context & Guardrails (`HomeserverCentral`)

- **Architecture Style:** Lite spec-driven development — keep markdown specs short, accurate, and anchored to automated tests.
- **Canonical Sources of Truth (avoid duplicating tables unnecessarily):**
  - `ARCHITECTURE.md` — container/network topology, endpoints, NATS JetStream contracts, Prometheus scrape matrix
  - `.env.example` — complete environment variable template
  - `TESTING.md` — unit test scopes and integration scenario matrix (`INT-*`)
  - `CONTINUOUS_DEPLOYMENT.md` — GHCR image publishing, webhook deploy flow, and CD roadmap
- **Protected / High-Risk Areas:**
  - `docker-compose.prod.yml` — runs on the live deployment server. Edit with extreme care: do not change active service definitions, networks, or env keys (even unused ones that would trigger container recreation like `caddy`) unless explicitly discussed and 100% certain.
  - `Homepage/` (including `Homepage/.git`) — has an active separate branch inside the frontend directory. Do not modify frontend files unless explicitly requested.
  - `Caddy/Caddyfile` routes `status.keinstein0.ch`, `status-viewers`, and `/api/status/*` — external DNS, Matrix room, and test dependencies rely on these names even though the backend is Prometheus.
  - `LB/` — school/module hand-in documentation (`M234`, `M321`). Keep strictly separate from operational repository docs.
- **Verification Commands:**
  - Full local CI (lint + unit + integration): `bash scripts/ci.sh`
  - Auth Service: `cd AuthService && flake8 app.py tests/ && black --check app.py tests/ && pytest -v tests/`
  - Matrix Adapter: `cd MatrixAdapter && go test -v -race ./...`
  - Backup Worker: `cd BackupWorker && go test -v -race ./...`

---

## 4. Cleanup & Tech Debt Register

*(Living register of known drift, workarounds, and cleanup items. Treat listed docs as potentially stale and clear entries once resolved.)*

### Stale / Untrustworthy Docs
- [ ] `ARCHITECTURE.md` — predates commit `5c78f2e` adding standard Go runtime & Linux process metrics (`prometheus/client_golang`) to `MatrixAdapter` and `BackupWorker` (2026-12-15)
- [ ] `LB/M234/documentation.md` & `LB/M234/documentation.odt` — historical module snapshot describing the retired `status-api` / `INT-STA-*`; not a source of truth for the current stack (2026-12-15)

### Chaotic Interactions / Workarounds
- [ ] `Caddy/Caddyfile` & `tests/integration/` — Prometheus is still exposed under `status.keinstein0.ch` and `/api/status/*` (gated by `status-viewers`) due to existing external/test dependencies (2026-12-15)
- [ ] `Homepage/.git` — nested git repository inside `Homepage/` for parallel frontend work; avoid broad git/file sweeps touching `Homepage/` (2026-12-15)
- [ ] `docker-compose.prod.yml` (`caddy.environment`) — still contains unused `CADDY_INGRESS_IP`, intentionally left untouched to avoid recreating the live `caddy` container; remove during the next planned Caddy maintenance window (2026-12-15)

### Placeholders / Dead Code / Hygiene
- [ ] `CONTINUOUS_DEPLOYMENT.md` §5 — pending CD hardening: GitHub OIDC attestation upgrade, Caddy GitHub IP-range filtering & rate limiting on `/webhook/deploy`, and end-to-end deploy dry run (2026-12-15)
