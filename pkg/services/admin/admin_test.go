package admin

import (
	"context"
	"errors"
	"testing"

	"sitnis/pkg/jobs"
	"sitnis/pkg/logfile"
)

func TestRunJob(t *testing.T) {
	reg := jobs.New()
	defer reg.Close()

	release := make(chan struct{})
	reg.Runnable(JobRates, func(context.Context) error { <-release; return nil })
	reg.Runnable(JobPrices, func(context.Context) error { return nil })
	defer close(release)

	s := New(Deps{Jobs: reg, Features: Features{PriceRefresh: false}})

	if err := s.RunJob("nope"); !errors.Is(err, ErrUnknownJob) {
		t.Fatalf("unknown: %v", err)
	}

	// Price lists are switched off (APP_PRICE_REFRESH=off).
	if err := s.RunJob(JobPrices); !errors.Is(err, ErrJobNotRunnable) {
		t.Fatalf("switched off: %v", err)
	}

	if err := s.RunJob(JobCheques); !errors.Is(err, ErrJobNotRunnable) {
		t.Fatalf("not runnable: %v", err)
	}

	if err := s.RunJob(JobRates); err != nil {
		t.Fatal(err)
	}

	if err := s.RunJob(JobRates); !errors.Is(err, ErrJobRunning) {
		t.Fatalf("twice: %v", err)
	}
}

func TestLogsWithoutFile(t *testing.T) {
	s := New(Deps{})
	if _, err := s.Logs(logfile.Query{Limit: 10}); !errors.Is(err, ErrNoLog) {
		t.Fatalf("Logs = %v", err)
	}
}
