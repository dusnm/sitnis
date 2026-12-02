package pricerefresh

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	_ "time/tzdata" // Europe/Belgrade without the system's zoneinfo (ProtectSystem=strict)
)

// Runner runs one refresh; *Refresher implements it.
type Runner interface {
	Run(ctx context.Context) (Summary, error)
}

// LastRun reports when the last refresh finished (zero: never);
// *repositories/pricedownloads.Repository implements it.
type LastRun interface {
	LastFinished(ctx context.Context) (time.Time, error)
}

// ScheduleConfig sets when refreshes run; DefaultSchedule gives the
// defaults.
type ScheduleConfig struct {
	// Hour is the local hour of the daily run, in Location.
	Hour     int
	Location *time.Location
	// CatchUpAfter: when the last run finished longer ago than this (or
	// never), one runs CatchUpDelay after start instead of waiting for
	// Hour, e.g. after the server was down overnight.
	CatchUpAfter time.Duration
	CatchUpDelay time.Duration
	// RunTimeout caps one run.
	RunTimeout time.Duration
}

// DefaultSchedule refreshes daily at 04:00 Belgrade time, catching up two
// minutes after start when no run finished in the last 26 hours.
func DefaultSchedule() ScheduleConfig {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		loc = time.UTC
	}

	return ScheduleConfig{
		Hour:         4,
		Location:     loc,
		CatchUpAfter: 26 * time.Hour,
		CatchUpDelay: 2 * time.Minute,
		RunTimeout:   2 * time.Hour,
	}
}

// NextDaily returns the first time after now at the config's hour, in its
// location (correct across daylight saving changes).
func (c ScheduleConfig) NextDaily(now time.Time) time.Time {
	local := now.In(c.Location)
	next := time.Date(local.Year(), local.Month(), local.Day(), c.Hour, 0, 0, 0, c.Location)
	if !next.After(local) {
		next = time.Date(local.Year(), local.Month(), local.Day()+1, c.Hour, 0, 0, 0, c.Location)
	}

	return next
}

// FirstRun returns when to run first, given when the last run finished.
func (c ScheduleConfig) FirstRun(now, lastFinished time.Time) time.Time {
	if lastFinished.IsZero() || now.Sub(lastFinished) > c.CatchUpAfter {
		return now.Add(c.CatchUpDelay)
	}

	return c.NextDaily(now)
}

// Scheduler runs the refresh daily in the background. Start it once;
// Close stops it, cancelling a run in progress.
type Scheduler struct {
	runner Runner
	last   LastRun
	cfg    ScheduleConfig
	logger *slog.Logger
	now    func() time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

// NewScheduler creates a scheduler.
func NewScheduler(runner Runner, last LastRun, cfg ScheduleConfig, logger *slog.Logger) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())

	return &Scheduler{
		runner: runner, last: last, cfg: cfg, logger: logger.With("component", "price-refresh"), now: time.Now,
		ctx: ctx, cancel: cancel,
	}
}

// Start runs the schedule in the background and returns at once.
func (s *Scheduler) Start() {
	s.once.Do(func() { s.wg.Go(s.loop) })
}

func (s *Scheduler) loop() {
	last, err := s.last.LastFinished(s.ctx)
	if err != nil {
		s.logger.Warn("reading the last price list refresh; catching up", slog.Any("error", err))
	}

	next := s.cfg.FirstRun(s.now(), last)
	for {
		s.logger.Info("next price list refresh", slog.Time("at", next))

		timer := time.NewTimer(time.Until(next))
		select {
		case <-s.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		ctx, cancel := context.WithTimeout(s.ctx, s.cfg.RunTimeout)
		_, err := s.runner.Run(ctx)
		cancel()

		switch {
		case s.ctx.Err() != nil:
			return
		case errors.Is(err, ErrLocked):
			s.logger.Info("another server is refreshing the price lists; skipped")
		case err != nil:
			s.logger.Error("price list refresh", slog.Any("error", err))
		}

		next = s.cfg.NextDaily(s.now())
	}
}

// Close stops the schedule and waits for a run in progress to stop. It
// implements io.Closer.
func (s *Scheduler) Close() error {
	s.cancel()
	s.wg.Wait()

	return nil
}
