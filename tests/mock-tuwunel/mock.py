#!/usr/bin/env python3
"""
mock-tuwunel
------------
A tiny, deterministic, in-memory mock of a Matrix (Synapse-compatible)
homeserver, used by the HomeserverCentral test/dev profile so that unit
and integration tests never need the production tuwunel instance or
custom DNS.

It speaks just enough of the Matrix Client-Server API to satisfy the two
real callers in this project:

  - AuthService/app.py
        POST /_matrix/client/v3/login
        GET  /_matrix/client/v3/directory/room/<alias>
        GET  /_matrix/client/v3/rooms/<room_id>/joined_members
        GET  /_matrix/client/v3/rooms/<room_id>/state/m.room.power_levels
        GET  /_matrix/client/versions (for /metrics/tuwunel health probe)
  - MatrixAdapter
        GET  /_matrix/client/v3/account/whoami
        GET  /_matrix/client/v3/user/<user_id>/account_data/m.direct
        PUT  /_matrix/client/v3/user/<user_id>/account_data/m.direct
        POST /_matrix/client/v3/createRoom
        PUT  /_matrix/client/v3/rooms/<room_id>/send/m.room.message/<txn_id>
        GET  /_matrix/client/v3/sync

No state is persisted; everything is hard-coded so test runs are fully
reproducible. Listens on 0.0.0.0:8008 (the same port the real tuwunel
uses, so HOMESERVER_URL=http://tuwunel:8008 is honoured unchanged).

Test fixtures
-------------
Users (username/password -> canonical user_id):
    alice / password -> @alice:keinstein0.ch   (MEMBER of status-viewers)
    bob   / password -> @bob:keinstein0.ch     (NOT a member)

Rooms:
    #status-viewers:keinstein0.ch  ->  !statusroom:keinstein0.ch
    joined members:  @alice:keinstein0.ch (power 50),
                     @admin:keinstein0.ch  (power 100)
    #admins:keinstein0.ch          ->  !admins:keinstein0.ch
    joined members:  @adapter-bot:keinstein0.ch, @tuwunel:keinstein0.ch

Scenarios enabled:
    - INT-AUT-02: valid login (alice) -> 302 + signed cookie.
    - INT-AUT-03: invalid credentials -> 403 M_FORBIDDEN -> login error.
    - INT-AUT-04: bob logs in but is NOT in status-viewers -> 403.
    - INT-PRM-06: GET /_matrix/client/versions -> 200 (or 500 under failure mode).
    - INT-ADP-01/02 & INT-BKP-02: Matrix DM delivery & admin backup command sync.
"""

import json
import logging
import os
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse, unquote
try:
    from zoneinfo import ZoneInfo
except ImportError:  # pragma: no cover
    ZoneInfo = None

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
log = logging.getLogger("mock-tuwunel")

PORT = int(os.environ.get("PORT", "8008"))
SERVER_NAME = "keinstein0.ch"

# --------------------------------------------------------------------------
# Deterministic test fixtures
# --------------------------------------------------------------------------

# username -> (password, canonical user_id). Both users authenticate
# successfully; only alice is a member of the gated status-viewers room.
USERS = {
    "alice": ("password", "@alice:keinstein0.ch"),
    "bob":   ("password", "@bob:keinstein0.ch"),
}

# room alias -> room_id
ROOM_ALIASES = {
    "#status-viewers:keinstein0.ch": "!statusroom:keinstein0.ch",
    "#admins:keinstein0.ch": "!admins:keinstein0.ch",
}

# room_id -> { joined, power_levels }
ROOMS = {
    "!statusroom:keinstein0.ch": {
        "joined": {
            "@alice:keinstein0.ch": {"display_name": "alice"},
            "@admin:keinstein0.ch": {"display_name": "admin"},
        },
        "power_levels": {
            "users_default": 0,
            "users": {
                "@alice:keinstein0.ch": 50,
                "@admin:keinstein0.ch": 100,
            },
        },
    },
    "!admins:keinstein0.ch": {
        "joined": {
            "@adapter-bot:keinstein0.ch": {"display_name": "adapter-bot"},
            "@tuwunel:keinstein0.ch": {"display_name": "tuwunel"},
        },
        "power_levels": {"users_default": 100, "users": {}},
    },
}

# --------------------------------------------------------------------------
# Test-only admin controls (not part of the Matrix API)
# --------------------------------------------------------------------------
# These let integration tests simulate downstream failure (INT-PRM-06) and
# inspect sent Matrix messages (INT-ADP-01/02, INT-BKP-02). They are
# reached via /__admin/* on port 8008.

