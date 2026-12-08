"""Tests for the GET /metrics/tuwunel homeserver probe endpoint."""

import requests
import responses

VERSIONS_URL = "http://tuwunel:8008/_matrix/client/versions"


@responses.activate
def test_tuwunel_metrics_up_when_versions_200(client):
    responses.add(
        responses.GET,
        VERSIONS_URL,
        status=200,
        json={"versions": ["v1.0", "v1.1"]},
    )

    resp = client.get("/metrics/tuwunel")
    body = resp.get_data(as_text=True)

    assert resp.status_code == 200
    assert resp.headers["Content-Type"].startswith("text/plain")
    assert "tuwunel_up 1\n" in body
    assert "tuwunel_probe_duration_seconds " in body


@responses.activate
def test_tuwunel_metrics_down_when_versions_500(client):
    responses.add(
        responses.GET,
        VERSIONS_URL,
        status=500,
        json={"errcode": "M_UNKNOWN", "error": "boom"},
    )

    resp = client.get("/metrics/tuwunel")
    body = resp.get_data(as_text=True)

    assert resp.status_code == 200
    assert "tuwunel_up 0\n" in body
    assert "tuwunel_probe_duration_seconds " in body


@responses.activate
def test_tuwunel_metrics_down_on_connection_error(client):
    responses.add(
        responses.GET,
        VERSIONS_URL,
        body=requests.ConnectionError("connection refused"),
    )

    resp = client.get("/metrics/tuwunel")
    body = resp.get_data(as_text=True)

    assert resp.status_code == 200
    assert "tuwunel_up 0\n" in body
    assert "tuwunel_probe_duration_seconds " in body
