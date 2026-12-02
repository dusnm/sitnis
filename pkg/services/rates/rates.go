// Package rates keeps the NBS official middle exchange rates current and
// converts amounts with the list in effect today. The list is fetched once
// a day, at 08:05 Belgrade time, when the day's list takes effect; only a
// failed fetch is retried, every half hour until noon. On days without a
// list (weekends, holidays) the NBS answers with the latest earlier one,
// which stays in effect, as the NBS rules; that fetch counts too. A
// restart doesn't fetch again the same day, except to get a first list.
package rates

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/rates"
	"sitnis/pkg/repositories"
)

// ErrNoRates means no list has been fetched yet.
var ErrNoRates = errors.New("no exchange rates yet")

// Store persists lists; *repositories/rates.Repository implements it.
type Store interface {
	Save(ctx context.Context, list models.RateList) error
	Latest(ctx context.Context, day time.Time) (models.RateList, error)
	// LastFetched is when a list was last saved, or
	// repositories.ErrNotFound when none was.
	LastFetched(ctx context.Context) (time.Time, error)
}

// Fetcher reads a list from the NBS; *rates/nbs.Client implements it.
type Fetcher interface {
	Fetch(ctx context.Context, date time.Time) (models.RateList, error)
}

// Schedule tunes the daily refresh.
type Schedule struct {
	// At is the time of day (in Location) of the first attempt; Until the
	// last retry; Retry the wait between attempts.
	At, Until time.Duration
	Retry     time.Duration
	Location  *time.Location
}

// DefaultSchedule: 08:05 Belgrade, retried every 30 minutes until noon
// after a failure.
func DefaultSchedule() Schedule {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		loc = time.FixedZone("CET", 3600)
	}

	return Schedule{At: 8*time.Hour + 5*time.Minute, Until: 12 * time.Hour, Retry: 30 * time.Minute, Location: loc}
}

// Service serves and refreshes the rates.
type Service struct {
	store   Store
	fetcher Fetcher
	sched   Schedule
	logger  *slog.Logger
	now     func() time.Time

	mu     sync.Mutex
	cached *models.RateList
	until  time.Time

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// New creates the service.
func New(store Store, fetcher Fetcher, sched Schedule, logger *slog.Logger) *Service {
	return &Service{store: store, fetcher: fetcher, sched: sched, logger: logger.With("component", "exchange-rates"), now: time.Now}
}

// today is the date in Belgrade, as midnight UTC (how list dates are kept).
func (s *Service) today() time.Time {
	y, m, d := s.now().In(s.sched.Location).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Latest returns the list in effect today. It is cached for a few minutes.
func (s *Service) Latest(ctx context.Context) (models.RateList, error) {
	s.mu.Lock()
	if s.cached != nil && s.now().Before(s.until) {
		l := *s.cached
		s.mu.Unlock()
		return l, nil
	}
	s.mu.Unlock()

	list, err := s.store.Latest(ctx, s.today())
	if errors.Is(err, repositories.ErrNotFound) {
		return models.RateList{}, ErrNoRates
	}

	if err != nil {
		return models.RateList{}, err
	}

	s.mu.Lock()
	s.cached, s.until = &list, s.now().Add(5*time.Minute)
	s.mu.Unlock()

	return list, nil
}

// Convert converts amount (minor units of from) to to with today's list.
func (s *Service) Convert(ctx context.Context, amount int64, from, to string) (int64, models.RateList, error) {
	list, err := s.Latest(ctx)
	if err != nil {
		return 0, list, err
	}

	v, err := rates.Convert(list, amount, from, to)

	return v, list, err
}

// Refresh fetches the NBS list for date and stores it. It reports the
// list's own date, which is earlier when the NBS has none for date.
func (s *Service) Refresh(ctx context.Context, date time.Time) (models.RateList, error) {
	list, err := s.fetcher.Fetch(ctx, date)
	if err != nil {
		return models.RateList{}, err
	}

	if err := s.store.Save(ctx, list); err != nil {
		return models.RateList{}, err
	}

	s.mu.Lock()
	s.cached = nil
	s.mu.Unlock()

	return list, nil
}

// Start runs the daily refresh until Close: at once when no list is
// stored yet, or when today's fetch is due and hasn't happened.
func (s *Service) Start() {
	s.once.Do(func() {
		s.stop, s.done = make(chan struct{}), make(chan struct{})
		go s.loop()
	})
}

// Close stops the refresh. It implements io.Closer.
func (s *Service) Close() error {
	if s.stop == nil {
		return nil
	}

	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	<-s.done

	return nil
}

// next is when to fetch after now, given the last successful fetch and
// whether the last attempt failed: today's 08:05 if still ahead; now, if
// today's fetch is due; a retry after a failure, until noon; else
// tomorrow's 08:05. A fetch at or after today's 08:05 is today's.
func (s *Service) next(now, fetched time.Time, failed bool) time.Time {
	local := now.In(s.sched.Location)
	at := func(days int, d time.Duration) time.Time {
		return time.Date(local.Year(), local.Month(), local.Day()+days, 0, 0, 0, 0, s.sched.Location).Add(d)
	}
	first, last := at(0, s.sched.At), at(0, s.sched.Until)

	switch {
	case now.Before(first):
		return first
	case !fetched.Before(first), !now.Before(last):
		return at(1, s.sched.At)
	case failed:
		return now.Add(s.sched.Retry)
	}

	return now
}

// attempt fetches today's list, reporting whether it succeeded. On days
// without a new list the NBS answers with the latest earlier one; that is
// a success too.
func (s *Service) attempt() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	today := s.today()
	list, err := s.Refresh(ctx, today)
	if err != nil {
		s.logger.Warn("fetching the NBS exchange rates failed", slog.Any("error", err))
		return false
	}

	s.logger.Info("exchange rates updated", slog.Int("list", list.No), slog.String("date", list.Date.Format(time.DateOnly)), slog.Bool("today", !list.Date.Before(today)))

	return true
}

func (s *Service) loop() {
	defer close(s.done)

	// When the last fetch was, so a restart doesn't fetch again; with
	// nothing stored, fetch now: amounts can't be converted without a list.
	fetched, err := s.store.LastFetched(context.Background())
	failed := false
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		if s.attempt() {
			fetched = s.now()
		} else {
			failed = true
		}
	case err != nil:
		s.logger.Warn("reading when the exchange rates were last fetched", slog.Any("error", err))
	}

	for {
		wait := s.next(s.now(), fetched, failed).Sub(s.now())
		t := time.NewTimer(max(wait, 0))
		select {
		case <-s.stop:
			t.Stop()
			return
		case <-t.C:
			if s.attempt() {
				fetched, failed = s.now(), false
			} else {
				failed = true
			}
		}
	}
}
