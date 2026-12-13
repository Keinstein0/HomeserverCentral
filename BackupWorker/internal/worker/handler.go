// Package worker consumes backup.tuwunel.snapshot_ready events, invokes restic
// to back up and prune snapshots, records Prometheus metrics, and emits
// completion/failure notifications onto NATS.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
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

// Handler runs backups on snapshot_ready events and tracks Prometheus metrics.
type Handler struct {
	engine BackupEngine
	pub    Publisher
	paths  []string
	now    func() time.Time

	mu              sync.RWMutex
	runsSuccess     int64
	runsFailure     int64
	lastStatus      int // 1 = success, 0 = failure / never run
	lastSuccessUnix int64
	lastDurationSec float64
}

// NewHandler creates a backup worker Handler.
func NewHandler(engine BackupEngine, pub Publisher, paths []string) *Handler {
	return &Handler{
		engine: engine,
		pub:    pub,
		paths:  append([]string(nil), paths...),
		now:    time.Now,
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

	h.mu.Lock()
	h.lastDurationSec = duration
	if runErr == nil {
		h.runsSuccess++
		h.lastStatus = 1
		h.lastSuccessUnix = h.now().Unix()
	} else {
		h.runsFailure++
		h.lastStatus = 0
	}
	h.mu.Unlock()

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

// WriteMetrics writes backup worker metrics in Prometheus text exposition format.
func (h *Handler) WriteMetrics(w io.Writer) {
	h.mu.RLock()
	success := h.runsSuccess
	failure := h.runsFailure
	lastStatus := h.lastStatus
	lastSuccess := h.lastSuccessUnix
	lastDuration := h.lastDurationSec
	h.mu.RUnlock()

	_, _ = fmt.Fprintf(w,
		"# HELP backup_runs_total Total number of backup runs by status.\n"+
			"# TYPE backup_runs_total counter\n"+
			"backup_runs_total{job=\"tuwunel\",status=\"success\"} %d\n"+
			"backup_runs_total{job=\"tuwunel\",status=\"failure\"} %d\n"+
			"# HELP backup_last_status Status of the most recent backup run (1 = success, 0 = failure or none).\n"+
			"# TYPE backup_last_status gauge\n"+
			"backup_last_status{job=\"tuwunel\"} %d\n"+
			"# HELP backup_last_success_timestamp_seconds Unix timestamp of the last successful backup.\n"+
			"# TYPE backup_last_success_timestamp_seconds gauge\n"+
			"backup_last_success_timestamp_seconds{job=\"tuwunel\"} %d\n"+
			"# HELP backup_last_duration_seconds Duration of the most recent backup run in seconds.\n"+
			"# TYPE backup_last_duration_seconds gauge\n"+
			"backup_last_duration_seconds{job=\"tuwunel\"} %.6f\n",
		success, failure, lastStatus, lastSuccess, lastDuration,
	)
}
