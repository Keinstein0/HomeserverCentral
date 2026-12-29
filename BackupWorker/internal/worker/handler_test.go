package worker

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeEngine struct {
	ensureErr error
	backupErr error
	pruneErr  error
	paths     []string
}

func (f *fakeEngine) EnsureRepo(_ context.Context) error { return f.ensureErr }

func (f *fakeEngine) Backup(_ context.Context, paths []string) (string, error) {
	f.paths = append([]string(nil), paths...)
	if f.backupErr != nil {
		return "", f.backupErr
	}
	return "snapshot ok", nil
}

func (f *fakeEngine) ForgetPrune(_ context.Context) error { return f.pruneErr }

type pubRecord struct {
	subject string
	payload string
}

type fakePub struct {
	records []pubRecord
}

func (f *fakePub) Publish(_ context.Context, subject string, payload []byte) error {
	f.records = append(f.records, pubRecord{subject: subject, payload: string(payload)})
	return nil
}

func scrapeMetrics(h *Handler) string {
	rec := httptest.NewRecorder()
	h.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

func TestHandleSnapshotReadySuccess(t *testing.T) {
	eng := &fakeEngine{}
	pub := &fakePub{}
	h := NewHandler(eng, pub, []string{"/src/db", "/src/media"})

	ticks := []time.Time{
		time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 13, 3, 0, 4, 0, time.UTC),
		time.Date(2026, 12, 13, 3, 0, 4, 0, time.UTC),
	}
	idx := 0
	h.now = func() time.Time {
		t := ticks[idx]
		if idx < len(ticks)-1 {
			idx++
		}
		return t
	}

	if err := h.HandleSnapshotReady(context.Background()); err != nil {
		t.Fatalf("HandleSnapshotReady: %v", err)
	}

	if len(pub.records) != 1 || pub.records[0].subject != SubjectNotifyBackup {
		t.Fatalf("unexpected notifications: %+v", pub.records)
	}
	if !strings.Contains(pub.records[0].payload, "succeeded") {
		t.Fatalf("expected success message, got %s", pub.records[0].payload)
	}

	out := scrapeMetrics(h)
	for _, want := range []string{
		`backup_runs_total{job="tuwunel",status="success"} 1`,
		`backup_runs_total{job="tuwunel",status="failure"} 0`,
		`backup_last_status{job="tuwunel"} 1`,
		`backup_last_duration_seconds{job="tuwunel"} 4`,
		"process_cpu_seconds_total",
		"process_resident_memory_bytes",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("metrics missing %q:\n%s", want, out)
		}
	}
}

func TestHandleSnapshotReadyFailureNotifiesAndTracksMetrics(t *testing.T) {
	eng := &fakeEngine{backupErr: errors.New("s3 access denied")}
	pub := &fakePub{}
	h := NewHandler(eng, pub, []string{"/src/db"})

	if err := h.HandleSnapshotReady(context.Background()); err == nil {
		t.Fatal("expected error on backup failure")
	}

	if len(pub.records) != 1 || pub.records[0].subject != SubjectNotifyBackup {
		t.Fatalf("unexpected notifications: %+v", pub.records)
	}
	if !strings.Contains(pub.records[0].payload, "s3 access denied") {
		t.Fatalf("expected error detail in notification, got %s", pub.records[0].payload)
	}

	out := scrapeMetrics(h)
	if !strings.Contains(out, `backup_runs_total{job="tuwunel",status="failure"} 1`) {
		t.Fatalf("expected failure counter = 1:\n%s", out)
	}
	if !strings.Contains(out, `backup_last_status{job="tuwunel"} 0`) {
		t.Fatalf("expected last status = 0:\n%s", out)
	}
}

func TestParseSchedule(t *testing.T) {
	spec, err := ParseSchedule("0 3 * * *")
	if err != nil || spec.Cron != "0 0 3 * * *" {
		t.Fatalf("5-field cron = (%+v, %v)", spec, err)
	}

	spec, err = ParseSchedule("0 30 4 * * *")
	if err != nil || spec.Cron != "0 30 4 * * *" {
		t.Fatalf("6-field cron = (%+v, %v)", spec, err)
	}

	spec, err = ParseSchedule("@daily")
	if err != nil || spec.Cron != "@daily" {
		t.Fatalf("@daily = (%+v, %v)", spec, err)
	}

	spec, err = ParseSchedule("@every 24h")
	if err != nil || spec.Every != 24*time.Hour {
		t.Fatalf("@every 24h = (%+v, %v)", spec, err)
	}

	for _, bad := range []string{"", "0 3 *", "@every -5s", "@bogus"} {
		if _, err := ParseSchedule(bad); err == nil {
			t.Fatalf("expected error for invalid schedule %q", bad)
		}
	}
}

func TestBackupsStreamConfigKeepsSchedulesAlive(t *testing.T) {
	cfg := BackupsStreamConfig()
	if cfg.MaxAge != 0 {
		t.Fatalf("BACKUPS stream must have MaxAge=0 so schedules never expire, got %v", cfg.MaxAge)
	}
	if cfg.MaxMsgsPerSubject <= 0 {
		t.Fatalf("BACKUPS stream should bound history via MaxMsgsPerSubject, got %d", cfg.MaxMsgsPerSubject)
	}
	if !cfg.AllowMsgSchedules {
		t.Fatal("BACKUPS stream must enable AllowMsgSchedules")
	}
	if !cfg.AllowRollup {
		t.Fatal("BACKUPS stream must enable AllowRollup so schedule updates replace prior schedules")
	}
}
