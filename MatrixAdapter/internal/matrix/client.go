// Package matrix provides a lightweight, dependency-free Matrix Client-Server
// API v3 client for sending messages to rooms and users (DMs).
package matrix

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Client talks to a Matrix homeserver (such as Tuwunel) using a bot access token.
type Client struct {
	homeserverURL string
	accessToken   string
	serverName    string
	httpClient    *http.Client

	mu         sync.Mutex
	botUserID  string
	aliasCache map[string]string
	dmRooms    map[string]string
}

// Config configures a Matrix Client.
type Config struct {
	// HomeserverURL is the base URL of the homeserver (e.g. "http://tuwunel:8008").
	HomeserverURL string
	// AccessToken is the Matrix bearer access token for the bot account.
	AccessToken string
	// ServerName is used to expand bare usernames (e.g. "alice" -> "@alice:keinstein0.ch").
	ServerName string
	// HTTPClient is optional; defaults to a client with a 10s timeout.
	HTTPClient *http.Client
}

// NewClient constructs a Matrix Client from cfg.
func NewClient(cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.HomeserverURL), "/")
	if base == "" {
		return nil, errors.New("matrix: homeserver URL is required")
	}
	if strings.TrimSpace(cfg.AccessToken) == "" {
		return nil, errors.New("matrix: access token is required")
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	return &Client{
		homeserverURL: base,
		accessToken:   cfg.AccessToken,
		serverName:    strings.TrimSpace(cfg.ServerName),
		httpClient:    httpClient,
		aliasCache:    make(map[string]string),
		dmRooms:       make(map[string]string),
	}, nil
}

// NormalizeUserID expands a bare localpart ("alice") into a full Matrix user ID
// ("@alice:<serverName>"). Full Matrix user IDs ("@alice:example.com") are
// returned unchanged.
func (c *Client) NormalizeUserID(user string) (string, error) {
	u := strings.TrimSpace(user)
	if u == "" {
		return "", errors.New("matrix: recipient user is empty")
	}
	if strings.HasPrefix(u, "@") {
		return u, nil
	}
	if c.serverName == "" {
		return "", fmt.Errorf("matrix: bare username %q given without ServerName configured", u)
	}
	return "@" + u + ":" + c.serverName, nil
}

// SendMessage sends a plain-text message to either a room (when target starts
// with '!' for a room ID or '#' for a room alias) or a user via DM (when target
// is a Matrix user ID like "@alice:keinstein0.ch" or bare username like "alice").
func (c *Client) SendMessage(ctx context.Context, target, message string) (string, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		return "", errors.New("matrix: target is empty")
	}
	if strings.HasPrefix(t, "!") || strings.HasPrefix(t, "#") {
		return c.SendToRoom(ctx, t, message)
	}
	return c.SendToUser(ctx, t, message)
}

// SendToUser sends a plain-text DM to the given Matrix username or full user ID.
// It reuses an existing DM room tracked in the bot's m.direct account data, or
// creates a new private DM room and records it in m.direct so future restarts
// reuse the same room instead of re-inviting the user.
func (c *Client) SendToUser(ctx context.Context, user, message string) (string, error) {
	userID, err := c.NormalizeUserID(user)
	if err != nil {
		return "", err
	}

	roomID, err := c.ensureDMRoom(ctx, userID)
	if err != nil {
		return "", err
	}
	return c.SendToRoom(ctx, roomID, message)
}

// SendToRoom sends a plain-text m.room.message event to a room ID ("!...") or
// room alias ("#..."), returning the created Matrix event ID.
func (c *Client) SendToRoom(ctx context.Context, room, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("matrix: message body is empty")
	}

	roomID, err := c.resolveRoomID(ctx, room)
	if err != nil {
		return "", err
	}

	txnID, err := newTxnID()
	if err != nil {
		return "", fmt.Errorf("matrix: generate txn id: %w", err)
	}

	endpoint := fmt.Sprintf(
		"%s/_matrix/client/v3/rooms/%s/send/m.room.message/%s",
		c.homeserverURL,
		url.PathEscape(roomID),
		url.PathEscape(txnID),
	)
	payload := map[string]string{
		"msgtype": "m.text",
		"body":    message,
	}

	var resp struct {
		EventID string `json:"event_id"`
	}
	if err := c.doJSON(ctx, http.MethodPut, endpoint, payload, &resp); err != nil {
		return "", fmt.Errorf("matrix: send message to %s: %w", roomID, err)
	}
	return resp.EventID, nil
}