import threading

# When True, /_matrix/client/versions returns 500 (simulates a down
# homeserver) and admin backup replies simulate an error.
FAILURE_MODE = False
# Counts how many times each endpoint family was hit (exposed via /__admin/stats).
REQUEST_COUNTS = {
    "versions": 0,
    "login": 0,
    "directory": 0,
    "joined_members": 0,
    "power_levels": 0,
    "ics_trello": 0,
    "ics_schulnetz": 0,
}
_state_lock = threading.Lock()

# In-memory state for MatrixAdapter DM/messaging + /sync integration tests.
DIRECT_ACCOUNT_DATA = {}
SENT_MESSAGES = []
TIMELINE_EVENTS = []
_next_room_seq = 1
_next_event_seq = 1

# --------------------------------------------------------------------------
# Response helpers
# --------------------------------------------------------------------------

def send_json(handler, status, payload):
    body = json.dumps(payload).encode("utf-8")
    handler.send_response(status)
    handler.send_header("Content-Type", "application/json")
    handler.send_header("Content-Length", str(len(body)))
    handler.send_header("Access-Control-Allow-Origin", "*")
    handler.end_headers()
    handler.wfile.write(body)


def send_error_json(handler, status, errcode, error):
    send_json(handler, status, {"errcode": errcode, "error": error})


def send_ics(handler, payload):
    body = payload.encode("utf-8")
    handler.send_response(200)
    handler.send_header("Content-Type", "text/calendar; charset=utf-8")
    handler.send_header("Content-Length", str(len(body)))
    handler.end_headers()
    handler.wfile.write(body)


def _zurich_today():
    if ZoneInfo is not None:
        try:
            return datetime.now(ZoneInfo("Europe/Zurich")).date()
        except Exception:
            pass
    return datetime.now(timezone(timedelta(hours=1))).date()


def build_mock_trello_ics():
    return (
        "BEGIN:VCALENDAR\r\n"
        "VERSION:2.0\r\n"
        "PRODID:-//Mock//Trello//EN\r\n"
        "X-WR-CALNAME:Mock Trello\r\n"
        "BEGIN:VEVENT\r\n"
        "UID:mock-trello-midnight@trello.com\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        "DTSTART:20270105T233000Z\r\n"
        "DURATION:PT1H\r\n"
        "SUMMARY:Midnight Crossing Task [ToDo]\r\n"
        "DESCRIPTION:Card URL: https://trello.com/c/mock1\r\n"
        "END:VEVENT\r\n"
        "BEGIN:VEVENT\r\n"
        "UID:mock-trello-midday@trello.com\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        "DTSTART:20270108T110000Z\r\n"
        "DURATION:PT1H\r\n"
        "SUMMARY:Midday Homework [ToDo]\r\n"
        "DESCRIPTION:Card URL: https://trello.com/c/mock2\r\n"
        "END:VEVENT\r\n"
        "END:VCALENDAR\r\n"
    )


