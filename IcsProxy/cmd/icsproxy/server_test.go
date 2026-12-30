package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"homeservercentral/icsproxy/internal/cache"
	"homeservercentral/icsproxy/internal/config"
)

const testTrelloFeed = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Test//Trello//EN\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:trello-1@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART:20270105T233000Z\r\n" +
	"DURATION:PT1H\r\n" +
	"SUMMARY:Read Chapter 4 [ToDo]\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

const testSchulnetzFeed = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Centerboard Wochenkalender//DE\r\n" +
	"URL:https://schulnetz.example/?longurl=SECRET_SHOULD_NOT_LEAK\r\n" +
	"BEGIN:VTIMEZONE\r\n" +
	"TZID:Europe/Zurich\r\n" +
	"END:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:20261015et42253et07:30et08:15etB415@centerboard.ch\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261015T073000\r\n" +
	"DTEND;TZID=Europe/Zurich:20261015T081500\r\n" +
	"SUMMARY:INF_C1A\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:20261016et42241et08:20et09:05et211@centerboard.ch\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261016T082000\r\n" +
	"DTEND;TZID=Europe/Zurich:20261016T090500\r\n" +
	"SUMMARY:MAT_C1A\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:20261015etP_64202et11:25et12:10etPruefung@centerboard.ch\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261015T112500\r\n" +
	"DTEND;TZID=Europe/Zurich:20261015T121000\r\n" +
	"SUMMARY:FRA_C1A Exam\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:20261221etT_frn_48etetetTermin@centerboard.ch\r\n" +
	"DTSTART;VALUE=DATE:20261221\r\n" +
	"DURATION:P12D\r\n" +
	"SUMMARY:Winter Vacation\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func newTestServer(t *testing.T, fetcher cache.Fetcher, clock func() time.Time) *proxyServer {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	cfg := config.Config{
		TrelloICSURL:    "https://trello.example/secret.ics",
		SchulnetzICSURL: "https://schulnetz.example/secret.ics",
		TZ:              "Europe/Zurich",
		Location:        loc,
		Port:            "8080",
		CacheTTL:        10 * time.Minute,
		UpstreamTimeout: 5 * time.Second,
	}
	fc := cache.New(cfg.CacheTTL, fetcher, cache.WithClock(clock))
	m := newProxyMetrics(true, true)
	return newProxyServer(cfg, fc, m, clock)
}