func (c *Client) resolveRoomID(ctx context.Context, room string) (string, error) {
	r := strings.TrimSpace(room)
	if r == "" {
		return "", errors.New("matrix: room is empty")
	}
	if strings.HasPrefix(r, "!") {
		return r, nil
	}
	if !strings.HasPrefix(r, "#") {
		return "", fmt.Errorf("matrix: invalid room identifier %q (must start with ! or #)", r)
	}

	c.mu.Lock()
	if cached, ok := c.aliasCache[r]; ok {
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()

	endpoint := fmt.Sprintf(
		"%s/_matrix/client/v3/directory/room/%s",
		c.homeserverURL,
		url.PathEscape(r),
	)
	var resp struct {
		RoomID string `json:"room_id"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return "", fmt.Errorf("matrix: resolve alias %s: %w", r, err)
	}
	if resp.RoomID == "" {
		return "", fmt.Errorf("matrix: empty room_id for alias %s", r)
	}

	c.mu.Lock()
	c.aliasCache[r] = resp.RoomID
	c.mu.Unlock()
	return resp.RoomID, nil
}

func (c *Client) ensureDMRoom(ctx context.Context, userID string) (string, error) {
	c.mu.Lock()
	if cached, ok := c.dmRooms[userID]; ok {
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()

	botID, err := c.whoAmI(ctx)
	if err != nil {
		return "", err
	}

	direct, err := c.getDirectRooms(ctx, botID)
	if err != nil {
		return "", err
	}
	if rooms := direct[userID]; len(rooms) > 0 && rooms[0] != "" {
		roomID := rooms[0]
		c.mu.Lock()
		c.dmRooms[userID] = roomID
		c.mu.Unlock()
		return roomID, nil
	}

	// No existing DM room recorded for this user: create a private unencrypted
	// DM room and persist the mapping in m.direct account data.
	createEndpoint := c.homeserverURL + "/_matrix/client/v3/createRoom"
	createBody := map[string]any{
		"is_direct": true,
		"invite":    []string{userID},
		"preset":    "private_chat",
	}
	var created struct {
		RoomID string `json:"room_id"`
	}
	if err := c.doJSON(ctx, http.MethodPost, createEndpoint, createBody, &created); err != nil {
		return "", fmt.Errorf("matrix: create DM room for %s: %w", userID, err)
	}
	if created.RoomID == "" {
		return "", fmt.Errorf("matrix: createRoom returned empty room_id for %s", userID)
	}

	direct[userID] = append([]string{created.RoomID}, direct[userID]...)
	if err := c.setDirectRooms(ctx, botID, direct); err != nil {
		return "", err
	}

	c.mu.Lock()
	c.dmRooms[userID] = created.RoomID
	c.mu.Unlock()
	return created.RoomID, nil
}

func (c *Client) whoAmI(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.botUserID != "" {
		id := c.botUserID
		c.mu.Unlock()
		return id, nil
	}
	c.mu.Unlock()

	endpoint := c.homeserverURL + "/_matrix/client/v3/account/whoami"
	var resp struct {
		UserID string `json:"user_id"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return "", fmt.Errorf("matrix: whoami: %w", err)
	}
	if resp.UserID == "" {
		return "", errors.New("matrix: whoami returned empty user_id")
	}

	c.mu.Lock()
	c.botUserID = resp.UserID
	c.mu.Unlock()
	return resp.UserID, nil
}

func (c *Client) getDirectRooms(ctx context.Context, botID string) (map[string][]string, error) {
	endpoint := fmt.Sprintf(
		"%s/_matrix/client/v3/user/%s/account_data/m.direct",
		c.homeserverURL,
		url.PathEscape(botID),
	)
	direct := make(map[string][]string)
	err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &direct)
	if err != nil {
		var statusErr *APIError
		if errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusNotFound {
			return direct, nil
		}
		return nil, fmt.Errorf("matrix: get m.direct: %w", err)
	}
	return direct, nil
}

func (c *Client) setDirectRooms(ctx context.Context, botID string, direct map[string][]string) error {
	endpoint := fmt.Sprintf(
		"%s/_matrix/client/v3/user/%s/account_data/m.direct",
		c.homeserverURL,
		url.PathEscape(botID),
	)
	if err := c.doJSON(ctx, http.MethodPut, endpoint, direct, nil); err != nil {
		return fmt.Errorf("matrix: update m.direct: %w", err)
	}
	return nil
}

// APIError represents a non-2xx HTTP response from the Matrix homeserver.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("homeserver returned HTTP %d: %s", e.StatusCode, e.Body)
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, reqBody, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(respBytes)),
		}
	}

	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func newTxnID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("ma-%d-%s", time.Now().UnixMilli(), hex.EncodeToString(b[:])), nil
}
