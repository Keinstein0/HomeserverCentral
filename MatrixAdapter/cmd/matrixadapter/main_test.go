package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthzReady(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	newMux(func() bool { return true }, &adapterMetrics{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("expected body %q, got %q", "ok", rec.Body.String())
	}
}

func TestHealthzNotReady(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	newMux(func() bool { return false }, &adapterMetrics{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", rec.Code)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	m := &adapterMetrics{}
	m.notifySuccess.Add(2)
	m.notifyInvalid.Add(1)
	m.backupSuccess.Add(3)
	m.setBackupLastDuration(1500 * time.Millisecond)

	rec := httptest.NewRecorder()
	newMux(func() bool { return true }, m).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("unexpected content-type: %q", rec.Header().Get("Content-Type"))
	}

	body := rec.Body.String()
	for _, want := range []string{
		"matrix_adapter_nats_connected 1",
		`matrix_adapter_notify_messages_total{status="success"} 2`,
		`matrix_adapter_notify_messages_total{status="invalid"} 1`,
		`matrix_adapter_backup_triggers_total{status="success"} 3`,
		"matrix_adapter_backup_last_duration_seconds 1.500000",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, body)
		}
	}
}
