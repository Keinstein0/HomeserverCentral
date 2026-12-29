# mock-tuwunel

A tiny, dependency-free mock of a Matrix (Tuwunel/Synapse-compatible) homeserver,
activated under the `dev` and `test` compose profiles. It lets integration tests
run without the production Tuwunel instance or custom DNS overrides.

## Why it exists

The services in HomeserverCentral (`matrix-auth-gateway` and `matrix-adapter`)
talk to a Matrix homeserver at `HOMESERVER_URL` (default `http://tuwunel:8008`).
Under the `dev`/`test` profiles, `tuwunel-mock` registers the Docker network
alias `tuwunel` on `homeserver_internal`, so that exact URL resolves to the mock
without changing any service configuration.

## What it implements

Built with the Python standard library only (`http.server`) — no Flask, no
external packages — so the image is tiny and deterministic.

### Matrix Client-Server API

| Endpoint | Method | Caller & Behaviour |
|---|---|---|
| `/_matrix/client/versions` | GET | `200 {"versions":["v1.0","v1.1"]}`, or `500` when failure mode is enabled (drives `AuthService` `/metrics/tuwunel` health probe). |
| `/_matrix/client/v3/login` | POST | `200` with `access_token` + `user_id` for known users; `403 M_FORBIDDEN` otherwise (`AuthService` login). |
| `/_matrix/client/v3/directory/room/<alias>` | GET | `200 {"room_id":...}` for known aliases; `404` otherwise (`AuthService` / `MatrixAdapter` alias lookup). |
| `/_matrix/client/v3/rooms/<room_id>/joined_members` | GET | `200 {"joined":{...}}` for known rooms (`AuthService` membership check). |
| `/_matrix/client/v3/rooms/<room_id>/state/m.room.power_levels` | GET | `200` power-level event for known rooms (`AuthService` power-level lookup). |
| `/_matrix/client/v3/account/whoami` | GET | `200 {"user_id":"@adapter-bot:keinstein0.ch"}` (`MatrixAdapter` startup/DM lookup). |
| `/_matrix/client/v3/user/<user_id>/account_data/m.direct` | GET / PUT | Reads/persists in-memory `m.direct` DM room mapping (`MatrixAdapter`). |
| `/_matrix/client/v3/createRoom` | POST | Creates an in-memory DM room (`!dm<N>:keinstein0.ch`) (`MatrixAdapter`). |
| `/_matrix/client/v3/rooms/<room_id>/send/m.room.message/<txn_id>` | PUT | Records sent messages in memory. When `!admin server backup-database` is sent to `!admins:keinstein0.ch`, appends a simulated `@tuwunel:keinstein0.ch` reply event (`Database backup created successfully`, or an error reply under failure mode). |
| `/_matrix/client/v3/sync` | GET | Returns `next_batch` and timeline events since the given batch token (`MatrixAdapter` admin reply polling). |
| `/`, `/healthz` | GET | `200` self-reachability probe. |
| `/metrics` (and anything else) | * | `404 M_UNRECOGNIZED` (real Tuwunel has no native `/metrics` endpoint). |

### Test-only Admin Controls (`/__admin/*`)

| Endpoint | Method | Behaviour |
|---|---|---|
| `/__admin/fail` | POST | Enables simulated failure mode (`/_matrix/client/versions` returns `500`; admin backup replies with an error). |
| `/__admin/recover` | POST | Disables simulated failure mode. |
| `/__admin/fail_mode` | GET | Returns `{"failure_mode": true|false}`. |
| `/__admin/messages` | GET | Returns all messages sent via `/send/m.room.message` (`{"messages": [...]}`). |
| `/__admin/stats` | GET | Returns per-endpoint request counters. |
| `/__admin/reset_stats` | POST | Resets request counters to `0`. |

## Test fixtures (hard-coded)

**Users** (`username`/`password` → canonical `user_id`):

| username | password | user_id | member of `status-viewers`? |
|---|---|---|---|
| `alice` | `password` | `@alice:keinstein0.ch` | ✅ yes (power 50) |
| `bob`   | `password` | `@bob:keinstein0.ch`   | ❌ no |

**Rooms**:

| alias | room_id | joined members |
|---|---|---|
| `#status-viewers:keinstein0.ch` | `!statusroom:keinstein0.ch` | `@alice:keinstein0.ch` (power 50), `@admin:keinstein0.ch` (power 100) |
| `#admins:keinstein0.ch` | `!admins:keinstein0.ch` | `@adapter-bot:keinstein0.ch`, `@tuwunel:keinstein0.ch` |

## Scenarios this enables

- **INT-AUT-02** — valid login flow (`alice` → signed cookie).
- **INT-AUT-03** — invalid credentials (`403 M_FORBIDDEN` → `/login.html?error=invalid_credentials`).
- **INT-AUT-04** — unauthorized member (`bob` logs in OK, not in `status-viewers` → `403.html`).
- **INT-PRM-06** — Tuwunel health probe (`/metrics` returns `404`; `/metrics/tuwunel` toggles `tuwunel_up` between `1` and `0` via `/__admin/fail` & `/__admin/recover`).
- **INT-ADP-01** — NATS `notify` → `MatrixAdapter` creates/reuses DM room and delivers message (verified via `/__admin/messages`).
- **INT-ADP-02** & **INT-BKP-02** — `backup.tuwunel.requested` → `!admin server backup-database` in `!admins:keinstein0.ch` → `/sync` confirmation → `backup.tuwunel.snapshot_ready` → `restic` backup & completion DM.

## Running

Started automatically by Docker Compose under the `test` (or `dev`) profile:

```bash
docker compose --profile test --env-file .env.test up -d --build
```

It can also be run directly for local debugging:

```bash
cd tests/mock-tuwunel
python3 mock.py          # listens on 0.0.0.0:8008
```
