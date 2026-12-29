package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// BackupsStreamConfig returns the shared JetStream configuration for the
// BACKUPS stream (must match MatrixAdapter's stream configuration).
//
// MaxAge is intentionally 0 (unlimited): NATS 2.14 stores recurring schedules
// (schedules.backup.tuwunel) as regular messages inside this stream, so a
// stream-wide MaxAge would silently evict the schedule itself and stop backups.
// History is bounded via MaxMsgsPerSubject instead.
func BackupsStreamConfig() jetstream.StreamConfig {
	return jetstream.StreamConfig{
		Name:              StreamBackups,
		Subjects:          []string{"backup.>", "schedules.backup.>"},
		Storage:           jetstream.FileStorage,
		MaxMsgsPerSubject: 50,
		AllowMsgSchedules: true,
		AllowRollup:       true,
	}
}

// ScheduleSpec represents a parsed NATS 2.14 schedule expression.
type ScheduleSpec struct {
	Every time.Duration // non-zero for "@every <duration>"
	Cron  string        // non-empty for 6-field cron or predefined "@daily" etc.
}

// ParseSchedule validates and normalizes a schedule string for NATS 2.14.
// Supports:
//   - "@every <duration>" (e.g. "@every 24h")
//   - Predefined aliases ("@hourly", "@daily", "@weekly", "@monthly", "@yearly")
//   - Standard 5-field cron ("0 3 * * *") -> normalized to 6-field ("0 0 3 * * *")
//   - 6-field cron ("0 0 3 * * *")
func ParseSchedule(expr string) (ScheduleSpec, error) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return ScheduleSpec{}, fmt.Errorf("schedule expression is empty")
	}

	if strings.HasPrefix(s, "@every ") {
		rawDur := strings.TrimSpace(strings.TrimPrefix(s, "@every "))
		d, err := time.ParseDuration(rawDur)
		if err != nil || d <= 0 {
			return ScheduleSpec{}, fmt.Errorf("invalid @every duration %q", rawDur)
		}
		return ScheduleSpec{Every: d}, nil
	}

	if strings.HasPrefix(s, "@") {
		switch s {
		case jetstream.ScheduleHourly, jetstream.ScheduleDaily,
			jetstream.ScheduleWeekly, jetstream.ScheduleMonthly, jetstream.ScheduleYearly:
			return ScheduleSpec{Cron: s}, nil
		default:
			return ScheduleSpec{}, fmt.Errorf("unsupported schedule macro %q", s)
		}
	}

	fields := strings.Fields(s)
	switch len(fields) {
	case 5:
		return ScheduleSpec{Cron: "0 " + strings.Join(fields, " ")}, nil
	case 6:
		return ScheduleSpec{Cron: strings.Join(fields, " ")}, nil
	default:
		return ScheduleSpec{}, fmt.Errorf("cron expression must have 5 or 6 fields, got %d (%q)", len(fields), s)
	}
}

// RegisterTuwunelSchedule ensures the BACKUPS stream exists with message
// scheduling enabled and publishes the recurring schedule targeting
// backup.tuwunel.requested.
func RegisterTuwunelSchedule(ctx context.Context, js jetstream.JetStream, expr, tz string) error {
	spec, err := ParseSchedule(expr)
	if err != nil {
		return err
	}

	if _, err := js.CreateOrUpdateStream(ctx, BackupsStreamConfig()); err != nil {
		return fmt.Errorf("ensure %s stream: %w", StreamBackups, err)
	}

	opts := []jetstream.PublishOpt{
		jetstream.WithScheduleTarget(SubjectBackupRequested),
	}
	if spec.Every > 0 {
		opts = append(opts, jetstream.WithScheduleEvery(spec.Every))
	} else {
		opts = append(opts, jetstream.WithScheduleCron(spec.Cron))
		if trimmedTZ := strings.TrimSpace(tz); trimmedTZ != "" {
			opts = append(opts, jetstream.WithScheduleTimeZone(trimmedTZ))
		}
	}

	// Roll up the schedule subject so restarts/redeploys atomically replace
	// any prior schedule instead of stacking duplicate cron triggers.
	msg := &nats.Msg{
		Subject: SubjectScheduleTuwunel,
		Header: nats.Header{
			jetstream.MsgRollup: {jetstream.MsgRollupSubject},
		},
		Data: []byte("{}"),
	}
	if _, err := js.PublishMsg(ctx, msg, opts...); err != nil {
		return fmt.Errorf("publish schedule %s: %w", SubjectScheduleTuwunel, err)
	}
	return nil
}
