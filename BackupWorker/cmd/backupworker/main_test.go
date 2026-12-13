package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"homeservercentral/backupworker/internal/worker"
)

func TestHealthzAndMetrics(t *testing.T) {
	h := worker.NewHandler(nil, nil, nil)
	mux := newMux(func() bool { return true }, h)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("/healthz = (%d, %q)", rec.Code, rec.Body.String())
	}

	recM := httptest.NewRecorder()
	mux.ServeHTTP(recM, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recM.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d", recM.Code)
	}
	for _, want := range []string{"backup_last_status", "process_cpu_seconds_total", "process_resident_memory_bytes"} {
		if !strings.Contains(recM.Body.String(), want) {
			t.Fatalf("unexpected /metrics body missing %q:\n%s", want, recM.Body.String())
		}
	}
}

func TestHealthzNotReady(t *testing.T) {
	h := worker.NewHandler(nil, nil, nil)
	rec := httptest.NewRecorder()
	newMux(func() bool { return false }, h).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}
