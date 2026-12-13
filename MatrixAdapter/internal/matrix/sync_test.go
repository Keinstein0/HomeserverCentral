package matrix

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSyncTokenAndWaitForRoomReply(t *testing.T) {
	var syncCalls int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_matrix/client/v3/account/whoami":
			_ = json.NewEncoder(w).Encode(map[string]string{"user_id": "@adapter-bot:keinstein0.ch"})

		case "/_matrix/client/v3/sync":
			syncCalls++
			since := r.URL.Query().Get("since")
			switch since {
			case "":
				_ = json.NewEncoder(w).Encode(map[string]any{"next_batch": "s1"})
			case "s1":
				// First poll only echoes the bot's own command; must be ignored.
				_ = json.NewEncoder(w).Encode(map[string]any{
					"next_batch": "s2",
					"rooms": map[string]any{
						"join": map[string]any{
							"!admins:keinstein0.ch": map[string]any{
								"timeline": map[string]any{
									"events": []map[string]any{
										{
											"event_id": "$cmd",
											"sender":   "@adapter-bot:keinstein0.ch",
											"type":     "m.room.message",
											"content":  map[string]string{"body": "!admin server backup-database"},
										},
									},
								},
							},
						},
					},
				})
			default:
				// Second poll delivers Tuwunel's reply.
				_ = json.NewEncoder(w).Encode(map[string]any{
					"next_batch": "s3",
					"rooms": map[string]any{
						"join": map[string]any{
							"!admins:keinstein0.ch": map[string]any{
								"timeline": map[string]any{
									"events": []map[string]any{
										{
											"event_id": "$reply",
											"sender":   "@tuwunel:keinstein0.ch",
											"type":     "m.room.message",
											"content":  map[string]string{"body": "Database backup created successfully"},
										},
									},
								},
							},
						},
					},
				})
			}

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := NewClient(Config{
		HomeserverURL: srv.URL,
		AccessToken:   "tok",
		ServerName:    "keinstein0.ch",
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	token, err := c.SyncToken(ctx)
	if err != nil || token != "s1" {
		t.Fatalf("SyncToken() = (%q, %v)", token, err)
	}

	ev, err := c.WaitForRoomReply(ctx, "!admins:keinstein0.ch", token)
	if err != nil {
		t.Fatalf("WaitForRoomReply: %v", err)
	}
	if ev.EventID != "$reply" || ev.Sender != "@tuwunel:keinstein0.ch" || ev.Body != "Database backup created successfully" {
		t.Fatalf("unexpected reply event: %+v", ev)
	}
	if syncCalls != 3 {
		t.Fatalf("expected 3 /sync calls (initial + bot echo + reply), got %d", syncCalls)
	}
}
