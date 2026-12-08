"""INT-PRM-01 through INT-PRM-05: Prometheus health, readiness, query API,
targets API, and protected access through Caddy.

Replaces the former INT-STA-* tests that targeted the custom status-api
service (which has been replaced by the official prom/prometheus container).
"""

import time

import requests

from conftest import (
    PROMETHEUS_URL, CADDY_URL,
    login_via_gateway, auth_headers,
)


# INT-PRM-01: Service Self-Health
def test_int_prm_01_self_health(stack):
    resp = requests.get(f"{PROMETHEUS_URL}/-/healthy", timeout=10)
    assert resp.status_code == 200
    assert "ready" in resp.text.lower() or resp.status_code == 200


# INT-PRM-02: Service Readiness
def test_int_prm_02_readiness(stack):
    resp = requests.get(f"{PROMETHEUS_URL}/-/ready", timeout=10)
    assert resp.status_code == 200


# INT-PRM-03: Query API
def test_int_prm_03_query_api(stack):
    # scrape_interval is 60s, so Prometheus may not have completed its first
    # scrape immediately after startup.
    deadline = time.monotonic() + 70
    results = []
    while time.monotonic() < deadline:
        resp = requests.get(
            f"{PROMETHEUS_URL}/api/v1/query", params={"query": "up"}, timeout=10
        )
        assert resp.status_code == 200
        data = resp.json()
        assert data["status"] == "success"
        results = data["data"]["result"]
        if len(results) > 0:
            break
        time.sleep(2)
    # Prometheus always reports its own `up` metric.
    assert len(results) > 0


# INT-PRM-04: Targets API (scrape targets registered)
def test_int_prm_04_targets_api(stack):
    resp = requests.get(f"{PROMETHEUS_URL}/api/v1/targets", timeout=10)
    assert resp.status_code == 200
    data = resp.json()
    assert data["status"] == "success"
    active = data["data"]["activeTargets"]
    assert len(active) > 0
    job_names = {t["labels"].get("job") for t in active}
    assert "prometheus" in job_names


# INT-PRM-05: Protected Status Access via Caddy
def test_int_prm_05_protected_status_access(stack):
    # Without login cookie -> 302 redirect to /login.html.
    resp = requests.get(
        f"{CADDY_URL}/api/status/-/healthy",
        timeout=10,
        allow_redirects=False,
    )
    assert resp.status_code == 302
    assert resp.headers["Location"].startswith("/login.html")

    # With a valid session cookie (alice is a member of status-viewers).
    _, cookie = login_via_gateway("alice", "password")
    resp2 = requests.get(
        f"{CADDY_URL}/api/status/-/healthy",
        headers=auth_headers(cookie),
        timeout=10,
        allow_redirects=False,
    )
    assert resp2.status_code == 200
    assert "healthy" in resp2.text.lower()

