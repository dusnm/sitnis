package admin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestBackups(t *testing.T) {
	if _, err := New(Deps{}).Backups(); !errors.Is(err, ErrNoBackups) {
		t.Fatalf("without a report path: %v, want ErrNoBackups", err)
	}

	path := filepath.Join(t.TempDir(), "report.json")
	s := New(Deps{BackupReport: path})
	if _, err := s.Backups(); !errors.Is(err, ErrNoBackups) {
		t.Fatalf("before sitnisctl wrote it: %v, want ErrNoBackups", err)
	}

	report := `{"written_at":"2026-12-25T02:31:40Z","keep_within":"30d","repositories":[{"name":"local","outcome":"ok",` +
		`"list":{"archives":[{"name":"daily-2026-12-25T03-30-10","start":"2026-12-25T03:30:11.000000"}]},"info":null}]}`
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}

	r, err := s.Backups()
	if err != nil {
		t.Fatal(err)
	}

	if len(r.Repositories) != 1 || len(r.Repositories[0].Archives) != 1 || r.KeepWithin != "30d" {
		t.Fatalf("report: %+v", r)
	}
}
