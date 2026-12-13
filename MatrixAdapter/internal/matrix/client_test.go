package matrix

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewClientValidation(t *testing.T) {
	if _, err := NewClient(Config{AccessToken: "tok"}); err == nil {
		t.Fatal("expected error when HomeserverURL is empty")
	}
	if _, err := NewClient(Config{HomeserverURL: "http://tuwunel:8008"}); err == nil {
		t.Fatal("expected error when AccessToken is empty")
	}
}

func TestNormalizeUserID(t *testing.T) {
	c, err := NewClient(Config{
		HomeserverURL: "http://tuwunel:8008",
		AccessToken:   "tok",
		ServerName:    "keinstein0.ch",
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	got, err := c.NormalizeUserID("alice")
	if err != nil || got != "@alice:keinstein0.ch" {
		t.Fatalf("NormalizeUserID(alice) = (%q, %v)", got, err)
	}

	got, err = c.NormalizeUserID("@bob:other.org")
	if err != nil || got != "@bob:other.org" {
		t.Fatalf("NormalizeUserID(@bob:other.org) = (%q, %v)", got, err)
	}

	if _, err := c.NormalizeUserID("   "); err == nil {
		t.Fatal("expected error for empty username")
	}
}

func TestSendToRoomByIDAndAlias(t *testing.T) {
	var resolvedAlias int
	var sentBodies []string
	var sentRooms []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/_matrix/client/v3/directory/room/"):
			resolvedAlias++
			_ = json.NewEncoder(w).Encode(map[string]string{"room_id": "!admins:keinstein0.ch"})

		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/send/m.room.message/"):
			rest := strings.TrimPrefix(r.URL.Path, "/_matrix/client/v3/rooms/")
			roomID := strings.SplitN(rest, "/send/", 2)[0]
			sentRooms = append(sentRooms, roomID)

			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body["msgtype"] != "m.text" {
				http.Error(w, "bad msgtype", http.StatusBadRequest)
				return
			}
			sentBodies = append(sentBodies, body["body"])
			_ = json.NewEncoder(w).Encode(map[string]string{"event_id": "$evt1"})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := NewClient(Config{
		HomeserverURL: srv.URL,
		AccessToken:   "secret-token",
		ServerName:    "keinstein0.ch",
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	// Send by alias twice -> alias resolution should be cached after first call.
	evID, err := c.SendMessage(context.Background(), "#admins:keinstein0.ch", "!admin server backup-database")
	if err != nil || evID != "$evt1" {
		t.Fatalf("SendMessage(alias) = (%q, %v)", evID, err)
	}
	if _, err := c.SendToRoom(context.Background(), "#admins:keinstein0.ch", "second"); err != nil {
		t.Fatalf("SendToRoom(alias second): %v", err)
	}
	if resolvedAlias != 1 {
		t.Fatalf("expected alias lookup to be cached (1 call), got %d", resolvedAlias)
	}

	// Send directly by room ID.
	if _, err := c.SendMessage(context.Background(), "!direct:keinstein0.ch", "hello room"); err != nil {
		t.Fatalf("SendMessage(roomID): %v", err)
	}

	if len(sentBodies) != 3 || sentBodies[0] != "!admin server backup-database" || sentRooms[2] != "!direct:keinstein0.ch" {
		t.Fatalf("unexpected sends: rooms=%v bodies=%v", sentRooms, sentBodies)
	}
}

func TestSendToUserCreatesAndReusesDMRoom(t *testing.T) {
	var createCalls int
	var directData map[string][]string
	var lastMsg string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/_matrix/client/v3/account/whoami":
			_ = json.NewEncoder(w).Encode(map[string]string{"user_id": "@bot:keinstein0.ch"})

		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/account_data/m.direct"):
			if directData == nil {
				http.Error(w, `{"errcode":"M_NOT_FOUND"}`, http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(directData)

		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/account_data/m.direct"):
			if err := json.NewDecoder(r.Body).Decode(&directData); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte("{}"))

		case r.Method == http.MethodPost && r.URL.Path == "/_matrix/client/v3/createRoom":
			createCalls++
			var req struct {
				IsDirect bool     `json:"is_direct"`
				Invite   []string `json:"invite"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if !req.IsDirect || len(req.Invite) != 1 || req.Invite[0] != "@vincent:keinstein0.ch" {
				http.Error(w, "unexpected createRoom payload", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"room_id": "!dm1:keinstein0.ch"})

		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/send/m.room.message/"):
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastMsg = body["body"]
			_ = json.NewEncoder(w).Encode(map[string]string{"event_id": "$evdm"})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := NewClient(Config{
		HomeserverURL: srv.URL,
		AccessToken:   "bot-token",
		ServerName:    "keinstein0.ch",
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	// First DM creates the room and saves m.direct.
	evID, err := c.SendMessage(context.Background(), "vincent", "Backup completed")
	if err != nil || evID != "$evdm" {
		t.Fatalf("first SendMessage: (%q, %v)", evID, err)
	}
	if createCalls != 1 {
		t.Fatalf("expected 1 createRoom call, got %d", createCalls)
	}
	if lastMsg != "Backup completed" {
		t.Fatalf("unexpected message body: %q", lastMsg)
	}

	// Second DM reuses in-memory cache (no new room created).
	if _, err := c.SendToUser(context.Background(), "@vincent:keinstein0.ch", "Second alert"); err != nil {
		t.Fatalf("second SendToUser: %v", err)
	}
	if createCalls != 1 {
		t.Fatalf("expected createRoom still 1, got %d", createCalls)
	}

	// A brand-new Client (simulating container restart) reuses m.direct from the server.
	c2, err := NewClient(Config{
		HomeserverURL: srv.URL,
		AccessToken:   "bot-token",
		ServerName:    "keinstein0.ch",
	})
	if err != nil {
		t.Fatalf("NewClient c2: %v", err)
	}
	if _, err := c2.SendToUser(context.Background(), "vincent", "After restart"); err != nil {
		t.Fatalf("c2 SendToUser: %v", err)
	}
	if createCalls != 1 {
		t.Fatalf("expected restart to reuse m.direct room (createCalls=1), got %d", createCalls)
	}
}

func TestSendToRoomRejectsEmptyMessage(t *testing.T) {
	c, _ := NewClient(Config{HomeserverURL: "http://tuwunel:8008", AccessToken: "tok"})
	if _, err := c.SendToRoom(context.Background(), "!r:example.com", "   "); err == nil {
		t.Fatal("expected error for blank message")
	}
}
