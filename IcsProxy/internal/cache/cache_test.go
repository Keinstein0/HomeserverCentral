package cache

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFeedCacheHitAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(d)
	}

	var calls atomic.Int32
	fetcher := func(_ context.Context, _ string) ([]byte, error) {
		n := calls.Add(1)
		return []byte("v" + string(rune('0'+n))), nil
	}

	fc := New(10*time.Minute, fetcher, WithClock(clock))

	// Cold miss -> fetches v1.
	res, err := fc.Get(context.Background(), "trello", "https://example.test/trello.ics")
	if err != nil {
		t.Fatalf("cold get error: %v", err)
	}
	if string(res.Data) != "v1" || res.State != StateMiss || !res.Fetched {
		t.Fatalf("cold get = %+v, want data=v1 state=miss fetched=true", res)
	}

	// Within TTL -> fresh hit, no upstream call.
	advance(9 * time.Minute)
	res, err = fc.Get(context.Background(), "trello", "https://example.test/trello.ics")
	if err != nil {
		t.Fatalf("fresh get error: %v", err)
	}
	if string(res.Data) != "v1" || res.State != StateFresh || res.Fetched {
		t.Fatalf("fresh get = %+v, want data=v1 state=fresh fetched=false", res)
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}

	// After TTL -> miss and refresh to v2.
	advance(2 * time.Minute)
	res, err = fc.Get(context.Background(), "trello", "https://example.test/trello.ics")
	if err != nil {
		t.Fatalf("expired get error: %v", err)
	}
	if string(res.Data) != "v2" || res.State != StateMiss || !res.Fetched {
		t.Fatalf("expired get = %+v, want data=v2 state=miss fetched=true", res)
	}
	if calls.Load() != 2 {
		t.Fatalf("upstream calls = %d, want 2", calls.Load())
	}
}

func TestFeedCacheStaleOnErrorAndColdFailure(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(d)
	}

	var shouldFail atomic.Bool
	shouldFail.Store(true)
	upstreamErr := errors.New("upstream 503")

	fetcher := func(_ context.Context, _ string) ([]byte, error) {
		if shouldFail.Load() {
			return nil, upstreamErr
		}
		return []byte("good-ics"), nil
	}

	fc := New(5*time.Minute, fetcher, WithClock(clock))

	// Cold cache failure -> returns error.
	res, err := fc.Get(context.Background(), "schulnetz", "https://example.test/s.ics")
	if !errors.Is(err, upstreamErr) {
		t.Fatalf("cold failure err = %v, want %v", err, upstreamErr)
	}
	if res.State != StateMiss || !res.Fetched {
		t.Fatalf("cold failure res = %+v", res)
	}

	// Upstream recovers -> populates cache.
	shouldFail.Store(false)
	res, err = fc.Get(context.Background(), "schulnetz", "https://example.test/s.ics")
	if err != nil || string(res.Data) != "good-ics" {
		t.Fatalf("recovery get = %+v, err=%v", res, err)
	}

	// Expire entry and fail upstream -> serves stale entry without returning error.
	advance(6 * time.Minute)
	shouldFail.Store(true)
	res, err = fc.Get(context.Background(), "schulnetz", "https://example.test/s.ics")
	if err != nil {
		t.Fatalf("stale fallback returned unexpected error: %v", err)
	}
	if res.State != StateStale || string(res.Data) != "good-ics" || !errors.Is(res.FetchErr, upstreamErr) {
		t.Fatalf("stale fallback = %+v, want state=stale data=good-ics fetchErr=%v", res, upstreamErr)
	}
}

func TestFeedCacheCoalescesConcurrentFetches(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})

	fetcher := func(_ context.Context, _ string) ([]byte, error) {
		calls.Add(1)
		<-gate
		return []byte("shared-payload"), nil
	}

	fc := New(10*time.Minute, fetcher)

	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	payloads := make(chan string, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := fc.Get(context.Background(), "trello", "https://example.test/trello.ics")
			if err != nil {
				errs <- err
				return
			}
			payloads <- string(res.Data)
		}()
	}

	// Wait until the single upstream fetch starts, then release it.
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	close(gate)
	wg.Wait()
	close(errs)
	close(payloads)

	for err := range errs {
		t.Fatalf("concurrent get error: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("upstream fetch count = %d, want 1", got)
	}
	count := 0
	for p := range payloads {
		if p != "shared-payload" {
			t.Fatalf("payload = %q, want shared-payload", p)
		}
		count++
	}
	if count != workers {
		t.Fatalf("got %d results, want %d", count, workers)
	}
}

func TestFeedCacheCallerCancelDoesNotAbortOtherWaiters(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	fetcher := func(_ context.Context, _ string) ([]byte, error) {
		close(started)
		<-release
		return []byte("ok"), nil
	}

	fc := New(10*time.Minute, fetcher, WithFetchTimeout(5*time.Second))

	ctx1, cancel1 := context.WithCancel(context.Background())
	errCh1 := make(chan error, 1)
	go func() {
		_, err := fc.Get(ctx1, "feed", "https://example.test/feed.ics")
		errCh1 <- err
	}()

	<-started

	resCh2 := make(chan Result, 1)
	errCh2 := make(chan error, 1)
	go func() {
		res, err := fc.Get(context.Background(), "feed", "https://example.test/feed.ics")
		resCh2 <- res
		errCh2 <- err
	}()

	// Cancel the first caller while the shared fetch is still running.
	cancel1()
	if err := <-errCh1; !errors.Is(err, context.Canceled) {
		t.Fatalf("caller 1 err = %v, want context.Canceled", err)
	}

	close(release)
	if err := <-errCh2; err != nil {
		t.Fatalf("caller 2 unexpected err: %v", err)
	}
	if res := <-resCh2; string(res.Data) != "ok" {
		t.Fatalf("caller 2 data = %q, want ok", string(res.Data))
	}
}

func TestNewHTTPFetcher(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			if !strings.Contains(r.Header.Get("User-Agent"), "IcsProxy") {
				t.Errorf("unexpected User-Agent: %q", r.Header.Get("User-Agent"))
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"))
		case "/fail":
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	fetcher := NewHTTPFetcher(2 * time.Second)

	data, err := fetcher(context.Background(), srv.URL+"/ok")
	if err != nil {
		t.Fatalf("ok fetch error: %v", err)
	}
	if !strings.Contains(string(data), "BEGIN:VCALENDAR") {
		t.Fatalf("unexpected body: %q", string(data))
	}

	if _, err := fetcher(context.Background(), srv.URL+"/fail"); err == nil {
		t.Fatal("expected error for HTTP 502, got nil")
	}
}
