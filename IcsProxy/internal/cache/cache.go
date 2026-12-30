package cache

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	// MaxFeedBytes caps upstream response sizes to keep memory bounded on
	// resource-constrained hosts.
	MaxFeedBytes = 10 << 20 // 10 MiB

	userAgent = "HomeserverCentral-IcsProxy/1.0"
)

// LookupState classifies how a Get call was satisfied.
type LookupState string

const (
	StateFresh LookupState = "fresh"
	StateMiss  LookupState = "miss"
	StateStale LookupState = "stale"
)

// Fetcher retrieves raw calendar bytes from an upstream URL.
type Fetcher func(ctx context.Context, url string) ([]byte, error)

// Result describes the outcome of a cache lookup / refresh.
type Result struct {
	Data          []byte
	State         LookupState
	Fetched       bool
	FetchDuration time.Duration
	FetchedAt     time.Time
	FetchErr      error
}

// FeedCache caches raw upstream feed payloads in memory with a fixed TTL,
// coalesces concurrent refreshes per key, and falls back to stale entries
// when an upstream refresh fails.
type FeedCache struct {
	ttl          time.Duration
	fetchTimeout time.Duration
	fetcher      Fetcher
	now          func() time.Time

	mu       sync.Mutex
	entries  map[string]entry
	inflight map[string]*call
}

type entry struct {
	data      []byte
	fetchedAt time.Time
}

type call struct {
	done chan struct{}
	res  Result
	err  error
}

// Option customizes a FeedCache instance (primarily for testing).
type Option func(*FeedCache)

// WithClock overrides the clock used for TTL checks and timestamps.
func WithClock(now func() time.Time) Option {
	return func(c *FeedCache) {
		if now != nil {
			c.now = now
		}
	}
}

// WithFetchTimeout sets the per-refresh timeout applied to coalesced upstream fetches.
func WithFetchTimeout(d time.Duration) Option {
	return func(c *FeedCache) {
		if d > 0 {
			c.fetchTimeout = d
		}
	}
}

// New creates a FeedCache with the given TTL and upstream fetcher.
func New(ttl time.Duration, fetcher Fetcher, opts ...Option) *FeedCache {
	c := &FeedCache{
		ttl:          ttl,
		fetchTimeout: 10 * time.Second,
		fetcher:      fetcher,
		now:          time.Now,
		entries:      make(map[string]entry),
		inflight:     make(map[string]*call),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// NewHTTPFetcher returns a Fetcher backed by net/http with bounded timeout and body size.
func NewHTTPFetcher(timeout time.Duration) Fetcher {
	client := &http.Client{Timeout: timeout}
	return func(ctx context.Context, feedURL string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build upstream request: %w", err)
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "text/calendar, */*;q=0.8")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("upstream fetch failed: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return nil, fmt.Errorf("upstream returned HTTP %d", resp.StatusCode)
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeedBytes+1))
		if err != nil {
			return nil, fmt.Errorf("read upstream body: %w", err)
		}
		if len(body) > MaxFeedBytes {
			return nil, fmt.Errorf("upstream feed exceeded %d byte limit", MaxFeedBytes)
		}
		return body, nil
	}
}

// Get returns the cached feed for key if still within TTL; otherwise it
// refreshes from feedURL (coalescing concurrent callers for the same key).
// If the upstream fetch fails and a stale cached entry exists, Get returns
// the stale entry with State == StateStale, FetchErr != nil, and a nil error.
// If no cached entry exists and the fetch fails, Get returns a non-nil error.
func (c *FeedCache) Get(ctx context.Context, key, feedURL string) (Result, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok && c.now().Sub(e.fetchedAt) < c.ttl {
		res := Result{
			Data:      e.data,
			State:     StateFresh,
			FetchedAt: e.fetchedAt,
		}
		c.mu.Unlock()
		return res, nil
	}

	if existing, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		return waitCall(ctx, existing)
	}

	in := &call{done: make(chan struct{})}
	c.inflight[key] = in
	c.mu.Unlock()

	// Run the shared fetch with a detached timeout context so one caller
	// canceling its HTTP request does not abort the refresh for other waiters.
	go func() {
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.fetchTimeout)
		defer cancel()

		start := c.now()
		data, err := c.fetcher(fetchCtx, feedURL)
		dur := c.now().Sub(start)
		if dur < 0 {
			dur = 0
		}

		c.mu.Lock()
		defer func() {
			delete(c.inflight, key)
			close(in.done)
			c.mu.Unlock()
		}()

		if err == nil {
			fetchedAt := c.now()
			c.entries[key] = entry{data: data, fetchedAt: fetchedAt}
			in.res = Result{
				Data:          data,
				State:         StateMiss,
				Fetched:       true,
				FetchDuration: dur,
				FetchedAt:     fetchedAt,
			}
			in.err = nil
			return
		}

		if stale, ok := c.entries[key]; ok {
			in.res = Result{
				Data:          stale.data,
				State:         StateStale,
				Fetched:       true,
				FetchDuration: dur,
				FetchedAt:     stale.fetchedAt,
				FetchErr:      err,
			}
			in.err = nil
			return
		}

		in.res = Result{
			State:         StateMiss,
			Fetched:       true,
			FetchDuration: dur,
			FetchErr:      err,
		}
		in.err = err
	}()

	return waitCall(ctx, in)
}

func waitCall(ctx context.Context, in *call) (Result, error) {
	select {
	case <-in.done:
		return in.res, in.err
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
}
