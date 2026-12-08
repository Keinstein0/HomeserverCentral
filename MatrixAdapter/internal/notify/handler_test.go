package notify

import (
	"context"
	"errors"
	"testing"
)

type fakeSender struct {
	lastTarget  string
	lastMessage string
	eventID     string
	err         error
}

func (f *fakeSender) SendMessage(_ context.Context, target, message string) (string, error) {
	f.lastTarget = target
	f.lastMessage = message
	if f.err != nil {
		return "", f.err
	}
	return f.eventID, nil
}

func TestHandleJSONWithExplicitTarget(t *testing.T) {
	sender := &fakeSender{eventID: "$ev1"}
	h := NewHandler(sender, "defaultuser")

	id, err := h.Handle(context.Background(), []byte(`{"target":"@alice:keinstein0.ch","message":"Disk full"}`))
	if err != nil || id != "$ev1" {
		t.Fatalf("Handle() = (%q, %v)", id, err)
	}
	if sender.lastTarget != "@alice:keinstein0.ch" || sender.lastMessage != "Disk full" {
		t.Fatalf("unexpected send: target=%q msg=%q", sender.lastTarget, sender.lastMessage)
	}
}

func TestHandleJSONUsesDefaultTarget(t *testing.T) {
	sender := &fakeSender{eventID: "$ev2"}
	h := NewHandler(sender, "vincent")

	id, err := h.Handle(context.Background(), []byte(`{"message":"Backup done"}`))
	if err != nil || id != "$ev2" {
		t.Fatalf("Handle() = (%q, %v)", id, err)
	}
	if sender.lastTarget != "vincent" || sender.lastMessage != "Backup done" {
		t.Fatalf("unexpected send: target=%q msg=%q", sender.lastTarget, sender.lastMessage)
	}
}

func TestHandlePlainTextUsesDefaultTarget(t *testing.T) {
	sender := &fakeSender{eventID: "$ev3"}
	h := NewHandler(sender, "vincent")

	id, err := h.Handle(context.Background(), []byte("  hello from nats  "))
	if err != nil || id != "$ev3" {
		t.Fatalf("Handle() = (%q, %v)", id, err)
	}
	if sender.lastTarget != "vincent" || sender.lastMessage != "hello from nats" {
		t.Fatalf("unexpected send: target=%q msg=%q", sender.lastTarget, sender.lastMessage)
	}
}

func TestHandleRejectsInvalidPayloads(t *testing.T) {
	cases := []struct {
		name          string
		defaultTarget string
		payload       string
	}{
		{"empty", "vincent", "   "},
		{"broken json", "vincent", `{"message":`},
		{"empty message", "vincent", `{"target":"alice","message":"  "}`},
		{"no target anywhere", "", `{"message":"hello"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(&fakeSender{}, tc.defaultTarget)
			_, err := h.Handle(context.Background(), []byte(tc.payload))
			if !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("expected ErrInvalidPayload, got %v", err)
			}
		})
	}
}

func TestHandlePropagatesSenderError(t *testing.T) {
	want := errors.New("homeserver down")
	h := NewHandler(&fakeSender{err: want}, "vincent")

	_, err := h.Handle(context.Background(), []byte(`{"message":"alert"}`))
	if !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
	if errors.Is(err, ErrInvalidPayload) {
		t.Fatal("transient sender error must not be wrapped as ErrInvalidPayload")
	}
}
