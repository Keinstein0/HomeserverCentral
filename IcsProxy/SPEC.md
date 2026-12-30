# Spec: Lightweight iCal Proxy Service (`IcsProxy`)

## 1. Overview
`ics-proxy` is a minimal, low-memory Go HTTP iCal proxy running in Docker on `HomeserverCentral`. It fetches upstream `.ics` feeds from **Trello** and **Schulnetz**, transforms and filters them into RFC 5545–compliant calendars, and serves three clean endpoints behind Caddy (`calendar.keinstein0.ch`, protected by HTTP Basic Auth) for **Apple Calendar** and **GNOME Calendar**.

---

## 2. Tech Stack & Runtime Footprint
- **Language:** Go `1.27` — compiled as a static binary (`CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w"`).
- **HTTP Server:** Go standard library `net/http`.
- **iCal Library:** `github.com/arran4/golang-ical`.
  - *Discovery result:* Schulnetz exports individual `VEVENT`s for every occurrence (`0` `RRULE` properties on `VEVENT`s; `RRULE` only appears inside `VTIMEZONE`). `rrule-go` is not required.
- **Metrics:** `github.com/prometheus/client_golang` (custom `ics_proxy_*` metrics + standard Go runtime and Linux process collectors).
- **Container Image:** Multi-stage `Dockerfile`:
  - Builder: `golang:1.27-alpine` (installs `ca-certificates` and `tzdata`).
  - Final: `FROM scratch` containing only `/icsproxy`, `/etc/ssl/certs/ca-certificates.crt`, and `/usr/share/zoneinfo`.
  - **Built-in Healthcheck:** Invoking `/icsproxy -healthcheck` performs a local HTTP `GET http://127.0.0.1:$PORT/health` and exits `0`/`1`, allowing Docker `healthcheck` to work inside `FROM scratch` without a shell or `wget`.

---

## 3. Upstream Feed Analysis & Transformation Rules

### 3.1 Trello (`TRELLO_ICS_URL`)
- **Upstream shape:**
  - `DTSTART` is exported in UTC (`YYYYMMDDTHHMMSSZ`).
  - Uses `DURATION:PT1H` and omits `DTEND`.
  - Contains `UID`, `SUMMARY`, `DESCRIPTION` (includes `Card URL`), and `DTSTAMP`.
- **Transformation (`GET /trello.ics`):**
  - Convert **every** `VEVENT` into a true all-day event (`VALUE=DATE`):
    1. Parse `DTSTART` (supporting UTC `Z`, `TZID=...`, floating local timestamps, and existing `VALUE=DATE`) and convert to the configured timezone (`TZ`).
    2. Set `DTSTART;VALUE=DATE:YYYYMMDD` using that local calendar date.
    3. Set `DTEND;VALUE=DATE:YYYYMMDD` to `DTSTART + 1 day`.
    4. **Strip `DURATION`** (RFC 5545 §3.6.1 forbids both `DTEND` and `DURATION` on the same `VEVENT`).
    5. Preserve `UID`, `SUMMARY`, `DESCRIPTION`, `URL`, `LOCATION`, and `DTSTAMP`.
  - Calendar metadata: `X-WR-CALNAME:Trello`, `NAME:Trello`, `X-WR-TIMEZONE:<TZ>`.

### 3.2 Schulnetz (`SCHULNETZ_ICS_URL`)
- **Upstream shape (Centerboard Wochenkalender):**
  - All `VEVENT`s are individual expanded occurrences (no `RRULE`).
  - No `CATEGORIES` or `STATUS` properties are populated.
  - Every `UID` follows the structured format:
    ```text
    <YYYYMMDD>et<ID>et<START>et<END>et<SUFFIX>@centerboard.ch
    ```
  - All-day entries use `DTSTART;VALUE=DATE:YYYYMMDD` + `DURATION:P<N>D` (no `DTEND`).
  - Timed entries use `DTSTART;TZID=Europe/Zurich:...` + `DTEND;TZID=Europe/Zurich:...`.
  - The raw `VCALENDAR` header includes `URL:https://...longurl=<secret>`; the proxy builds a clean `VCALENDAR` wrapper and **strips** the upstream `URL` property so secret feed tokens are never leaked to clients.
