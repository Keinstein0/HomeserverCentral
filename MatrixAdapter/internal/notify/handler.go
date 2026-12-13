// Package notify parses NATS notification events and dispatches them through a
// Matrix message sender.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidPayload indicates a malformed or incomplete notification event that
// should not be retried by JetStream.
var ErrInvalidPayload = errors.New("notify: invalid payload")

// Sender abstracts the Matrix client's SendMessage method for unit testing.
type Sender interface {
	SendMessage(ctx context.Context, target, message string) (string, error)
}

// Event is the JSON payload expected on NATS `notify` / `notify.>` subjects.
// If Target is omitted, the handler falls back to DefaultTarget.
type Event struct {
	Target  string `json:"target,omitempty"`
	Message string `json:"message"`
}

// Handler translates raw NATS message payloads into Matrix messages.
type Handler struct {
	sender        Sender
	defaultTarget string
}

// NewHandler creates a notify Handler. defaultTarget is used whenever an event
// omits an explicit target (may be empty if every caller supplies a target).
func NewHandler(sender Sender, defaultTarget string) *Handler {
	return &Handler{
		sender:        sender,
		defaultTarget: strings.TrimSpace(defaultTarget),
	}
}

// ParseEvent decodes raw NATS bytes into an Event. JSON objects are parsed as
// Event; non-JSON plain text is accepted as a convenience message sent to the
// default target (useful for quick manual `nats pub notify "hello"` tests).
func (h *Handler) ParseEvent(raw []byte) (Event, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Event{}, fmt.Errorf("%w: empty payload", ErrInvalidPayload)
	}

	var ev Event
	if trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &ev); err != nil {
			return Event{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
		}
	} else {
		ev.Message = string(trimmed)
	}

	ev.Target = strings.TrimSpace(ev.Target)
	if ev.Target == "" {
		ev.Target = h.defaultTarget
	}
	ev.Message = strings.TrimSpace(ev.Message)

	if ev.Message == "" {
		return Event{}, fmt.Errorf("%w: message is empty", ErrInvalidPayload)
	}
	if ev.Target == "" {
		return Event{}, fmt.Errorf("%w: no target specified and no DEFAULT_NOTIFY_TARGET set", ErrInvalidPayload)
	}
	return ev, nil
}

// Handle parses raw bytes and sends the resulting Matrix message, returning the
// Matrix event ID on success.
func (h *Handler) Handle(ctx context.Context, raw []byte) (string, error) {
	ev, err := h.ParseEvent(raw)
	if err != nil {
		return "", err
	}
	return h.sender.SendMessage(ctx, ev.Target, ev.Message)
}
