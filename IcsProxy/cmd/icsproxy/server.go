package main

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"homeservercentral/icsproxy/internal/cache"
	"homeservercentral/icsproxy/internal/config"
	"homeservercentral/icsproxy/internal/ical"
)

const (
	feedTrello    = "trello"
	feedSchulnetz = "schulnetz"

	endpointTrello           = "trello"
	endpointSchulnetzLessons = "schulnetz-lessons"
	endpointSchulnetzEvents  = "schulnetz-events"

	contentTypeCalendar = "text/calendar; charset=utf-8"
)

type proxyServer struct {
	cfg     config.Config
	cache   *cache.FeedCache
	metrics *proxyMetrics
	now     func() time.Time
	mux     *http.ServeMux
}

func newProxyServer(cfg config.Config, fc *cache.FeedCache, m *proxyMetrics, now func() time.Time) *proxyServer {
	if now == nil {
		now = time.Now
	}
	s := &proxyServer{
		cfg:     cfg,
		cache:   fc,
		metrics: m,
		now:     now,
		mux:     http.NewServeMux(),
	}

	s.mux.HandleFunc("/trello.ics", s.handleTrello)
	s.mux.HandleFunc("/schulnetz-lessons.ics", s.handleSchulnetzLessons)
	s.mux.HandleFunc("/schulnetz-events.ics", s.handleSchulnetzEvents)
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/healthz", s.handleHealth)
	s.mux.Handle("/metrics", m.handler())

	return s
}

func (s *proxyServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *proxyServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte("ok\n"))
	}
}

func (s *proxyServer) handleTrello(w http.ResponseWriter, r *http.Request) {
	s.serveFeed(w, r, endpointTrello, feedTrello, s.cfg.TrelloICSURL, func(raw []byte) ([]byte, int, error) {
		return ical.TransformTrello(raw, s.cfg.Location)
	})
}

func (s *proxyServer) handleSchulnetzLessons(w http.ResponseWriter, r *http.Request) {
	s.serveFeed(w, r, endpointSchulnetzLessons, feedSchulnetz, s.cfg.SchulnetzICSURL, func(raw []byte) ([]byte, int, error) {
		return ical.FilterSchulnetzLessonsToday(raw, s.cfg.Location, s.now())
	})
}

func (s *proxyServer) handleSchulnetzEvents(w http.ResponseWriter, r *http.Request) {
	s.serveFeed(w, r, endpointSchulnetzEvents, feedSchulnetz, s.cfg.SchulnetzICSURL, func(raw []byte) ([]byte, int, error) {
		return ical.FilterSchulnetzEvents(raw, s.cfg.Location)
	})
}

func (s *proxyServer) serveFeed(
	w http.ResponseWriter,
	r *http.Request,
	endpoint string,
	feedName string,
	feedURL string,
	transform func([]byte) ([]byte, int, error),
) {
	start := time.Now()

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		s.metrics.observeHTTP(endpoint, http.StatusMethodNotAllowed, time.Since(start))
		return
	}

	res, err := s.cache.Get(r.Context(), feedName, feedURL)
	s.metrics.observeCacheResult(feedName, res)
	if err != nil {
		log.Printf("ERROR upstream %s fetch failed (no cache available): %s", feedName, sanitizeError(err))
		http.Error(w, "upstream feed unavailable", http.StatusBadGateway)
		s.metrics.observeHTTP(endpoint, http.StatusBadGateway, time.Since(start))
		return
	}
	if res.State == cache.StateStale && res.FetchErr != nil {
		log.Printf("WARN upstream %s refresh failed, serving stale cache: %s", feedName, sanitizeError(res.FetchErr))
	}

	payload, count, err := transform(res.Data)
	if err != nil {
		log.Printf("ERROR transform %s failed: %s", endpoint, sanitizeError(err))
		http.Error(w, "failed to transform upstream calendar", http.StatusBadGateway)
		s.metrics.observeHTTP(endpoint, http.StatusBadGateway, time.Since(start))
		return
	}

	s.metrics.setEventsServed(endpoint, count)
	s.metrics.observeHTTP(endpoint, http.StatusOK, time.Since(start))

	w.Header().Set("Content-Type", contentTypeCalendar)
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(payload)
	}
}

// sanitizeError strips *url.Error URLs so secret upstream feed tokens never
// appear in container logs.
func sanitizeError(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Op + " failed: " + urlErr.Err.Error()
	}
	return err.Error()
}
