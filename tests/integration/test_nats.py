"""INT-NAT-01 through INT-NAT-04: NATS health, JetStream readiness, pub/sub, and exporter metrics."""

import json
import socket

import requests

from conftest import NATS_EXPORTER_URL, NATS_HOST, NATS_MONITOR_URL, NATS_PORT


# INT-NAT-01: NATS Self-Health
def test_int_nat_01_self_health(stack):
    resp = requests.get(f"{NATS_MONITOR_URL}/healthz", timeout=10)
    assert resp.status_code == 200
    assert resp.json().get("status") == "ok"


# INT-NAT-02: JetStream Enabled & Configured
def test_int_nat_02_jetstream_enabled(stack):
    varz = requests.get(f"{NATS_MONITOR_URL}/varz", timeout=10)
    assert varz.status_code == 200
    varz_data = varz.json()
    assert varz_data.get("server_name") == "homeserver-nats"

    jsz = requests.get(f"{NATS_MONITOR_URL}/jsz", timeout=10)
    assert jsz.status_code == 200
    jsz_data = jsz.json()
    assert not jsz_data.get("disabled", False)
    cfg = jsz_data.get("config", {})
    assert cfg.get("store_dir") == "/data/jetstream"
    assert cfg.get("max_memory", 0) > 0
    assert cfg.get("max_storage", 0) > 0


# INT-NAT-03: Client TCP Protocol Handshake + Pub/Sub Round-Trip
def test_int_nat_03_pubsub_roundtrip(stack):
    with socket.create_connection((NATS_HOST, NATS_PORT), timeout=5) as sock:
        sock.settimeout(5)
        buf = b""

        def read_line():
            nonlocal buf
            while b"\r\n" not in buf:
                chunk = sock.recv(4096)
                assert chunk, "NATS closed connection unexpectedly"
                buf += chunk
            line, buf = buf.split(b"\r\n", 1)
            return line.decode("utf-8")

        # 1. Server greeting advertises JetStream support.
        info_line = read_line()
        assert info_line.startswith("INFO ")
        info = json.loads(info_line[len("INFO "):])
        assert info.get("jetstream") is True

        # 2. Subscribe, publish a message, and ping to flush.
        sock.sendall(
            b'CONNECT {"verbose":false,"pedantic":false}\r\n'
            b"SUB integration.ping 1\r\n"
            b"PUB integration.ping 5\r\nhello\r\n"
            b"PING\r\n"
        )

        # 3. Expect the delivered MSG + payload + PONG.
        msg_header = read_line()
        assert msg_header == "MSG integration.ping 1 5"
        payload = read_line()
        assert payload == "hello"
        pong = read_line()
        assert pong == "PONG"


# INT-NAT-04: Prometheus NATS Exporter Sidecar (direct + via Caddy :9100)
def test_int_nat_04_exporter_metrics(stack):
    for url in [f"{NATS_EXPORTER_URL}/metrics", "http://caddy:9100/metrics/nats"]:
        resp = requests.get(url, timeout=10)
        assert resp.status_code == 200, f"{url} returned {resp.status_code}"
        assert "gnatsd_varz_connections" in resp.text
        assert "jetstream_" in resp.text
