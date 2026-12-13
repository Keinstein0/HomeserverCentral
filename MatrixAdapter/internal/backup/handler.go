// Package backup handles NATS backup trigger events by issuing the hardcoded
// Tuwunel admin-room backup command, waiting for Tuwunel's reply, and emitting
// backup.tuwunel.snapshot_ready (or a failure notification on notify.backup).
package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"homeservercentral/matrixadapter/internal/matrix"
)

const (
	// CommandBackupDatabase is hardcoded so NATS payloads can never inject
	// arbitrary admin commands into Tuwunel's admin room.
	CommandBackupDatabase = "!admin server backup-database"

	SubjectRequested     = "backup.tuwunel.requested"
	SubjectSnapshotReady = "backup.tuwunel.snapshot_ready"
	SubjectNotifyBackup  = "notify.backup"
)

// MatrixClient is the subset of matrix.Client used by the backup handler.
type MatrixClient interface {
	SyncToken(ctx context.Context) (string, error)
	SendToRoom(ctx context.Context, room, message string) (string, error)
	WaitForRoomReply(ctx context.Context, room, since string) (matrix.RoomEvent, error)
}

// Publisher publishes follow-up events back onto NATS.
type Publisher interface {
	Publish(ctx context.Context, subject string, payload []byte) error
}

// SnapshotReadyEvent is emitted on SubjectSnapshotReady once Tuwunel confirms
// its online RocksDB backup has finished.
type SnapshotReadyEvent struct {
	Service     string `json:"service"`
	CompletedAt string `json:"completed_at"`
	Reply       string `json:"reply"`
}

// Handler orchestrates the Tuwunel admin-room backup command flow.
type Handler struct {
	matrix    MatrixClient
	pub       Publisher
	adminRoom string
	now       func() time.Time
}

// NewHandler creates a backup Handler targeting adminRoom (e.g. "!admins:keinstein0.ch").
func NewHandler(mc MatrixClient, pub Publisher, adminRoom string) (*Handler, error) {
	room := strings.TrimSpace(adminRoom)
	if room == "" {
		return nil, errors.New("backup: admin room is required")
	}
	return &Handler{
		matrix:    mc,
		pub:       pub,
		adminRoom: room,
		now:       time.Now,
	}, nil
}

// HandleRequest triggers `!admin server backup-database` in Tuwunel's admin
// room, waits for Tuwunel's reply, and publishes SnapshotReadyEvent on success.
func (h *Handler) HandleRequest(ctx context.Context) error {
	since, err := h.matrix.SyncToken(ctx)
	if err != nil {
		h.notifyFailure(ctx, fmt.Sprintf("Tuwunel backup failed (sync init): %v", err))
		return fmt.Errorf("backup: sync token: %w", err)
	}

	if _, err := h.matrix.SendToRoom(ctx, h.adminRoom, CommandBackupDatabase); err != nil {
		h.notifyFailure(ctx, fmt.Sprintf("Tuwunel backup failed (send command): %v", err))
		return fmt.Errorf("backup: send admin command: %w", err)
	}

	reply, err := h.matrix.WaitForRoomReply(ctx, h.adminRoom, since)
	if err != nil {
		h.notifyFailure(ctx, fmt.Sprintf("Tuwunel backup failed (waiting for reply): %v", err))
		return fmt.Errorf("backup: wait for reply: %w", err)
	}

	if isFailureReply(reply.Body) {
		h.notifyFailure(ctx, fmt.Sprintf("Tuwunel reported backup error: %s", reply.Body))
		return fmt.Errorf("backup: tuwunel reported error: %s", reply.Body)
	}

	ev := SnapshotReadyEvent{
		Service:     "tuwunel",
		CompletedAt: h.now().UTC().Format(time.RFC3339),
		Reply:       reply.Body,
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("backup: marshal snapshot_ready: %w", err)
	}

	if err := h.pub.Publish(ctx, SubjectSnapshotReady, raw); err != nil {
		return fmt.Errorf("backup: publish %s: %w", SubjectSnapshotReady, err)
	}
	return nil
}

func (h *Handler) notifyFailure(ctx context.Context, msg string) {
	if h.pub == nil {
		return
	}
	payload, err := json.Marshal(map[string]string{"message": msg})
	if err != nil {
		return
	}
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = h.pub.Publish(notifyCtx, SubjectNotifyBackup, payload)
}

func isFailureReply(body string) bool {
	lower := strings.ToLower(body)
	for _, kw := range []string{
		"error",
		"failed",
		"cannot",
		"permission denied",
		"not configured",
		"invalid",
	} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}
