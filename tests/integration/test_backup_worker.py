"""INT-BKP-01 and INT-BKP-02: BackupWorker health, metrics, NATS schedule, and full backup pipeline."""

import socket
import time

import requests

from conftest import BACKUP_WORKER_URL, MOCK_URL, NATS_HOST, NATS_MONITOR_URL, NATS_PORT


def _nats_publish(subject: str, payload: bytes):
    with socket.create_connection((NATS_HOST, NATS_PORT), timeout=5) as sock:
        sock.settimeout(5)
        buf = b""
        while b"\r\n" not in buf:
            buf += sock.recv(4096)
        sock.sendall(
            b'CONNECT {"verbose":false,"pedantic":false}\r\n'
            + f"PUB {subject} {len(payload)}\r\n".encode("utf-8")
            + payload
            + b"\r\nPING\r\n"
        )
        resp = b""
        while b"PONG\r\n" not in resp:
            chunk = sock.recv(4096)
            assert chunk, "NATS closed connection before PONG"
            resp += chunk


# INT-BKP-01: BackupWorker Health, Metrics (direct + Caddy :9100), and NATS Schedule Stream
def test_int_bkp_01_health_metrics_and_schedule(stack):
    health = requests.get(f"{BACKUP_WORKER_URL}/healthz", timeout=10)
    assert health.status_code == 200
    assert health.text.strip() == "ok"

    direct_metrics = requests.get(f"{BACKUP_WORKER_URL}/metrics", timeout=10)
    assert direct_metrics.status_code == 200
    assert "backup_last_status" in direct_metrics.text
    assert "process_cpu_seconds_total" in direct_metrics.text
    assert "process_resident_memory_bytes" in direct_metrics.text

    via_caddy = requests.get("http://caddy:9100/metrics/backup", timeout=10)
    assert via_caddy.status_code == 200
    assert "backup_last_status" in via_caddy.text
    assert "process_cpu_seconds_total" in via_caddy.text
    assert "process_resident_memory_bytes" in via_caddy.text

    # Confirm JetStream BACKUPS stream exists with message scheduling enabled
    # and at least one stored schedule message.
    jsz = requests.get(f"{NATS_MONITOR_URL}/jsz?streams=true&config=true", timeout=10)
    assert jsz.status_code == 200
    streams = []
    for acct in jsz.json().get("account_details", []):
        streams.extend(acct.get("stream_detail", []))
    backups_stream = next((s for s in streams if s.get("name") == "BACKUPS"), None)
    assert backups_stream is not None, f"BACKUPS stream not found in /jsz: {streams}"
    cfg = backups_stream.get("config", {})
    assert cfg.get("allow_msg_schedules") is True
    assert cfg.get("allow_rollup_hdrs") is True
    assert cfg.get("max_age", 0) == 0, (
        f"BACKUPS stream must not set max_age (would evict schedules): {cfg}"
    )
    assert backups_stream.get("state", {}).get("messages", 0) >= 1


# INT-BKP-02: End-to-End Backup Choreography
# NATS backup.tuwunel.requested -> MatrixAdapter (!admin server backup-database)
# -> backup.tuwunel.snapshot_ready -> BackupWorker (real restic backup + prune)
# -> /metrics updated + notify.backup -> MatrixAdapter DM to tuwunel-mock
def test_int_bkp_02_end_to_end_backup_pipeline(stack):
    _nats_publish("backup.tuwunel.requested", b"{}")

    # 1. Wait for BackupWorker metrics to report a successful restic backup.
    deadline = time.monotonic() + 30
    metrics_text = ""
    while time.monotonic() < deadline:
        resp = requests.get(f"{BACKUP_WORKER_URL}/metrics", timeout=5)
        assert resp.status_code == 200
        metrics_text = resp.text
        if 'backup_last_status{job="tuwunel"} 1' in metrics_text:
            break
        time.sleep(0.5)

    assert 'backup_last_status{job="tuwunel"} 1' in metrics_text, (
        f"Expected backup_last_status == 1 after restic run, got:\n{metrics_text}"
    )

    # 2. Wait for the completion notification to land in tuwunel-mock via MatrixAdapter.
    deadline = time.monotonic() + 15
    messages = []
    while time.monotonic() < deadline:
        resp = requests.get(f"{MOCK_URL}/__admin/messages", timeout=5)
        assert resp.status_code == 200
        messages = resp.json().get("messages", [])
        if any("tuwunel backup succeeded" in m.get("body", "").lower() for m in messages):
            break
        time.sleep(0.3)

    assert any("tuwunel backup succeeded" in m.get("body", "").lower() for m in messages), (
        f"Expected backup completion DM in tuwunel-mock, got: {messages}"
    )
