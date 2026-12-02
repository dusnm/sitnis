package auth

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

type countingPurger struct{ calls atomic.Int32 }

func (c *countingPurger) PurgeExpiredSessions(context.Context) (int64, error) {
	c.calls.Add(1)
	return 1, nil
}

func TestSessionPurger(t *testing.T) {
	c := &countingPurger{}
	p := NewSessionPurger(c, 20*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	p.Start()
	p.Start() // only once

	deadline := time.Now().Add(2 * time.Second)
	for c.calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if err := p.Close(); err != nil {
		t.Fatal(err)
	}

	got := c.calls.Load()
	if got < 3 {
		t.Fatalf("purged %d times: at start, then every interval", got)
	}

	time.Sleep(60 * time.Millisecond)
	if c.calls.Load() != got {
		t.Fatal("still purging after Close")
	}

	// Closing twice, or closing one never started, is fine.
	_ = p.Close()
	_ = NewSessionPurger(c, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil))).Close()
}
