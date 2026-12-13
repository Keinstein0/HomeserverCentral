"""INT-ADP-01: End-to-end NATS notify event -> MatrixAdapter -> Tuwunel mock."""

import json
import socket
import time

import requests

from conftest import MATRIX_ADAPTER_URL, MOCK_URL, NATS_HOST, NATS_PORT


def _nats_publish(subject: str, payload: bytes):
    """Publish a single message to NATS over raw TCP (no extra pip deps)."""
    with socket.create_connection((NATS_HOST, NATS_PORT), timeout=5) as sock:
        sock.settimeout(5)
        buf = b""
        while b"\r\n" not in buf:
            buf += sock.recv(4096)
        cmd = (
            b'CONNECT {"verbose":false,"pedantic":false}\r\n'
            + f"PUB {subject} {len(payload)}\r\n".encode("utf-8")
            + payload
            + b"\r\nPING\r\n"
        )
        sock.sendall(cmd)
        resp = b""
        while b"PONG\r\n" not in resp:
            chunk = sock.recv(4096)
            assert chunk, "NATS closed connection before PONG"
            resp += chunk


# INT-ADP-01: Healthcheck + NATS notify -> Matrix DM delivery
def test_int_adp_01_notify_delivers_matrix_message(stack):
    health = requests.get(f"{MATRIX_ADAPTER_URL}/healthz", timeout=10)
    assert health.status_code == 200
    assert health.text.strip() == "ok"

    unique_msg = f"integration-notify-{int(time.time() * 1000)}"
    payload = json.dumps({"target": "alice", "message": unique_msg}).encode("utf-8")
    _nats_publish("notify", payload)

    deadline = time.monotonic() + 15
    delivered = []
    while time.monotonic() < deadline:
        resp = requests.get(f"{MOCK_URL}/__admin/messages", timeout=5)
        assert resp.status_code == 200
        delivered = resp.json().get("messages", [])
        if any(m.get("body") == unique_msg for m in delivered):
            break
        time.sleep(0.3)

    assert any(m.get("body") == unique_msg for m in delivered), (
        f"Expected Matrix message {unique_msg!r} in tuwunel-mock, got: {delivered}"
    )

    # Metrics endpoint should report NATS connected and >= 1 successful notify.
    for url in [f"{MATRIX_ADAPTER_URL}/metrics", "http://caddy:9100/metrics/matrix-adapter"]:
        m_resp = requests.get(url, timeout=10)
        assert m_resp.status_code == 200
        assert "matrix_adapter_nats_connected 1" in m_resp.text
        assert 'matrix_adapter_notify_messages_total{status="success"}' in m_resp.text
        assert "process_cpu_seconds_total" in m_resp.text
        assert "process_resident_memory_bytes" in m_resp.text


# INT-ADP-02: NATS backup.tuwunel.requested -> admin command -> backup.tuwunel.snapshot_ready
def test_int_adp_02_backup_request_emits_snapshot_ready(stack):
    with socket.create_connection((NATS_HOST, NATS_PORT), timeout=5) as sock:
        sock.settimeout(15)
        buf = b""

        def read_line():
            nonlocal buf
            while b"\r\n" not in buf:
                chunk = sock.recv(4096)
                assert chunk, "NATS closed connection unexpectedly"
                buf += chunk
            line, buf = buf.split(b"\r\n", 1)
            return line.decode("utf-8")

        def read_bytes(n: int) -> bytes:
            nonlocal buf
            while len(buf) < n:
                chunk = sock.recv(4096)
                assert chunk, "NATS closed connection unexpectedly"
                buf += chunk
            data, buf = buf[:n], buf[n:]
            return data

        # Consume server INFO banner, subscribe to snapshot_ready, trigger backup.
        assert read_line().startswith("INFO ")
        sock.sendall(
            b'CONNECT {"verbose":false,"pedantic":false}\r\n'
            b"SUB backup.tuwunel.snapshot_ready 1\r\n"
            b"PUB backup.tuwunel.requested 2\r\n{}\r\n"
        )

        # Wait for the MSG delivered on backup.tuwunel.snapshot_ready.
        while True:
            line = read_line()
            if line == "PING":
                sock.sendall(b"PONG\r\n")
                continue
            if line.startswith("MSG backup.tuwunel.snapshot_ready "):
                size = int(line.split()[-1])
                raw = read_bytes(size)
                _ = read_bytes(2)  # trailing \r\n
                ev = json.loads(raw.decode("utf-8"))
                assert ev.get("service") == "tuwunel"
                assert "backup created successfully" in ev.get("reply", "").lower()
                assert ev.get("completed_at")
                break

    # Verify the admin command was actually posted to Tuwunel's admin room.
    resp = requests.get(f"{MOCK_URL}/__admin/messages", timeout=5)
    assert resp.status_code == 200
    messages = resp.json().get("messages", [])
    assert any(
        m.get("room_id") == "!admins:keinstein0.ch"
        and m.get("body") == "!admin server backup-database"
        for m in messages
    ), f"Expected admin backup command in tuwunel-mock, got: {messages}"
