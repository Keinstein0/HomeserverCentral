package main

import (
	"fmt"
	"io"
	"math"
	"sync/atomic"
	"time"
)

// adapterMetrics tracks Prometheus counters/gauges for MatrixAdapter without
// adding external dependencies.
type adapterMetrics struct {
	notifySuccess atomic.Int64
	notifyInvalid atomic.Int64
	notifyError   atomic.Int64

	backupSuccess     atomic.Int64
	backupError       atomic.Int64
	backupLastDurBits atomic.Uint64
}

func (m *adapterMetrics) setBackupLastDuration(d time.Duration) {
	sec := d.Seconds()
	if sec < 0 {
		sec = 0
	}
	m.backupLastDurBits.Store(math.Float64bits(sec))
}

func (m *adapterMetrics) writePrometheus(w io.Writer, natsConnected bool) {
	conn := 0
	if natsConnected {
		conn = 1
	}
	lastDur := math.Float64frombits(m.backupLastDurBits.Load())

	_, _ = fmt.Fprintf(w,
		"# HELP matrix_adapter_nats_connected Whether MatrixAdapter is connected to NATS (1 = connected, 0 = disconnected).\n"+
			"# TYPE matrix_adapter_nats_connected gauge\n"+
			"matrix_adapter_nats_connected %d\n"+
			"# HELP matrix_adapter_notify_messages_total Total notify events handled by status.\n"+
			"# TYPE matrix_adapter_notify_messages_total counter\n"+
			"matrix_adapter_notify_messages_total{status=\"success\"} %d\n"+
			"matrix_adapter_notify_messages_total{status=\"invalid\"} %d\n"+
			"matrix_adapter_notify_messages_total{status=\"error\"} %d\n"+
			"# HELP matrix_adapter_backup_triggers_total Total Tuwunel backup trigger events handled by status.\n"+
			"# TYPE matrix_adapter_backup_triggers_total counter\n"+
			"matrix_adapter_backup_triggers_total{status=\"success\"} %d\n"+
			"matrix_adapter_backup_triggers_total{status=\"error\"} %d\n"+
			"# HELP matrix_adapter_backup_last_duration_seconds Duration of the most recent Tuwunel admin backup trigger in seconds.\n"+
			"# TYPE matrix_adapter_backup_last_duration_seconds gauge\n"+
			"matrix_adapter_backup_last_duration_seconds %.6f\n",
		conn,
		m.notifySuccess.Load(),
		m.notifyInvalid.Load(),
		m.notifyError.Load(),
		m.backupSuccess.Load(),
		m.backupError.Load(),
		lastDur,
	)
}