- **Classification rules:**

| Category | `UID` `<ID>` Pattern | `UID` `<SUFFIX>` | Date/Time Shape | Target Endpoint |
| :--- | :--- | :--- | :--- | :--- |
| Regular lessons | Purely numeric (`^\d+$`, e.g. `42253`) | Room / gym (e.g. `B415`, `Telli`) | Timed (`TZID=Europe/Zurich`) | `/schulnetz-lessons.ics` (today only) |
| Exams / tests | `P_<digits>` | `Pruefung` | Timed or `VALUE=DATE` + `DURATION` | `/schulnetz-events.ics` (full timeline) |
| Special events | `T_<digits>` | `Termin` | Timed or `VALUE=DATE` + `DURATION` | `/schulnetz-events.ics` (full timeline) |
| Vacations / special weeks | `T_frn_<digits>` | `Termin` | `VALUE=DATE` + `DURATION` | `/schulnetz-events.ics` (full timeline) |

- **Fallback rule (defensive):** If an upstream event does not match the Centerboard UID grammar, all-day (`VALUE=DATE`) events default to **events** (never dropped) and timed events default to **lessons**.
- **Output preservation:** Preserve `VTIMEZONE` (for timed events using `TZID`), `UID`, `SUMMARY`, `DESCRIPTION`, `LOCATION`, `DTSTAMP`, `DTSTART`, `DTEND`/`DURATION`, `PRIORITY`, and `CLASS`.
- **No cross-feed deduplication:** Trello cards appear as all-day events while Schulnetz exams appear at their scheduled times (or upstream format). Overlapping test reminders across the two calendars are intentional and require no cross-feed deduplication.

---

## 4. HTTP Endpoints

All `.ics` responses return `Content-Type: text/calendar; charset=utf-8` and valid RFC 5545 CRLF output.

| Endpoint | Exposure | Source | Filtering / Behavior | Calendar Name |
| :--- | :--- | :--- | :--- | :--- |
| `GET /trello.ics` | Public via Caddy (`basic_auth`) | `TRELLO_ICS_URL` | All cards converted to all-day `VALUE=DATE` in `TZ` (`DURATION` stripped) | `Trello` |
| `GET /schulnetz-lessons.ics` | Public via Caddy (`basic_auth`) | `SCHULNETZ_ICS_URL` | Regular lessons only, matching today (`YYYY-MM-DD` in `TZ`) | `Schulnetz (Today)` |
| `GET /schulnetz-events.ics` | Public via Caddy (`basic_auth`) | `SCHULNETZ_ICS_URL` | Non-lesson events (`P_*`, `T_*`, `T_frn_*`) across the full timeline | `Schulnetz (Events)` |
| `GET /health` & `GET /healthz` | Internal only | — | Returns `200 OK` (`ok`) for container healthchecks | — |
| `GET /metrics` | Internal only (`caddy:9100`) | — | Prometheus metrics exposition | — |

---

## 5. Ingress & Authentication (`calendar.keinstein0.ch`)
- Calendar subscription clients (**Apple Calendar** and **GNOME Calendar**) do not support interactive cookie login (`matrix_gate`), but both natively support **HTTP Basic Auth over HTTPS** (storing credentials in Apple Keychain / GNOME Keyring).
- Caddy serves `{$CALENDAR_SITE:calendar.keinstein0.ch}` with:
  - TLS 1.3 + security headers (`Strict-Transport-Security`, `X-Content-Type-Options: nosniff`, `-Server`).
  - `basic_auth` verifying against `CALENDAR_BASIC_AUTH_USER` and bcrypt hash `CALENDAR_BASIC_AUTH_HASH` (generated via `docker run --rm caddy:2.11 caddy hash-password --plaintext '...'` and stored in gitignored `.env`, never plaintext).
  - Strict route allowlist proxying **only** `/trello.ics`, `/schulnetz-lessons.ics`, and `/schulnetz-events.ics` to `ics-proxy:8080`; all other paths return `404`.
  - `/health`, `/healthz`, and `/metrics` are never reachable on `calendar.keinstein0.ch`.

---

