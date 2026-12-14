package chequereminders

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	_ "time/tzdata" // Europe/Belgrade without the system's zoneinfo
)

// Runner sends one day's reminders; *Service implements it.
type Runner interface {
	Run(ctx context.Context) (Summary, error)
}

// ScheduleConfig sets when reminders are sent; DefaultSchedule gives the
// defaults.
type ScheduleConfig struct {
	// Hour is the local hour of the daily run, in Location.
	Hour     int
	Location *time.Location
	// CatchUpDelay is how long after start the first run is when the
	// server starts after Hour (e.g. it was down then). A run tells
	// nobody twice, so it is cheap when the day's were sent.
	CatchUpDelay time.Duration
	// RunTimeout caps one run.
	RunTimeout time.Duration
}

// DefaultSchedule sends reminders daily at 09:00 Belgrade time, catching
// up two minutes after a start later in the day.
func DefaultSchedule() ScheduleConfig {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		loc = time.UTC
	}

	return ScheduleConfig{Hour: 9, Location: loc, CatchUpDelay: 2 * time.Minute, RunTimeout: 10 * time.Minute}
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

// FirstRun returns when to run first: CatchUpDelay after now when today's
// hour has passed (today's run may have been missed), otherwise at it.
func (c ScheduleConfig) FirstRun(now time.Time) time.Time {
	local := now.In(c.Location)
	if !time.Date(local.Year(), local.Month(), local.Day(), c.Hour, 0, 0, 0, c.Location).After(local) {
		return now.Add(c.CatchUpDelay)
	}

	return c.NextDaily(now)
}

// Scheduler sends the reminders daily in the background. Start it once;
// Close stops it, cancelling a run in progress.
type Scheduler struct {
	runner Runner
	cfg    ScheduleConfig
	logger *slog.Logger
	now    func() time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

// NewScheduler creates a scheduler.
func NewScheduler(runner Runner, cfg ScheduleConfig, logger *slog.Logger) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())

	return &Scheduler{
		runner: runner, cfg: cfg, logger: logger.With("component", "cheque-reminders"), now: time.Now,
		ctx: ctx, cancel: cancel,
	}
}

// Start runs the schedule in the background and returns at once.
func (s *Scheduler) Start() {
	s.once.Do(func() { s.wg.Go(s.loop) })
}

func (s *Scheduler) loop() {
	next := s.cfg.FirstRun(s.now())
	for {
		s.logger.Info("next cheque reminders", slog.Time("at", next))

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
			s.logger.Info("another server is sending the cheque reminders; skipped")
		case err != nil:
			s.logger.Error("cheque reminders", slog.Any("error", err))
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
