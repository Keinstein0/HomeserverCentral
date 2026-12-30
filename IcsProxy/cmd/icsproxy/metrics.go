package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"homeservercentral/icsproxy/internal/cache"
)

// proxyMetrics exposes custom IcsProxy counters/histograms/gauges alongside
// standard Go runtime and Linux process metrics via prometheus/client_golang.
type proxyMetrics struct {
	reg                 *prometheus.Registry
	httpRequests        *prometheus.CounterVec
	httpRequestDuration *prometheus.HistogramVec
	upstreamFetches     *prometheus.CounterVec
	upstreamFetchDur    *prometheus.HistogramVec
	upstreamLastSuccess *prometheus.GaugeVec
	cacheLookups        *prometheus.CounterVec
	eventsServed        *prometheus.GaugeVec
	feedConfigured      *prometheus.GaugeVec
}

func newProxyMetrics(trelloConfigured, schulnetzConfigured bool) *proxyMetrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		collectors.NewGoCollector(),
	)

	httpRequests := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ics_proxy_http_requests_total",
			Help: "Total HTTP requests handled by endpoint and HTTP status code.",
		},
		[]string{"endpoint", "status"},
	)

	httpRequestDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ics_proxy_http_request_duration_seconds",
			Help:    "HTTP request handling duration in seconds by endpoint.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"endpoint"},
	)

	upstreamFetches := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ics_proxy_upstream_fetches_total",
			Help: "Total upstream .ics feed fetch attempts by feed and result.",
		},
		[]string{"feed", "result"},
	)

	upstreamFetchDur := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ics_proxy_upstream_fetch_duration_seconds",
			Help:    "Duration of upstream .ics feed fetches in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"feed"},
	)

	upstreamLastSuccess := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "ics_proxy_upstream_last_success_timestamp_seconds",
			Help: "Unix timestamp of the most recent successful upstream feed fetch.",
		},
		[]string{"feed"},
	)

	cacheLookups := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ics_proxy_cache_lookups_total",
			Help: "Total feed cache lookups by feed and outcome state (fresh, stale, miss).",
		},
		[]string{"feed", "state"},
	)

	eventsServed := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "ics_proxy_events_served",
			Help: "Number of VEVENTs emitted on the most recent successful response per endpoint.",
		},
		[]string{"endpoint"},
	)

	feedConfigured := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "ics_proxy_feed_configured",
			Help: "Whether each upstream feed URL is configured (1 = configured, 0 = unset).",
		},
		[]string{"feed"},
	)

	// Pre-initialize label combinations so Prometheus sees zeroed series on startup.
	for _, ep := range []string{"trello", "schulnetz-lessons", "schulnetz-events"} {
		for _, status := range []string{"200", "405", "502"} {
			httpRequests.WithLabelValues(ep, status).Add(0)
		}
		eventsServed.WithLabelValues(ep).Set(0)
	}
	for _, feed := range []string{"trello", "schulnetz"} {
		for _, res := range []string{"ok", "error"} {
			upstreamFetches.WithLabelValues(feed, res).Add(0)
		}
		for _, state := range []string{string(cache.StateFresh), string(cache.StateStale), string(cache.StateMiss)} {
			cacheLookups.WithLabelValues(feed, state).Add(0)
		}
		upstreamLastSuccess.WithLabelValues(feed).Set(0)
	}

	if trelloConfigured {
		feedConfigured.WithLabelValues("trello").Set(1)
	} else {
		feedConfigured.WithLabelValues("trello").Set(0)
	}
	if schulnetzConfigured {
		feedConfigured.WithLabelValues("schulnetz").Set(1)
	} else {
		feedConfigured.WithLabelValues("schulnetz").Set(0)
	}

	reg.MustRegister(
		httpRequests,
		httpRequestDuration,
		upstreamFetches,
		upstreamFetchDur,
		upstreamLastSuccess,
		cacheLookups,
		eventsServed,
		feedConfigured,
	)

	return &proxyMetrics{
		reg:                 reg,
		httpRequests:        httpRequests,
		httpRequestDuration: httpRequestDuration,
		upstreamFetches:     upstreamFetches,
		upstreamFetchDur:    upstreamFetchDur,
		upstreamLastSuccess: upstreamLastSuccess,
		cacheLookups:        cacheLookups,
		eventsServed:        eventsServed,
		feedConfigured:      feedConfigured,
	}
}

func (m *proxyMetrics) observeCacheResult(feed string, res cache.Result) {
	if m == nil {
		return
	}
	if res.State != "" {
		m.cacheLookups.WithLabelValues(feed, string(res.State)).Inc()
	}
	if res.Fetched {
		m.upstreamFetchDur.WithLabelValues(feed).Observe(res.FetchDuration.Seconds())
		if res.FetchErr != nil {
			m.upstreamFetches.WithLabelValues(feed, "error").Inc()
		} else {
			m.upstreamFetches.WithLabelValues(feed, "ok").Inc()
			if !res.FetchedAt.IsZero() {
				m.upstreamLastSuccess.WithLabelValues(feed).Set(float64(res.FetchedAt.Unix()))
			}
		}
	}
}

func (m *proxyMetrics) observeHTTP(endpoint string, status int, dur time.Duration) {
	if m == nil {
		return
	}
	m.httpRequests.WithLabelValues(endpoint, strconv.Itoa(status)).Inc()
	m.httpRequestDuration.WithLabelValues(endpoint).Observe(dur.Seconds())
}

func (m *proxyMetrics) setEventsServed(endpoint string, count int) {
	if m == nil {
		return
	}
	m.eventsServed.WithLabelValues(endpoint).Set(float64(count))
}

func (m *proxyMetrics) handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}
