package backup

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"homeservercentral/matrixadapter/internal/matrix"
)

type fakeMatrix struct {
	syncToken string
	syncErr   error
	sentRoom  string
	sentMsg   string
	sendErr   error
	reply     matrix.RoomEvent
	replyErr  error
}

func (f *fakeMatrix) SyncToken(_ context.Context) (string, error) {
	return f.syncToken, f.syncErr
}

func (f *fakeMatrix) SendToRoom(_ context.Context, room, msg string) (string, error) {
	f.sentRoom = room
	f.sentMsg = msg
	return "$cmd", f.sendErr
}

func (f *fakeMatrix) WaitForRoomReply(_ context.Context, _, _ string) (matrix.RoomEvent, error) {
	return f.reply, f.replyErr
}

type publishedMsg struct {
	subject string
	payload []byte
}

type fakePublisher struct {
	msgs []publishedMsg
	err  error
}

func (f *fakePublisher) Publish(_ context.Context, subject string, payload []byte) error {
	if f.err != nil {
		return f.err
	}
	f.msgs = append(f.msgs, publishedMsg{subject: subject, payload: payload})
	return nil
}

func TestHandleRequestSuccess(t *testing.T) {
	mc := &fakeMatrix{
		syncToken: "s1",
		reply: matrix.RoomEvent{
			EventID: "$r1",
			Sender:  "@tuwunel:keinstein0.ch",
			Body:    "Database backup created successfully",
		},
	}
	pub := &fakePublisher{}

	h, err := NewHandler(mc, pub, "!admins:keinstein0.ch")
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	h.now = func() time.Time { return time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC) }

	if err := h.HandleRequest(context.Background()); err != nil {
		t.Fatalf("HandleRequest: %v", err)
	}

	if mc.sentRoom != "!admins:keinstein0.ch" || mc.sentMsg != CommandBackupDatabase {
		t.Fatalf("unexpected send: room=%q msg=%q", mc.sentRoom, mc.sentMsg)
	}
	if len(pub.msgs) != 1 || pub.msgs[0].subject != SubjectSnapshotReady {
		t.Fatalf("unexpected published messages: %+v", pub.msgs)
	}

	var ev SnapshotReadyEvent
	if err := json.Unmarshal(pub.msgs[0].payload, &ev); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if ev.Service != "tuwunel" || ev.CompletedAt != "2026-12-13T03:00:00Z" || ev.Reply != "Database backup created successfully" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

func TestHandleRequestTuwunelErrorReplyNotifiesAndFails(t *testing.T) {
	mc := &fakeMatrix{
		syncToken: "s1",
		reply: matrix.RoomEvent{
			EventID: "$r2",
			Sender:  "@tuwunel:keinstein0.ch",
			Body:    "Error: database_backup_path is not configured",
		},
	}
	pub := &fakePublisher{}

	h, _ := NewHandler(mc, pub, "!admins:keinstein0.ch")
	err := h.HandleRequest(context.Background())
	if err == nil {
		t.Fatal("expected error when Tuwunel reports failure")
	}

	if len(pub.msgs) != 1 || pub.msgs[0].subject != SubjectNotifyBackup {
		t.Fatalf("expected failure alert on %s, got %+v", SubjectNotifyBackup, pub.msgs)
	}
	if !strings.Contains(string(pub.msgs[0].payload), "database_backup_path") {
		t.Fatalf("expected Tuwunel error details in alert payload, got %s", pub.msgs[0].payload)
	}
}

func TestHandleRequestTimeoutNotifiesAndFails(t *testing.T) {
	mc := &fakeMatrix{
		syncToken: "s1",
		replyErr:  context.DeadlineExceeded,
	}
	pub := &fakePublisher{}

	h, _ := NewHandler(mc, pub, "!admins:keinstein0.ch")
	err := h.HandleRequest(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if len(pub.msgs) != 1 || pub.msgs[0].subject != SubjectNotifyBackup {
		t.Fatalf("expected failure alert on %s, got %+v", SubjectNotifyBackup, pub.msgs)
	}
}

func TestNewHandlerRequiresAdminRoom(t *testing.T) {
	if _, err := NewHandler(&fakeMatrix{}, &fakePublisher{}, "  "); err == nil {
		t.Fatal("expected error when adminRoom is empty")
	}
}
