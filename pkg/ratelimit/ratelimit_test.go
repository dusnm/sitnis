package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dusnm/sienna"
)

func TestAllowSlidingWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(3, time.Minute)
	l.now = func() time.Time { return now }

	for i := range 3 {
		if !l.Allow("a") {
			t.Fatalf("event %d denied", i)
		}
	}

	if l.Allow("a") {
		t.Fatal("fourth event allowed")
	}

	if !l.Allow("b") {
		t.Fatal("other key limited")
	}

	now = now.Add(time.Minute)
	if !l.Allow("a") {
		t.Fatal("not allowed after the window")
	}
}

func TestBlockedHitReset(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(2, time.Minute)
	l.now = func() time.Time { return now }

	l.Hit("x")
	if l.Blocked("x") {
		t.Fatal("blocked after one hit")
	}

	l.Hit("x")
	if !l.Blocked("x") {
		t.Fatal("not blocked after two hits")
	}

	l.Reset("x")
	if l.Blocked("x") {
		t.Fatal("blocked after reset")
	}
}

func TestSweepBoundsMemory(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(1, time.Minute)
	l.now = func() time.Time { return now }

	for i := range 100 {
		l.Hit(string(rune('a' + i%26)))
	}

	now = now.Add(2 * time.Minute)
	l.Hit("z")

	if len(l.events) != 1 {
		t.Fatalf("%d keys kept after sweep", len(l.events))
	}
}

func TestPerIP(t *testing.T) {
	l := New(1, time.Minute)
	r := sienna.New()
	r.Use(PerIP(l))
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) error { return sienna.NoContent(w) })

	codes := []int{}
	for range 2 {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		codes = append(codes, rec.Code)

		if rec.Code == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "60" {
			t.Fatalf("Retry-After %q", rec.Header().Get("Retry-After"))
		}
	}

	if codes[0] != http.StatusNoContent || codes[1] != http.StatusTooManyRequests {
		t.Fatalf("codes %v", codes)
	}
}
