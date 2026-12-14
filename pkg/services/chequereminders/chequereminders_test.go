package chequereminders

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"sitnis/pkg/models"
)

var belgrade = DefaultSchedule().Location

func TestSchedule(t *testing.T) {
	cfg := DefaultSchedule()
	bg := cfg.Location
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, bg) }

	for name, c := range map[string]struct{ now, want time.Time }{
		"before 09:00":     {at(2026, 12, 1, 8, 59), at(2026, 12, 1, 9, 0)},
		"at 09:00":         {at(2026, 12, 1, 9, 0), at(2026, 12, 2, 9, 0)},
		"evening":          {at(2026, 12, 1, 22, 0), at(2026, 12, 2, 9, 0)},
		"month end":        {at(2026, 12, 31, 12, 0), at(2027, 1, 1, 9, 0)},
		"before DST start": {at(2027, 3, 27, 12, 0), at(2027, 3, 28, 9, 0)}, // clocks go forward at 02:00 on the 28th
		"before DST end":   {at(2026, 10, 24, 12, 0), at(2026, 10, 25, 9, 0)},
	} {
		got := cfg.NextDaily(c.now)
		if !got.Equal(c.want) || got.In(bg).Hour() != 9 {
			t.Errorf("%s: NextDaily(%v) = %v, want %v", name, c.now, got, c.want)
		}
	}

	// From UTC: 09:00 Belgrade is 08:00 UTC in winter.
	if got := cfg.NextDaily(time.Date(2026, 12, 1, 7, 30, 0, 0, time.UTC)); !got.Equal(time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("from UTC: %v", got)
	}

	for name, c := range map[string]struct{ now, want time.Time }{
		"start at night":     {at(2026, 12, 1, 3, 0), at(2026, 12, 1, 9, 0)},
		"start at 09:00":     {at(2026, 12, 1, 9, 0), at(2026, 12, 1, 9, 2)},
		"start in the day":   {at(2026, 12, 1, 15, 0), at(2026, 12, 1, 15, 2)},
		"start before midn.": {at(2026, 12, 1, 23, 59), at(2026, 12, 2, 0, 1)},
	} {
		if got := cfg.FirstRun(c.now); !got.Equal(c.want) {
			t.Errorf("%s: FirstRun = %v, want %v", name, got, c.want)
		}
	}
}

func TestTomorrow(t *testing.T) {
	for name, c := range map[string]struct{ now, want time.Time }{
		"morning":        {time.Date(2026, 12, 14, 9, 0, 0, 0, belgrade), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
		"late UTC":       {time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC), time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)},
		"new year's eve": {time.Date(2026, 12, 31, 9, 0, 0, 0, belgrade), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if got := Tomorrow(c.now, belgrade); !got.Equal(c.want) {
			t.Errorf("%s: Tomorrow = %v, want %v", name, got, c.want)
		}
	}
}

// blockingRunner counts runs and blocks until its context ends.
type blockingRunner struct{ started chan struct{} }

func (b *blockingRunner) Run(ctx context.Context) (Summary, error) {
	b.started <- struct{}{}
	<-ctx.Done()

	return Summary{}, ctx.Err()
}

func TestSchedulerCatchUpAndClose(t *testing.T) {
	cfg := DefaultSchedule()
	cfg.CatchUpDelay = 10 * time.Millisecond
	cfg.Hour = 0 // always passed: a start catches up

	r := &blockingRunner{started: make(chan struct{}, 1)}
	s := NewScheduler(r, cfg, slog.New(slog.DiscardHandler))
	s.Start()
	s.Start() // once

	select {
	case <-r.started:
	case <-time.After(5 * time.Second):
		t.Fatal("no catch-up run")
	}

	done := make(chan struct{})
	go func() { _ = s.Close(); close(done) }()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close didn't stop the run")
	}
}

type fakeCheques struct {
	due    []models.Obligation
	method string
	day    time.Time
}

func (f *fakeCheques) ChequesDue(_ context.Context, method string, day time.Time) ([]models.Obligation, error) {
	f.method, f.day = method, day
	return f.due, nil
}

// fakeNotifier tells everyone but off, and fails for failing.
type fakeNotifier struct {
	off, failing int
	told         []int
}

func (f *fakeNotifier) ChequeDue(_ context.Context, c models.Obligation) (bool, error) {
	switch c.N {
	case f.failing:
		return false, errors.New("db down")
	case f.off:
		return false, nil
	}

	f.told = append(f.told, c.N)

	return true, nil
}

type locker struct{ held, released bool }

func (l *locker) TryLock(context.Context) (func(), bool, error) {
	if l.held {
		return func() {}, false, nil
	}

	return func() { l.released = true }, true, nil
}

func TestRun(t *testing.T) {
	ch := &fakeCheques{due: []models.Obligation{{N: 1}, {N: 2}, {N: 3}, {N: 4}}}
	nt := &fakeNotifier{off: 2, failing: 3}
	lk := &locker{}
	svc := New(ch, nt, lk, belgrade, slog.New(slog.DiscardHandler))
	svc.now = func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, belgrade) }

	sum, err := svc.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := Summary{Day: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), Due: 4, Reminded: 2}
	if sum != want {
		t.Errorf("summary %+v, want %+v", sum, want)
	}

	if ch.method != "cheques" || !ch.day.Equal(want.Day) {
		t.Errorf("asked for %q on %v", ch.method, ch.day)
	}

	if len(nt.told) != 2 || nt.told[0] != 1 || nt.told[1] != 4 {
		t.Errorf("told %v", nt.told)
	}

	if !lk.released {
		t.Error("lock not released")
	}

	lk.held = true
	if _, err := svc.Run(t.Context()); !errors.Is(err, ErrLocked) {
		t.Errorf("locked: %v", err)
	}
}
