package httpclient

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"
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
