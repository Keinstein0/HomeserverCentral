"""INT-PRM-01 through INT-PRM-06: Prometheus health, readiness, query API,
targets API, protected access through Caddy, and Tuwunel probe metrics.

Replaces the former INT-STA-* tests that targeted the custom status-api
service (which has been replaced by the official prom/prometheus container).
"""

import time

import requests

from conftest import (
    PROMETHEUS_URL, CADDY_URL, GATEWAY_URL, MOCK_URL,
    login_via_gateway, auth_headers, mock_admin,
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
    expected_jobs = {
        "prometheus",
        "matrix-auth-gateway",
        "homepage",
        "caddy",
        "tuwunel",
        "backup-worker",
        "matrix-adapter",
        "nats",
    }
    assert expected_jobs.issubset(job_names)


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


# INT-PRM-06: Tuwunel Health Probe via Auth Gateway
def test_int_prm_06_tuwunel_probe_metrics(stack):
    # Real Tuwunel has no /metrics endpoint; mock-tuwunel mirrors that with 404.
    raw = requests.get(f"{MOCK_URL}/metrics", timeout=10)
    assert raw.status_code == 404

    # Healthy Tuwunel -> matrix-auth-gateway exports tuwunel_up 1 (both direct
    # and through Caddy's internal :9100 metrics proxy).
    resp = requests.get(f"{GATEWAY_URL}/metrics/tuwunel", timeout=10)
    assert resp.status_code == 200
    assert "tuwunel_up 1\n" in resp.text

    via_caddy = requests.get("http://caddy:9100/metrics/tuwunel", timeout=10)
    assert via_caddy.status_code == 200
    assert "tuwunel_up 1\n" in via_caddy.text

    # Simulated Tuwunel failure -> exports tuwunel_up 0, then recovers.
    mock_admin("fail")
    try:
        resp_down = requests.get(f"{GATEWAY_URL}/metrics/tuwunel", timeout=10)
        assert resp_down.status_code == 200
        assert "tuwunel_up 0\n" in resp_down.text
    finally:
        mock_admin("recover")

    resp_back = requests.get(f"{GATEWAY_URL}/metrics/tuwunel", timeout=10)
    assert resp_back.status_code == 200
    assert "tuwunel_up 1\n" in resp_back.text