def build_mock_schulnetz_ics():
    today = _zurich_today()
    tomorrow = today + timedelta(days=1)
    t_ymd = today.strftime("%Y%m%d")
    tm_ymd = tomorrow.strftime("%Y%m%d")

    return (
        "BEGIN:VCALENDAR\r\n"
        "VERSION:2.0\r\n"
        "METHOD:PUBLISH\r\n"
        "PRODID:-//Centerboard Wochenkalender//DE\r\n"
        "X-WR-CALNAME:mock-school\r\n"
        "URL:https://schulnetz.example/cindex.php?longurl=MOCK_SECRET_TOKEN&nocache=1\r\n"
        "BEGIN:VTIMEZONE\r\n"
        "TZID:Europe/Zurich\r\n"
        "BEGIN:STANDARD\r\n"
        "TZOFFSETFROM:+0200\r\n"
        "TZOFFSETTO:+0100\r\n"
        "TZNAME:CET\r\n"
        "DTSTART:19961027T030000\r\n"
        "END:STANDARD\r\n"
        "END:VTIMEZONE\r\n"
        # Regular lesson today
        "BEGIN:VEVENT\r\n"
        f"UID:{t_ymd}et42253et07:30et08:15etB415@centerboard.ch\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        f"DTSTART;TZID=Europe/Zurich:{t_ymd}T073000\r\n"
        f"DTEND;TZID=Europe/Zurich:{t_ymd}T081500\r\n"
        "LOCATION:B415\r\n"
        "SUMMARY:INF_TODAY_LESSON\r\n"
        "DESCRIPTION:\r\n"
        "PRIORITY:1\r\n"
        "CLASS:PUBLIC\r\n"
        "END:VEVENT\r\n"
        # Regular lesson tomorrow (excluded from /schulnetz-lessons.ics)
        "BEGIN:VEVENT\r\n"
        f"UID:{tm_ymd}et42241et08:20et09:05et211@centerboard.ch\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        f"DTSTART;TZID=Europe/Zurich:{tm_ymd}T082000\r\n"
        f"DTEND;TZID=Europe/Zurich:{tm_ymd}T090500\r\n"
        "LOCATION:211\r\n"
        "SUMMARY:MAT_TOMORROW_LESSON\r\n"
        "DESCRIPTION:\r\n"
        "PRIORITY:1\r\n"
        "CLASS:PUBLIC\r\n"
        "END:VEVENT\r\n"
        # Timed exam today (goes to /schulnetz-events.ics, NOT lessons)
        "BEGIN:VEVENT\r\n"
        f"UID:{t_ymd}etP_64202et11:25et12:10etPruefung@centerboard.ch\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        f"DTSTART;TZID=Europe/Zurich:{t_ymd}T112500\r\n"
        f"DTEND;TZID=Europe/Zurich:{t_ymd}T121000\r\n"
        "LOCATION:\r\n"
        "SUMMARY:FRA_MOCK_EXAM\r\n"
        "DESCRIPTION:\r\n"
        "PRIORITY:1\r\n"
        "CLASS:PUBLIC\r\n"
        "END:VEVENT\r\n"
        # Special event (T_)
        "BEGIN:VEVENT\r\n"
        "UID:20270217etT_22394et18:00:00et21:00:00etTermin@centerboard.ch\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        "DTSTART;TZID=Europe/Zurich:20270217T180000\r\n"
        "DTEND;TZID=Europe/Zurich:20270217T210000\r\n"
        "LOCATION:\r\n"
        "SUMMARY:MOCK_SPECIAL_EVENT\r\n"
        "DESCRIPTION:\r\n"
        "PRIORITY:1\r\n"
        "CLASS:PUBLIC\r\n"
        "END:VEVENT\r\n"
        # Vacation (T_frn_)
        "BEGIN:VEVENT\r\n"
        "UID:20261221etT_frn_48etetetTermin@centerboard.ch\r\n"
        "DTSTAMP:20261230T120000Z\r\n"
        "DTSTART;VALUE=DATE:20261221\r\n"
        "DURATION:P12D\r\n"
        "LOCATION:\r\n"
        "SUMMARY:MOCK_WINTER_VACATION\r\n"
        "DESCRIPTION:\r\n"
        "PRIORITY:1\r\n"
        "CLASS:PUBLIC\r\n"
        "END:VEVENT\r\n"
        "END:VCALENDAR\r\n"
    )


# --------------------------------------------------------------------------
# Request handler
# --------------------------------------------------------------------------

