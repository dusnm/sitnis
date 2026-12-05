package monthlyreports

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
	_ "time/tzdata" // Europe/Belgrade without the system's zoneinfo
)

// Generator makes the month's reports; *Service implements it.
type Generator interface {
	Generate(ctx context.Context, opt Options) (Summary, error)
}

// ScheduleConfig sets when reports are made; DefaultSchedule gives the
// defaults.
type ScheduleConfig struct {
	// Hour is the local hour on the 1st, in Location.
	Hour     int
	Location *time.Location
	// CatchUpDelay is how long after start the first run is. It makes
	// whatever reports for last month are missing (after downtime over
	// the 1st, or for new users), so it is cheap when there are none.
	CatchUpDelay time.Duration
	// RunTimeout caps one run.
	RunTimeout time.Duration
}

// DefaultSchedule makes reports on the 1st at 06:00 Belgrade time, and
// catches up three minutes after start.
func DefaultSchedule() ScheduleConfig {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		loc = time.UTC
	}

	return ScheduleConfig{Hour: 6, Location: loc, CatchUpDelay: 3 * time.Minute, RunTimeout: time.Hour}
}

// NextMonthly returns the first 1st-of-the-month at the config's hour
// after now, in its location.
func (c ScheduleConfig) NextMonthly(now time.Time) time.Time {
	local := now.In(c.Location)
	next := time.Date(local.Year(), local.Month(), 1, c.Hour, 0, 0, 0, c.Location)
	if !next.After(local) {
		next = time.Date(local.Year(), local.Month()+1, 1, c.Hour, 0, 0, 0, c.Location)
	}

	return next
}

// Scheduler makes the reports monthly in the background. Start it once;
// Close stops it.
type Scheduler struct {
	gen    Generator
	cfg    ScheduleConfig
	logger *slog.Logger
	now    func() time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

// NewScheduler creates a scheduler.
func NewScheduler(gen Generator, cfg ScheduleConfig, logger *slog.Logger) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())

	return &Scheduler{
		gen: gen, cfg: cfg, logger: logger.With("component", "monthly-reports"), now: time.Now,
		ctx: ctx, cancel: cancel,
	}
}

// Start runs the schedule in the background and returns at once.
func (s *Scheduler) Start() {
	s.once.Do(func() { s.wg.Go(s.loop) })
}

func (s *Scheduler) loop() {
	next := s.now().Add(s.cfg.CatchUpDelay)
	for {
		timer := time.NewTimer(time.Until(next))
		select {
		case <-s.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		ctx, cancel := context.WithTimeout(s.ctx, s.cfg.RunTimeout)
		_, err := s.gen.Generate(ctx, Options{})
		cancel()

		switch {
		case s.ctx.Err() != nil:
			return
		case errors.Is(err, ErrLocked):
			s.logger.Info("another server is making the monthly reports; skipped")
		case err != nil:
			s.logger.Error("monthly reports", slog.Any("error", err))
		}

		next = s.cfg.NextMonthly(s.now())
		s.logger.Info("next monthly reports", slog.Time("at", next))
	}
}

// Close stops the schedule and waits for a run in progress to stop. It
// implements io.Closer.
func (s *Scheduler) Close() error {
	s.cancel()
	s.wg.Wait()

	return nil
}
