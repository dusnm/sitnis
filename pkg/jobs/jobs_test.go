package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBeginRecordsOutcome(t *testing.T) {
	r := New()
	defer r.Close()

	done := r.Begin("rates")
	if s := r.State("rates"); !s.Running || s.LastStart.IsZero() {
		t.Fatalf("while running: %+v", s)
	}

	done(errors.New("nbs down"))
	done(nil) // a second call changes nothing

	s := r.State("rates")
	if s.Running || s.LastError != "nbs down" || s.Runs != 1 || s.Failures != 1 || s.LastFinish.IsZero() {
		t.Fatalf("after a failure: %+v", s)
	}

	r.Begin("rates")(nil)
	if s := r.State("rates"); s.LastError != "" || s.Runs != 2 || s.Failures != 1 {
		t.Fatalf("after a success: %+v", s)
	}

	var nilRegistry *Registry
	nilRegistry.Begin("x")(nil)
}

func TestRun(t *testing.T) {
	r := New()

	if err := r.Run("prices"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown: %v", err)
	}

	r.Begin("purge")(nil)
	if err := r.Run("purge"); !errors.Is(err, ErrNotRunnable) {
		t.Fatalf("not runnable: %v", err)
	}

	release := make(chan struct{})
	ran := make(chan struct{})
	r.Runnable("prices", func(ctx context.Context) error {
		close(ran)
		<-release
		return nil
	})

	if !r.State("prices").Runnable {
		t.Fatal("not runnable after Runnable")
	}

	if err := r.Run("prices"); err != nil {
		t.Fatal(err)
	}

	<-ran
	if err := r.Run("prices"); !errors.Is(err, ErrRunning) {
		t.Fatalf("second run: %v", err)
	}

	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for r.State("prices").Running {
		if time.Now().After(deadline) {
			t.Fatal("still running")
		}
		time.Sleep(time.Millisecond)
	}

	if s := r.State("prices"); s.Runs != 1 || s.LastError != "" {
		t.Fatalf("after the run: %+v", s)
	}

	// A scheduled run in progress blocks a manual one too.
	done := r.Begin("prices")
	if err := r.Run("prices"); !errors.Is(err, ErrRunning) {
		t.Fatalf("during a scheduled run: %v", err)
	}
	done(nil)

	r.Close()
	if err := r.Run("prices"); err == nil {
		t.Fatal("Run after Close succeeded")
	}
}

type summaryRunner struct{ err error }

func (s summaryRunner) Run(context.Context) (int, error) { return 7, s.err }

func TestTracked(t *testing.T) {
	r := New()
	defer r.Close()

	n, err := Tracked[int]{Runner: summaryRunner{err: errors.New("locked")}, Jobs: r, Name: "cheques"}.Run(context.Background())
	if n != 7 || err == nil {
		t.Fatalf("Run = %d, %v", n, err)
	}

	if s := r.State("cheques"); s.LastError != "locked" || s.Runs != 1 {
		t.Fatalf("state %+v", s)
	}
}
