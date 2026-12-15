# AuthService — Matrix Auth Gateway

## What it is
A minimal Flask-based authentication gateway that replaces `oauth2-proxy` for a homeserver deployed via Caddy. It authenticates users directly against a Matrix/Tuwunel homeserver, enforces room-based access control using a plain, unprivileged bot account via `/verify` (for Caddy's `forward_auth`), and exposes Prometheus metrics including an active health probe for Tuwunel.

**No admin tokens, no OIDC, no matrix-user-verification-service.** The bot only ever sees membership of rooms it has been invited into and joined — it cannot read or affect anything else on the server.

## What it does

### Core routes
| Endpoint | Method | Purpose |
|---|---|---|
| `/login` | POST | Validates credentials against Tuwunel (`/_matrix/client/v3/login`), creates a server-side session keyed by a random ID, sets a signed `HttpOnly; Secure; SameSite=Lax` cookie (`matrix_auth_session`), then 302-redirects back to `redirect`. The login form itself is a static page served by the `homepage` container behind Caddy — this endpoint is a headless API/redirect target only. |
| `/verify?room=X` | GET | Called by Caddy on every request to a protected path. Validates the session cookie, then (with short-lived caching) asks the bot account to list room `X`'s joined members and checks whether the session's user is in it. Returns `200` + `X-Auth-User` / `X-Auth-Power-Level` headers if authorized, or `401`/`403` otherwise. If called without a `room` arg, being logged in at all is sufficient. |
| `/logout` | GET | Removes the server-side session, expires the cookie, and redirects to `/login.html`. |
| `/healthz` | GET | Container liveness endpoint (`200 ok`). |
| `/metrics` | GET | Prometheus Flask HTTP request/latency metrics via `prometheus-flask-exporter` (scraped through Caddy `:9100/metrics/auth`). |
| `/metrics/tuwunel` | GET | Active health probe against `GET {HOMESERVER_URL}/_matrix/client/versions` (since Tuwunel has no native `/metrics`), exporting `tuwunel_up` (`1`/`0`) and `tuwunel_probe_duration_seconds` (scraped through Caddy `:9100/metrics/tuwunel`). |

### How it works
1. **Login:** User submits credentials via the static `/login.html` (served by `homepage` behind Caddy) → `POST /login` → `matrix_login()` hits `/_matrix/client/v3/login` → session stored in memory → signed cookie set (scoped to `COOKIE_DOMAIN`).
2. **Verify:** Caddy calls `GET /verify?room=status-viewers` → cookie validated via `itsdangerous` → room alias resolved via `/_matrix/client/v3/directory/room/{alias}` (cached indefinitely) → membership checked via `/_matrix/client/v3/rooms/{room_id}/joined_members` and power level via `/state/m.room.power_levels` (cached for `MEMBERSHIP_CACHE_TTL` seconds, default `60`) → returns `200`, `401`, or `403`.
3. **Logout:** Cookie validated, session removed from the in-memory store, cookie deleted.
4. **Tuwunel Probe:** On every Prometheus scrape of `/metrics/tuwunel`, the gateway probes `/_matrix/client/versions` with a 5 s timeout and returns `tuwunel_up` and `tuwunel_probe_duration_seconds` in Prometheus text format.

### Key details
- **In-memory session store + membership cache** (fine for a single-instance homelab; lost on restart — users just log in again). Swap to Redis for multi-replica deployments.
- **Alias cache** resolves room aliases (`#room:domain` → `!roomid:domain`) indefinitely since aliases rarely change.
- **Dependencies:** `flask==3.0.3`, `requests==2.32.3`, `itsdangerous==2.2.0`, `gunicorn==22.0.0`, `prometheus-flask-exporter==0.23.1`.
- **Docker:** `python:3.12-slim`, gunicorn on port `5000` (`-w 1 --threads 4`).
- **Required env vars:** `BOT_ACCESS_TOKEN`, `GATEWAY_SECRET_KEY`.
- **Optional env vars:** `HOMESERVER_URL` (default `http://tuwunel:8008`), `MATRIX_SERVER_NAME`, `COOKIE_DOMAIN` (default `.keinstein0.ch`), `SESSION_MAX_AGE` (default 7 days), `MEMBERSHIP_CACHE_TTL` (default `60` s).

## Why it exists
To gate Matrix-hosted web content (such as Prometheus on `status.keinstein0.ch`) behind Matrix room-membership checks without running a full OAuth2 proxy, avoiding the complexity of OIDC client registration and admin-token delegation — while reusing its existing Tuwunel connection to provide Prometheus liveness metrics for Tuwunel.
