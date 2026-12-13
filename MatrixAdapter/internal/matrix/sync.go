package matrix

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// RoomEvent is a minimal representation of a Matrix room timeline event.
type RoomEvent struct {
	EventID string
	Sender  string
	Type    string
	Body    string
}

type syncResponse struct {
	NextBatch string `json:"next_batch"`
	Rooms     struct {
		Join map[string]struct {
			Timeline struct {
				Events []struct {
					EventID string `json:"event_id"`
					Sender  string `json:"sender"`
					Type    string `json:"type"`
					Content struct {
						Body string `json:"body"`
					} `json:"content"`
				} `json:"events"`
			} `json:"timeline"`
		} `json:"join"`
	} `json:"rooms"`
}

const syncMinimalFilter = `{"presence":{"types":[]},"account_data":{"types":[]},"room":{"ephemeral":{"types":[]},"account_data":{"types":[]},"state":{"types":[]},"timeline":{"limit":0}}}`

// SyncToken fetches the current /sync `next_batch` token without downloading
// historical timeline events. Call this immediately before sending a command
// so WaitForRoomReply only observes replies sent after the command.
func (c *Client) SyncToken(ctx context.Context) (string, error) {
	q := url.Values{}
	q.Set("timeout", "0")
	q.Set("filter", syncMinimalFilter)

	endpoint := c.homeserverURL + "/_matrix/client/v3/sync?" + q.Encode()
	var resp syncResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return "", fmt.Errorf("matrix: initial sync: %w", err)
	}
	if resp.NextBatch == "" {
		return "", fmt.Errorf("matrix: initial sync returned empty next_batch")
	}
	return resp.NextBatch, nil
}

// WaitForRoomReply long-polls /_matrix/client/v3/sync starting from `since`
// until another user (i.e. not the bot itself) posts an m.room.message event
// in `room`, or until ctx is canceled / times out.
func (c *Client) WaitForRoomReply(ctx context.Context, room, since string) (RoomEvent, error) {
	roomID, err := c.resolveRoomID(ctx, room)
	if err != nil {
		return RoomEvent{}, err
	}
	botID, err := c.whoAmI(ctx)
	if err != nil {
		return RoomEvent{}, err
	}

	next := since
	for {
		if err := ctx.Err(); err != nil {
			return RoomEvent{}, err
		}

		pollMS := 5000
		if deadline, ok := ctx.Deadline(); ok {
			rem := int(time.Until(deadline).Milliseconds())
			if rem <= 0 {
				return RoomEvent{}, context.DeadlineExceeded
			}
			if rem < pollMS {
				pollMS = rem
			}
		}

		q := url.Values{}
		if next != "" {
			q.Set("since", next)
		}
		q.Set("timeout", fmt.Sprintf("%d", pollMS))

		endpoint := c.homeserverURL + "/_matrix/client/v3/sync?" + q.Encode()
		var resp syncResponse
		if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
			if ctx.Err() != nil {
				return RoomEvent{}, ctx.Err()
			}
			return RoomEvent{}, fmt.Errorf("matrix: sync poll: %w", err)
		}

		if resp.NextBatch != "" {
			next = resp.NextBatch
		}

		if joined, ok := resp.Rooms.Join[roomID]; ok {
			for _, ev := range joined.Timeline.Events {
				if ev.Type != "m.room.message" {
					continue
				}
				if ev.Sender == botID {
					continue
				}
				return RoomEvent{
					EventID: ev.EventID,
					Sender:  ev.Sender,
					Type:    ev.Type,
					Body:    ev.Content.Body,
				}, nil
			}
		}
	}
}
