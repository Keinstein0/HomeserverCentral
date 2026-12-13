// Package worker consumes backup.tuwunel.snapshot_ready events, invokes restic
// to back up and prune snapshots, records Prometheus metrics, and emits
// completion/failure notifications onto NATS.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	StreamBackups          = "BACKUPS"
	ConsumerBackupTuwunel  = "backup-worker-tuwunel"
	SubjectScheduleTuwunel = "schedules.backup.tuwunel"
	SubjectBackupRequested = "backup.tuwunel.requested"
	SubjectSnapshotReady   = "backup.tuwunel.snapshot_ready"
	SubjectNotifyBackup    = "notify.backup"
)

// BackupEngine abstracts restic operations for unit testing.
type BackupEngine interface {
	EnsureRepo(ctx context.Context) error
	Backup(ctx context.Context, paths []string) (string, error)
	ForgetPrune(ctx context.Context) error
}

// Publisher publishes notification events onto NATS.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// Handler runs backups on snapshot_ready events and tracks Prometheus metrics
// (including standard process_* and go_* collectors via client_golang).
type Handler struct {
	engine BackupEngine
	pub    Publisher
	paths  []string
	now    func() time.Time

	reg          *prometheus.Registry
	runsTotal    *prometheus.CounterVec
	lastStatus   *prometheus.GaugeVec
	lastSuccess  *prometheus.GaugeVec
	lastDuration *prometheus.GaugeVec
}

// NewHandler creates a backup worker Handler with an isolated Prometheus registry.
func NewHandler(engine BackupEngine, pub Publisher, paths []string) *Handler {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		collectors.NewGoCollector(),
	)

	runsTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "backup_runs_total",
			Help: "Total number of backup runs by status.",
		},
		[]string{"job", "status"},
	)
	runsTotal.WithLabelValues("tuwunel", "success").Add(0)
	runsTotal.WithLabelValues("tuwunel", "failure").Add(0)

	lastStatus := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "backup_last_status",
			Help: "Status of the most recent backup run (1 = success, 0 = failure or none).",
		},
		[]string{"job"},
	)
	lastStatus.WithLabelValues("tuwunel").Set(0)

	lastSuccess := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "backup_last_success_timestamp_seconds",
			Help: "Unix timestamp of the last successful backup.",
		},
		[]string{"job"},
	)
	lastSuccess.WithLabelValues("tuwunel").Set(0)

	lastDuration := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "backup_last_duration_seconds",
			Help: "Duration of the most recent backup run in seconds.",
		},
		[]string{"job"},
	)
	lastDuration.WithLabelValues("tuwunel").Set(0)

	reg.MustRegister(runsTotal, lastStatus, lastSuccess, lastDuration)

	return &Handler{
		engine:       engine,
		pub:          pub,
		paths:        append([]string(nil), paths...),
		now:          time.Now,
		reg:          reg,
		runsTotal:    runsTotal,
		lastStatus:   lastStatus,
		lastSuccess:  lastSuccess,
		lastDuration: lastDuration,
	}
}

// HandleSnapshotReady runs EnsureRepo -> Backup -> ForgetPrune, updates
// Prometheus metrics, and publishes a status message to SubjectNotifyBackup.
func (h *Handler) HandleSnapshotReady(ctx context.Context) error {
	start := h.now()

	runErr := h.runBackup(ctx)
	duration := h.now().Sub(start).Seconds()
	if duration < 0 {
		duration = 0
	}

	h.lastDuration.WithLabelValues("tuwunel").Set(duration)
	if runErr == nil {
		h.runsTotal.WithLabelValues("tuwunel", "success").Inc()
		h.lastStatus.WithLabelValues("tuwunel").Set(1)
		h.lastSuccess.WithLabelValues("tuwunel").Set(float64(h.now().Unix()))
	} else {
		h.runsTotal.WithLabelValues("tuwunel", "failure").Inc()
		h.lastStatus.WithLabelValues("tuwunel").Set(0)
	}

	if runErr != nil {
		h.publishNotify(ctx, fmt.Sprintf("Tuwunel restic backup FAILED after %.1fs: %v", duration, runErr))
		return runErr
	}

	h.publishNotify(ctx, fmt.Sprintf("Tuwunel backup succeeded in %.1fs.", duration))
	return nil
}

func (h *Handler) runBackup(ctx context.Context) error {
	if err := h.engine.EnsureRepo(ctx); err != nil {
		return err
	}
	if _, err := h.engine.Backup(ctx, h.paths); err != nil {
		return err
	}
	if err := h.engine.ForgetPrune(ctx); err != nil {
		return err
	}
	return nil
}

func (h *Handler) publishNotify(ctx context.Context, msg string) {
	if h.pub == nil {
		return
	}
	raw, err := json.Marshal(map[string]string{"message": msg})
	if err != nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = h.pub.Publish(pubCtx, SubjectNotifyBackup, raw)
}

// MetricsHandler returns an http.Handler serving this worker's Prometheus
// metrics plus standard process and Go runtime metrics.
func (h *Handler) MetricsHandler() http.Handler {
	return promhttp.HandlerFor(h.reg, promhttp.HandlerOpts{})
}