class MockHandler(BaseHTTPRequestHandler):
    server_version = "mock-tuwunel/1.0"

    def _read_body(self):
        length = int(self.headers.get("Content-Length", 0) or 0)
        if length == 0:
            return {}
        raw = self.rfile.read(length)
        try:
            return json.loads(raw)
        except json.JSONDecodeError:
            return {}

    def do_OPTIONS(self):
        self.send_response(204)
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Content-Type, Authorization")
        self.end_headers()

    def do_GET(self):
        path = unquote(urlparse(self.path).path)
        log.info("GET %s", path)

        # Note: real Tuwunel does NOT expose a /metrics endpoint (returns 404);
        # Prometheus monitors Tuwunel via matrix-auth-gateway's /metrics/tuwunel
        # probe against /_matrix/client/versions.

        # --- Admin: stats / fail_mode / sent messages (GET) ------------
        if path == "/__admin/stats":
            with _state_lock:
                send_json(self, 200, dict(REQUEST_COUNTS))
            return
        if path == "/__admin/fail_mode":
            with _state_lock:
                send_json(self, 200, {"failure_mode": FAILURE_MODE})
            return
        if path == "/__admin/messages":
            with _state_lock:
                send_json(self, 200, {"messages": list(SENT_MESSAGES)})
            return

        # --- MatrixAdapter: whoami + m.direct + /sync ------------------
        if path == "/_matrix/client/v3/account/whoami":
            send_json(self, 200, {"user_id": f"@adapter-bot:{SERVER_NAME}"})
            return
        if path == "/_matrix/client/v3/sync":
            qs = parse_qs(urlparse(self.path).query)
            since_raw = qs.get("since", [""])[0]
            try:
                since_seq = int(since_raw) if since_raw else None
            except ValueError:
                since_seq = 0
            with _state_lock:
                next_batch = str(len(TIMELINE_EVENTS))
                join_rooms = {}
                if since_seq is not None:
                    for item in TIMELINE_EVENTS[since_seq:]:
                        rid = item["room_id"]
                        join_rooms.setdefault(rid, {"timeline": {"events": []}})
                        join_rooms[rid]["timeline"]["events"].append(item["event"])
            send_json(self, 200, {"next_batch": next_batch, "rooms": {"join": join_rooms}})
            return
        if path.startswith("/_matrix/client/v3/user/") and path.endswith("/account_data/m.direct"):
            with _state_lock:
                if not DIRECT_ACCOUNT_DATA:
                    send_error_json(self, 404, "M_NOT_FOUND", "Account data not found")
                    return
                send_json(self, 200, dict(DIRECT_ACCOUNT_DATA))
            return

        # --- Health probe (AuthService /metrics/tuwunel) ---------------
        if path == "/_matrix/client/versions":
            with _state_lock:
                REQUEST_COUNTS["versions"] += 1
                fail = FAILURE_MODE
            if fail:
                send_error_json(self, 500, "M_UNKNOWN", "Simulated downstream failure")
                return
            send_json(self, 200, {"versions": ["v1.0", "v1.1"]})
            return

        # --- Mock iCal feeds for IcsProxy integration tests ------------
        if path == "/__mock_ics/trello.ics":
            with _state_lock:
                REQUEST_COUNTS["ics_trello"] += 1
                fail = FAILURE_MODE
            if fail:
                send_error_json(self, 500, "M_UNKNOWN", "Simulated Trello ICS failure")
                return
            send_ics(self, build_mock_trello_ics())
            return
        if path == "/__mock_ics/schulnetz.ics":
            with _state_lock:
                REQUEST_COUNTS["ics_schulnetz"] += 1
                fail = FAILURE_MODE
            if fail:
                send_error_json(self, 500, "M_UNKNOWN", "Simulated Schulnetz ICS failure")
                return
            send_ics(self, build_mock_schulnetz_ics())
            return

        # --- Self reachability probe -----------------------------------
        if path == "/" or path == "/healthz":
            send_json(self, 200, {"server": "mock-tuwunel", "status": "ok"})
            return

        # --- Room alias resolution (AuthService.resolve_room_id) -------
        prefix = "/_matrix/client/v3/directory/room/"
        if path.startswith(prefix):
            with _state_lock:
                REQUEST_COUNTS["directory"] += 1
            alias = path[len(prefix):]
            room_id = ROOM_ALIASES.get(alias)
            if room_id:
                send_json(self, 200, {"room_id": room_id})
            else:
                send_error_json(self, 404, "M_NOT_FOUND", f"Unknown room alias: {alias}")
            return

        # --- Room endpoints (joined_members, power_levels) --------------
        prefix = "/_matrix/client/v3/rooms/"
        if path.startswith(prefix):
            rest = path[len(prefix):]
            if rest.endswith("/joined_members"):
                with _state_lock:
                    REQUEST_COUNTS["joined_members"] += 1
                room_id = rest[: -len("/joined_members")]
                room = ROOMS.get(room_id)
                if room is not None:
                    send_json(self, 200, {"joined": room["joined"]})
                else:
                    send_error_json(self, 404, "M_NOT_FOUND", "Unknown room")
                return
            if rest.endswith("/state/m.room.power_levels"):
                with _state_lock:
                    REQUEST_COUNTS["power_levels"] += 1
                room_id = rest[: -len("/state/m.room.power_levels")]
                room = ROOMS.get(room_id)
                if room is not None:
                    send_json(self, 200, room["power_levels"])
                else:
                    send_error_json(self, 404, "M_NOT_FOUND", "Unknown room")
                return
            send_error_json(self, 404, "M_UNRECOGNIZED", f"Unknown room endpoint: {path}")
            return

        send_error_json(self, 404, "M_UNRECOGNIZED", f"Unknown endpoint: {path}")

    def do_POST(self):
        path = unquote(urlparse(self.path).path)
        log.info("POST %s", path)

        global FAILURE_MODE

        # --- Admin: fail / recover / reset_stats (POST) -----------------
        if path == "/__admin/fail":
            with _state_lock:
                FAILURE_MODE = True
            send_json(self, 200, {"failure_mode": True})
            return
        if path == "/__admin/recover":
            with _state_lock:
                FAILURE_MODE = False
            send_json(self, 200, {"failure_mode": False})
            return
        if path == "/__admin/reset_stats":
            with _state_lock:
                for k in REQUEST_COUNTS:
                    REQUEST_COUNTS[k] = 0
            send_json(self, 200, {"reset": True})
            return

        # --- MatrixAdapter: createRoom (DM creation) -------------------
        if path == "/_matrix/client/v3/createRoom":
            global _next_room_seq
            body = self._read_body()
            with _state_lock:
                room_id = f"!dm{_next_room_seq}:{SERVER_NAME}"
                _next_room_seq += 1
                ROOMS[room_id] = {
                    "joined": {f"@adapter-bot:{SERVER_NAME}": {"display_name": "adapter-bot"}},
                    "power_levels": {"users_default": 0, "users": {}},
                    "invite": body.get("invite", []),
                }
            send_json(self, 200, {"room_id": room_id})
            return

        # --- Login (AuthService.matrix_login) --------------------------
        if path == "/_matrix/client/v3/login":
            with _state_lock:
                REQUEST_COUNTS["login"] += 1
            body = self._read_body()
            identifier = body.get("identifier", {}) or {}
            user = identifier.get("user", "")
            password = body.get("password", "")

            # Accept both bare "alice" and full "@alice:keinstein0.ch".
            local = user[1:].split(":", 1)[0] if user.startswith("@") else user

            entry = USERS.get(local)
            if entry is not None and entry[0] == password:
                user_id = entry[1]
                send_json(self, 200, {
                    "user_id": user_id,
                    "access_token": f"mock_token_{local}",
                    "home_server": SERVER_NAME,
                    "device_id": f"DEV{local.upper()}",
                })
            else:
                # Mirrors Synapse: 403 M_FORBIDDEN on bad credentials.
                send_error_json(self, 403, "M_FORBIDDEN", "Invalid username or password")
            return

        send_error_json(self, 404, "M_UNRECOGNIZED", f"Unknown endpoint: {path}")

    def do_PUT(self):
        path = unquote(urlparse(self.path).path)
        log.info("PUT %s", path)

        # --- MatrixAdapter: save m.direct account data -----------------
        if path.startswith("/_matrix/client/v3/user/") and path.endswith("/account_data/m.direct"):
            body = self._read_body()
            with _state_lock:
                DIRECT_ACCOUNT_DATA.clear()
                DIRECT_ACCOUNT_DATA.update(body)
            send_json(self, 200, {})
            return

        # --- MatrixAdapter: send m.room.message ------------------------
        prefix = "/_matrix/client/v3/rooms/"
        marker = "/send/m.room.message/"
        if path.startswith(prefix) and marker in path:
            global _next_event_seq
            room_id = path[len(prefix):path.index(marker)]
            body = self._read_body()
            msg_body = body.get("body", "")
            with _state_lock:
                event_id = f"$evt{_next_event_seq}"
                _next_event_seq += 1
                SENT_MESSAGES.append({
                    "event_id": event_id,
                    "room_id": room_id,
                    "msgtype": body.get("msgtype"),
                    "body": msg_body,
                })
                TIMELINE_EVENTS.append({
                    "room_id": room_id,
                    "event": {
                        "event_id": event_id,
                        "sender": f"@adapter-bot:{SERVER_NAME}",
                        "type": "m.room.message",
                        "content": {"msgtype": body.get("msgtype"), "body": msg_body},
                    },
                })
                # Simulate Tuwunel replying in the admin room to backup-database.
                if room_id == f"!admins:{SERVER_NAME}" and msg_body == "!admin server backup-database":
                    reply_id = f"$evt{_next_event_seq}"
                    _next_event_seq += 1
                    reply_text = (
                        "Error: failed to create database backup (simulated failure)"
                        if FAILURE_MODE
                        else "Database backup created successfully"
                    )
                    TIMELINE_EVENTS.append({
                        "room_id": room_id,
                        "event": {
                            "event_id": reply_id,
                            "sender": f"@tuwunel:{SERVER_NAME}",
                            "type": "m.room.message",
                            "content": {"msgtype": "m.notice", "body": reply_text},
                        },
                    })
            send_json(self, 200, {"event_id": event_id})
            return

        send_error_json(self, 404, "M_UNRECOGNIZED", f"Unknown endpoint: {path}")

    # Route the default stderr logging through our logger for clarity.
    def log_message(self, fmt, *args):
        log.info("%s - %s", self.address_string(), fmt % args)


def main():
    server = ThreadingHTTPServer(("0.0.0.0", PORT), MockHandler)
    log.info("mock-tuwunel listening on 0.0.0.0:%d", PORT)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        log.info("shutting down")
        server.shutdown()


if __name__ == "__main__":
    main()
