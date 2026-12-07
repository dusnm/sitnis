package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// countingClient answers every request with the same body and counts them.
type countingClient struct{ calls int }

func (c *countingClient) DoJSON(_ context.Context, _ Request, out any) error {
	c.calls++
	return json.Unmarshal([]byte(`{"n": 1}`), out)
}

func (c *countingClient) GetJSON(ctx context.Context, url string, header http.Header, out any) error {
	return c.DoJSON(ctx, Request{Method: http.MethodGet, URL: url, Header: header}, out)
}

func (c *countingClient) Close() {}

func TestCachedForget(t *testing.T) {
	next := &countingClient{}
	c := NewCached(next, DefaultCacheConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	get := func(url string) {
		t.Helper()

		var out map[string]int
		if err := c.GetJSON(t.Context(), url, nil, &out); err != nil || out["n"] != 1 {
			t.Fatalf("GetJSON = %v, %v", out, err)
		}
	}

	get("https://example.org/a")
	get("https://example.org/a")
	if next.calls != 1 {
		t.Fatalf("%d calls, want 1 (cached)", next.calls)
	}

	// Forgetting another URL changes nothing; forgetting this one asks again.
	c.Forget("https://example.org/b", nil)
	get("https://example.org/a")
	c.Forget("https://example.org/a", nil)
	get("https://example.org/a")

	if next.calls != 2 {
		t.Fatalf("%d calls, want 2", next.calls)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	for value, want := range map[string]time.Duration{
		"":                              0,
		"120":                           2 * time.Minute,
		" 5 ":                           5 * time.Second,
		"0":                             0,
		"-3":                            0,
		"soon":                          0,
		"999999":                        time.Hour, // capped
		"Mon, 07 Dec 2026 12:01:30 GMT": 90 * time.Second,
		"Mon, 07 Dec 2026 11:00:00 GMT": 0, // past
	} {
		if got := parseRetryAfter(value, now); got != want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		wait time.Duration
		ok   bool
	}{
		"429 with a wait": {&StatusError{StatusCode: http.StatusTooManyRequests, RetryAfter: time.Minute}, time.Minute, true},
		"429 without one": {&StatusError{StatusCode: http.StatusTooManyRequests}, 0, true},
		"503 with a wait": {fmt.Errorf("wrapped: %w", &StatusError{StatusCode: http.StatusServiceUnavailable, RetryAfter: time.Second}), time.Second, true},
		"503 without one": {&StatusError{StatusCode: http.StatusServiceUnavailable}, 0, false},
		"not a status":    {ErrUnavailable, 0, false},
	} {
		if wait, ok := RetryAfter(c.err); wait != c.wait || ok != c.ok {
			t.Errorf("%s: RetryAfter = %v, %v; want %v, %v", name, wait, ok, c.wait, c.ok)
		}
	}
}

func TestDoJSONLeavesLongRetryAfterToTheCaller(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := New(DefaultConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer client.Close()

	start := time.Now()
	err := client.GetJSON(t.Context(), server.URL, nil, nil)

	wait, ok := RetryAfter(err)
	if !ok || wait != 30*time.Second {
		t.Fatalf("RetryAfter = %v, %v (%v)", wait, ok, err)
	}

	// 503 is normally retried; a 30 s Retry-After is the caller's to wait.
	if calls != 1 || time.Since(start) > 2*time.Second {
		t.Fatalf("%d calls in %v, want 1 at once", calls, time.Since(start))
	}
}
