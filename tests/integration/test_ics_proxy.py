"""INT-ICS-01 through INT-ICS-04: ICS Proxy health, Prometheus metrics,
Caddy Basic Auth & surface isolation on calendar.keinstein0.ch, Trello
all-day conversion, and Schulnetz lesson/event filtering with caching.
"""

import requests

from conftest import CADDY_CALENDAR_URL, CALENDAR_AUTH, ICS_PROXY_URL


# INT-ICS-01: Service Self-Health & Internal Prometheus Metrics
def test_int_ics_01_health_and_metrics(stack):
    health = requests.get(f"{ICS_PROXY_URL}/health", timeout=10)
    assert health.status_code == 200
    assert health.text.strip() == "ok"

    direct_metrics = requests.get(f"{ICS_PROXY_URL}/metrics", timeout=10)
    assert direct_metrics.status_code == 200
    for needle in (
        "ics_proxy_http_requests_total",
        "ics_proxy_upstream_fetches_total",
        "ics_proxy_cache_lookups_total",
        "ics_proxy_events_served",
        'ics_proxy_feed_configured{feed="trello"} 1',
        'ics_proxy_feed_configured{feed="schulnetz"} 1',
        "go_goroutines",
        "process_resident_memory_bytes",
    ):
        assert needle in direct_metrics.text, f"missing {needle} on /metrics"

    # Also reachable via Caddy's internal-only :9100 metrics proxy.
    via_caddy = requests.get("http://caddy:9100/metrics/ics-proxy", timeout=10)
    assert via_caddy.status_code == 200
    assert "ics_proxy_feed_configured" in via_caddy.text


# INT-ICS-02: Caddy Basic Auth & Public Surface Isolation
def test_int_ics_02_caddy_basic_auth_and_isolation(stack):
    # Missing credentials -> 401 with Basic challenge.
    unauth = requests.get(f"{CADDY_CALENDAR_URL}/trello.ics", timeout=10)
    assert unauth.status_code == 401
    assert "basic" in unauth.headers.get("WWW-Authenticate", "").lower()

    # Wrong password -> 401.
    wrong = requests.get(
        f"{CADDY_CALENDAR_URL}/trello.ics",
        auth=(CALENDAR_AUTH[0], "wrong-password"),
        timeout=10,
    )
    assert wrong.status_code == 401

    # Internal endpoints (/health, /metrics) must NOT be exposed on calendar.keinstein0.ch.
    for blocked in ("/health", "/healthz", "/metrics", "/"):
        resp = requests.get(
            f"{CADDY_CALENDAR_URL}{blocked}",
            auth=CALENDAR_AUTH,
            timeout=10,
        )
        assert resp.status_code == 404, f"{blocked} returned {resp.status_code}, want 404"


# INT-ICS-03: Trello All-Day Conversion via Caddy
def test_int_ics_03_trello_all_day_feed(stack):
    resp = requests.get(
        f"{CADDY_CALENDAR_URL}/trello.ics",
        auth=CALENDAR_AUTH,
        timeout=10,
    )
    assert resp.status_code == 200
    assert resp.headers.get("Content-Type", "").startswith("text/calendar")
    assert resp.headers.get("X-Content-Type-Options") == "nosniff"
    assert "Server" not in resp.headers

    body = resp.text
    assert "BEGIN:VCALENDAR" in body
    assert "X-WR-CALNAME:Trello" in body
    # 2027-01-05T23:30:00Z -> 2027-01-06 in Europe/Zurich (UTC+1) -> DTEND 2027-01-07.
    assert "DTSTART;VALUE=DATE:20270106" in body
    assert "DTEND;VALUE=DATE:20270107" in body
    assert "DTSTART;VALUE=DATE:20270108" in body
    assert "DTEND;VALUE=DATE:20270109" in body
    # RFC 5545 §3.6.1: DURATION must be stripped when DTEND is set.
    assert "DURATION:" not in body


# INT-ICS-04: Schulnetz Lessons (Today Only), Events (Full Timeline) & Caching
def test_int_ics_04_schulnetz_filtering_and_cache(stack):
    lessons = requests.get(
        f"{CADDY_CALENDAR_URL}/schulnetz-lessons.ics",
        auth=CALENDAR_AUTH,
        timeout=10,
    )
    assert lessons.status_code == 200
    assert lessons.headers.get("Content-Type", "").startswith("text/calendar")
    l_body = lessons.text
    assert "X-WR-CALNAME:Schulnetz (Today)" in l_body
    assert "INF_TODAY_LESSON" in l_body
    assert "MAT_TOMORROW_LESSON" not in l_body
    assert "FRA_MOCK_EXAM" not in l_body
    assert "MOCK_WINTER_VACATION" not in l_body
    assert "MOCK_SECRET_TOKEN" not in l_body
    assert "BEGIN:VTIMEZONE" in l_body

    events = requests.get(
        f"{CADDY_CALENDAR_URL}/schulnetz-events.ics",
        auth=CALENDAR_AUTH,
        timeout=10,
    )
    assert events.status_code == 200
    assert events.headers.get("Content-Type", "").startswith("text/calendar")
    e_body = events.text
    assert "X-WR-CALNAME:Schulnetz (Events)" in e_body
    assert "FRA_MOCK_EXAM" in e_body
    assert "MOCK_SPECIAL_EVENT" in e_body
    assert "MOCK_WINTER_VACATION" in e_body
    assert "DURATION:P12D" in e_body
    assert "INF_TODAY_LESSON" not in e_body
    assert "MAT_TOMORROW_LESSON" not in e_body
    assert "MOCK_SECRET_TOKEN" not in e_body

    # Second Schulnetz endpoint should have hit the in-memory cache (state="fresh").
    metrics = requests.get("http://caddy:9100/metrics/ics-proxy", timeout=10)
    assert metrics.status_code == 200
    assert 'ics_proxy_events_served{endpoint="trello"} 2' in metrics.text
    assert 'ics_proxy_events_served{endpoint="schulnetz-lessons"} 1' in metrics.text
    assert 'ics_proxy_events_served{endpoint="schulnetz-events"} 3' in metrics.text
    assert 'ics_proxy_cache_lookups_total{feed="schulnetz",state="fresh"} 1' in metrics.text