func TestEndpointsAndMetrics(t *testing.T) {
	fixedNow := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	fetcher := func(_ context.Context, feedURL string) ([]byte, error) {
		if strings.Contains(feedURL, "trello") {
			return []byte(testTrelloFeed), nil
		}
		return []byte(testSchulnetzFeed), nil
	}

	srv := newTestServer(t, fetcher, func() time.Time { return fixedNow })

	// 1. /trello.ics
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/trello.ics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("/trello.ics status = %d, want 200", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != contentTypeCalendar {
		t.Errorf("/trello.ics Content-Type = %q, want %q", ct, contentTypeCalendar)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "DTSTART;VALUE=DATE:20270106") || !strings.Contains(body, "DTEND;VALUE=DATE:20270107") {
		t.Errorf("/trello.ics missing expected all-day dates:\n%s", body)
	}
	if strings.Contains(body, "DURATION:") {
		t.Errorf("/trello.ics leaked DURATION:\n%s", body)
	}

	// 2. /schulnetz-lessons.ics (only 2026-10-15 regular lesson)
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/schulnetz-lessons.ics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("/schulnetz-lessons.ics status = %d, want 200", rr.Code)
	}
	body = rr.Body.String()
	if !strings.Contains(body, "INF_C1A") || strings.Contains(body, "MAT_C1A") || strings.Contains(body, "FRA_C1A Exam") {
		t.Errorf("/schulnetz-lessons.ics unexpected content:\n%s", body)
	}
	if strings.Contains(body, "SECRET_SHOULD_NOT_LEAK") {
		t.Errorf("/schulnetz-lessons.ics leaked secret URL")
	}

	// 3. /schulnetz-events.ics (exam + vacation, no regular lessons)
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/schulnetz-events.ics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("/schulnetz-events.ics status = %d, want 200", rr.Code)
	}
	body = rr.Body.String()
	if !strings.Contains(body, "FRA_C1A Exam") || !strings.Contains(body, "Winter Vacation") || strings.Contains(body, "INF_C1A") {
		t.Errorf("/schulnetz-events.ics unexpected content:\n%s", body)
	}

	// 4. /health & /healthz
	for _, path := range []string{"/health", "/healthz"} {
		rr = httptest.NewRecorder()
		srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK || strings.TrimSpace(rr.Body.String()) != "ok" {
			t.Errorf("%s = %d %q, want 200 ok", path, rr.Code, rr.Body.String())
		}
	}

	// 5. Method not allowed & 404
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/trello.ics", nil))
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /trello.ics status = %d, want 405", rr.Code)
	}

	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if rr.Code != http.StatusNotFound {
		t.Errorf("GET /unknown status = %d, want 404", rr.Code)
	}

	// 6. /metrics includes custom metrics + Go/process collectors
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", rr.Code)
	}
	metricsBody := rr.Body.String()
	for _, expected := range []string{
		"ics_proxy_http_requests_total",
		"ics_proxy_http_request_duration_seconds",
		"ics_proxy_upstream_fetches_total",
		"ics_proxy_upstream_fetch_duration_seconds",
		"ics_proxy_upstream_last_success_timestamp_seconds",
		"ics_proxy_cache_lookups_total",
		`ics_proxy_events_served{endpoint="trello"} 1`,
		`ics_proxy_events_served{endpoint="schulnetz-lessons"} 1`,
		`ics_proxy_events_served{endpoint="schulnetz-events"} 2`,
		`ics_proxy_feed_configured{feed="trello"} 1`,
		"go_goroutines",
		"process_resident_memory_bytes",
	} {
		if !strings.Contains(metricsBody, expected) {
			t.Errorf("/metrics missing %q", expected)
		}
	}
}

func TestColdUpstreamFailureReturns502AndStaleFallbackReturns200(t *testing.T) {
	now := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	var fail atomic.Bool
	fail.Store(true)

	fetcher := func(_ context.Context, _ string) ([]byte, error) {
		if fail.Load() {
			return nil, errors.New("connection refused")
		}
		return []byte(testTrelloFeed), nil
	}

	srv := newTestServer(t, fetcher, func() time.Time { return now })

	// Cold cache miss + upstream failure -> 502 Bad Gateway.
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/trello.ics", nil))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("cold failure status = %d, want 502", rr.Code)
	}

	// Upstream recovers -> 200 OK populates cache.
	fail.Store(false)
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/trello.ics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("recovery status = %d, want 200", rr.Code)
	}

	// Advance past TTL and break upstream -> 200 OK with stale data.
	now = now.Add(15 * time.Minute)
	fail.Store(true)
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/trello.ics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("stale fallback status = %d, want 200", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Read Chapter 4") {
		t.Errorf("stale fallback missing cached event")
	}

	// Metrics reflect stale lookup and upstream errors.
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rr.Body.String(), `ics_proxy_cache_lookups_total{feed="trello",state="stale"} 1`) {
		t.Errorf("expected stale lookup metric to be 1")
	}
}

func TestSanitizeErrorStripsURL(t *testing.T) {
	err := &url.Error{
		Op:  "Get",
		URL: "https://www.schulnetz.example/cindex.php?longurl=TOP_SECRET_TOKEN",
		Err: errors.New("i/o timeout"),
	}
	got := sanitizeError(err)
	if strings.Contains(got, "TOP_SECRET_TOKEN") {
		t.Fatalf("sanitizeError leaked secret URL: %q", got)
	}
	if !strings.Contains(got, "i/o timeout") {
		t.Fatalf("sanitizeError lost root cause: %q", got)
	}
}

func TestRunHealthcheck(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okSrv.Close()

	if err := runHealthcheck(okSrv.URL, 2*time.Second); err != nil {
		t.Fatalf("expected healthy check to succeed, got: %v", err)
	}

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer badSrv.Close()

	if err := runHealthcheck(badSrv.URL, 2*time.Second); err == nil {
		t.Fatal("expected 503 healthcheck to fail")
	}
}
