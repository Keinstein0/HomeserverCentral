package main

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// adapterMetrics exposes MatrixAdapter counters/gauges alongside standard Go
// runtime and Linux process metrics (process_cpu_seconds_total,
// process_resident_memory_bytes, etc.) via client_golang.
type adapterMetrics struct {
	reg            *prometheus.Registry
	notifyMessages *prometheus.CounterVec
	backupTriggers *prometheus.CounterVec
	backupLastDur  prometheus.Gauge
}

func newAdapterMetrics(isConnected func() bool) *adapterMetrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		collectors.NewGoCollector(),
	)

	reg.MustRegister(prometheus.NewGaugeFunc(
		prometheus.GaugeOpts{
			Name: "matrix_adapter_nats_connected",
			Help: "Whether MatrixAdapter is connected to NATS (1 = connected, 0 = disconnected).",
		},
		func() float64 {
			if isConnected == nil || isConnected() {
				return 1
			}
			return 0
		},
	))

	notifyMessages := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "matrix_adapter_notify_messages_total",
			Help: "Total notify events handled by status.",
		},
		[]string{"status"},
	)
	for _, status := range []string{"success", "invalid", "error"} {
		notifyMessages.WithLabelValues(status).Add(0)
	}

	backupTriggers := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "matrix_adapter_backup_triggers_total",
			Help: "Total Tuwunel backup trigger events handled by status.",
		},
		[]string{"status"},
	)
	for _, status := range []string{"success", "error"} {
		backupTriggers.WithLabelValues(status).Add(0)
	}

	backupLastDur := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "matrix_adapter_backup_last_duration_seconds",
		Help: "Duration of the most recent Tuwunel admin backup trigger in seconds.",
	})

	reg.MustRegister(notifyMessages, backupTriggers, backupLastDur)

	return &adapterMetrics{
		reg:            reg,
		notifyMessages: notifyMessages,
		backupTriggers: backupTriggers,
		backupLastDur:  backupLastDur,
	}
}

func (m *adapterMetrics) incNotify(status string) {
	m.notifyMessages.WithLabelValues(status).Inc()
}

func (m *adapterMetrics) incBackup(status string) {
	m.backupTriggers.WithLabelValues(status).Inc()
}

func (m *adapterMetrics) setBackupLastDuration(d time.Duration) {
	sec := d.Seconds()
	if sec < 0 {
		sec = 0
	}
	m.backupLastDur.Set(sec)
}

func (m *adapterMetrics) handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}