## 6. Caching & Reliability
- Thread-safe per-feed in-memory cache with configurable TTL (`CACHE_TTL`, default `10m`) so frequent refreshes from phone + laptop do not hammer Trello or Schulnetz.
- Concurrent cache misses for the same upstream feed are coalesced so only one upstream HTTP request runs at a time.
- Upstream HTTP client uses a `10s` timeout.
- **Stale-on-error fallback:** If an upstream refresh fails and a stale cache entry exists, log the error and serve the stale payload. Return `502 Bad Gateway` only when no cached payload exists.

---

## 7. Prometheus Observability
Scraped via Caddy's internal-only `:9100/metrics/ics-proxy` listener (`job_name: "ics-proxy"` in `Prometheus/prometheus.yml`):
- Standard Go runtime (`go_*`) and Linux process (`process_*`) collectors via `prometheus/client_golang`.
- Custom `ics_proxy_*` metrics:
  - `ics_proxy_http_requests_total{endpoint, status}` (Counter)
  - `ics_proxy_http_request_duration_seconds{endpoint}` (Histogram)
  - `ics_proxy_upstream_fetches_total{feed, result}` (`ok` | `error`, Counter)
  - `ics_proxy_upstream_fetch_duration_seconds{feed}` (Histogram)
  - `ics_proxy_upstream_last_success_timestamp_seconds{feed}` (Gauge)
  - `ics_proxy_cache_lookups_total{feed, state}` (`fresh` | `stale` | `miss`, Counter)
  - `ics_proxy_events_served{endpoint}` (Gauge)
  - `ics_proxy_feed_configured{feed}` (Gauge, `1`/`0`)

---

## 8. Configuration (Environment Variables)

All sensitive values are supplied via `.env` (gitignored); dummy defaults live in `.env.example` and `.env.test`.

| Variable | Service | Required | Default | Description |
| :--- | :--- | :--- | :--- | :--- |
| `TRELLO_ICS_URL` | `ics-proxy` | Yes | — | Upstream Trello `.ics` feed URL |
| `SCHULNETZ_ICS_URL` | `ics-proxy` | Yes | — | Upstream Schulnetz `.ics` feed URL |
| `TZ` | `ics-proxy` | No | `Europe/Zurich` | Timezone for "today" and all-day date boundaries |
| `PORT` | `ics-proxy` | No | `8080` | Internal HTTP listen port |
| `CACHE_TTL` | `ics-proxy` | No | `10m` | Upstream fetch cache TTL |
| `CALENDAR_SITE` | `caddy` | No | `calendar.keinstein0.ch` | Caddy site label (set to `http://calendar.keinstein0.ch` in dev/test) |
| `CALENDAR_BASIC_AUTH_USER` | `caddy` | Yes (prod) | — | HTTP Basic Auth username for `calendar.keinstein0.ch` |
| `CALENDAR_BASIC_AUTH_HASH` | `caddy` | Yes (prod) | — | Bcrypt password hash (`caddy hash-password`), single-quoted in `.env` |

---

## 9. Verification & CI/CD Integration
1. **Lint & Static Analysis:** `IcsProxy/.golangci.yml` integrated into `scripts/ci.sh` and `.github/workflows/ci.yml`.
2. **Unit Tests (`go test -v -race ./...`):**
   - Config validation and cache TTL, concurrent coalescing, and stale-on-error fallback.
   - Trello UTC/TZID/floating-to-all-day conversion (midnight boundary + DST transitions + `DURATION` stripping).
   - Schulnetz lesson vs. exam/event/vacation classification using anonymized real fixtures + "today only" filtering + secret `URL:` header stripping.
   - HTTP handler status codes, `Content-Type`, and Prometheus `/metrics` exposition.
3. **Offline Integration Tests (`tests/integration/test_ics_proxy.py`):**
   - Mock Trello & Schulnetz `.ics` fixtures served in-network so `bash scripts/ci.sh` runs with zero internet access.
   - Verifies Caddy Basic Auth (`401` unauthenticated, `200` authenticated, `404` on `/metrics` & `/health`), valid `.ics` payloads, container healthcheck, and Prometheus scrape via `caddy:9100/metrics/ics-proxy`.
4. **CD Image Publishing:** `.github/workflows/build.yml` publishes `ghcr.io/keinstein0/ics-proxy:latest` and `:<sha>`.
