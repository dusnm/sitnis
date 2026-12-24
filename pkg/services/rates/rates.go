// Package rates keeps the NBS official middle exchange rates current and
// gives the list in effect on a day: spending converts at its own day's
// list, what is still to come at today's. The list is fetched once
// a day, at 08:05 Belgrade time, when the day's list takes effect; only a
// failed fetch is retried, every half hour until noon. On days without a
// list (weekends, holidays) the NBS answers with the latest earlier one,
// which stays in effect, as the NBS rules; that fetch counts too. A
// restart doesn't fetch again the same day, except to get a first list.
//
// The lists of past days with spending are fetched too, when missing (a
// backfill): on start, after each daily fetch, and when Wake is called
// (an expense dated in the past). Each day asked for is recorded, so it
// isn't asked for again.
package rates

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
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
	// Save stores list; a non-zero day is the day it was fetched for, and
	// daily marks the day's own fetch (see LastFetched).
	Save(ctx context.Context, list models.RateList, day time.Time, daily bool) error
	Latest(ctx context.Context, day time.Time) (models.RateList, error)
	Earliest(ctx context.Context) (models.RateList, error)
	// Uncovered are the days with spending before before whose list isn't
	// known, newest first, at most limit.
	Uncovered(ctx context.Context, before time.Time, limit int) ([]time.Time, error)
	// LastFetched is when a day's own list was last fetched (not a past
	// day's), or repositories.ErrNotFound when none is stored.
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
	// Pause is the wait between a backfill's fetches, to go easy on the
	// NBS.
	Pause time.Duration
}

// DefaultSchedule: 08:05 Belgrade, retried every 30 minutes until noon
// after a failure.
func DefaultSchedule() Schedule {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		loc = time.FixedZone("CET", 3600)
	}

	return Schedule{At: 8*time.Hour + 5*time.Minute, Until: 12 * time.Hour, Retry: 30 * time.Minute, Location: loc, Pause: time.Second}
}

// Service serves and refreshes the rates.
type Service struct {
	store   Store
	fetcher Fetcher
	sched   Schedule
	logger  *slog.Logger
	now     func() time.Time

	// OnSave, when set, is called after a list is saved, e.g. to drop
	// cached amounts converted at the lists known before. Set it before
	// Start.
	OnSave func()
	// Track, when set, is called when the scheduled fetch of today's list
	// starts, and what it returns with its outcome when it ends (see
	// pkg/jobs). Set it before Start.
	Track func() func(error)

	mu     sync.Mutex
	cached *models.RateList
	until  time.Time
	// byDay caches On: the list in effect on each day asked for (nil:
	// none stored). Cleared when a list is saved.
	byDay map[time.Time]*models.RateList

	wake chan struct{}
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// New creates the service.
func New(store Store, fetcher Fetcher, sched Schedule, logger *slog.Logger) *Service {
	return &Service{
		store: store, fetcher: fetcher, sched: sched, logger: logger.With("component", "exchange-rates"), now: time.Now,
		byDay: map[time.Time]*models.RateList{}, wake: make(chan struct{}, 1),
	}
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

// maxCached caps On's cache; past it, the cache starts over.
const maxCached = 4096

var belgrade = DefaultSchedule().Location

// Day is the date of t in Belgrade, as midnight UTC (how list dates are
// kept): the day whose list t's spending converts at.
func Day(t time.Time) time.Time {
	y, m, d := t.In(belgrade).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// On returns the list in effect on day (a date, as midnight UTC): the
// latest one dated on or before it, so today's for a day still to come;
// for a day before every list stored, the earliest one, the nearest there
// is (the backfill fetches the right one). ErrNoRates when none is stored.
func (s *Service) On(ctx context.Context, day time.Time) (models.RateList, error) {
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	if today := s.today(); day.After(today) {
		day = today
	}

	s.mu.Lock()
	l, ok := s.byDay[day]
	s.mu.Unlock()
	if ok {
		if l == nil {
			return models.RateList{}, ErrNoRates
		}
		return *l, nil
	}

	list, err := s.store.Latest(ctx, day)
	if errors.Is(err, repositories.ErrNotFound) {
		list, err = s.store.Earliest(ctx)
	}

	var found *models.RateList
	switch {
	case err == nil:
		found = &list
	case !errors.Is(err, repositories.ErrNotFound):
		return models.RateList{}, err
	}

	s.mu.Lock()
	if len(s.byDay) >= maxCached {
		s.byDay = map[time.Time]*models.RateList{}
	}
	s.byDay[day] = found
	s.mu.Unlock()

	if found == nil {
		return models.RateList{}, ErrNoRates
	}

	return list, nil
}

// Book returns On's lists for one task, each read once.
func (s *Service) Book(ctx context.Context) *Book {
	return NewBook(ctx, s.On)
}

// Book is the lists in effect on days, for one task such as a report,
// each read once; the first error stops it (see Err).
type Book struct {
	ctx   context.Context
	on    func(context.Context, time.Time) (models.RateList, error)
	lists map[time.Time]*models.RateList
	err   error
}

// NewBook makes a Book reading lists with on (a Service's On, or a
// stand-in).
func NewBook(ctx context.Context, on func(context.Context, time.Time) (models.RateList, error)) *Book {
	return &Book{ctx: ctx, on: on, lists: map[time.Time]*models.RateList{}}
}

// On is the list in effect on day (a date, as midnight UTC); nil when
// there is none, or after an error.
func (b *Book) On(day time.Time) *models.RateList {
	if b == nil || b.err != nil {
		return nil
	}

	if l, ok := b.lists[day]; ok {
		return l
	}

	var found *models.RateList
	l, err := b.on(b.ctx, day)
	switch {
	case err == nil:
		found = &l
	case !errors.Is(err, ErrNoRates):
		b.err = err
		return nil
	}

	b.lists[day] = found

	return found
}

// Err is the first error reading a list, other than there being none.
func (b *Book) Err() error {
	if b == nil {
		return nil
	}

	return b.err
}

// Wake asks for a backfill soon, as spending was added on a past day. It
// doesn't block.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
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

// RefreshToday fetches and stores the list in effect today, as the daily
// refresh does, e.g. when an administrator asks for it.
func (s *Service) RefreshToday(ctx context.Context) (models.RateList, error) {
	return s.Refresh(ctx, s.today())
}

// Refresh fetches the NBS list for date and stores it. It reports the
// list's own date, which is earlier when the NBS has none for date. A
// past date is recorded as asked for (see Store.Uncovered); today isn't
// unless its own list came, as it may yet. Only today's counts as the
// daily fetch.
func (s *Service) Refresh(ctx context.Context, date time.Time) (models.RateList, error) {
	list, err := s.fetcher.Fetch(ctx, date)
	if err != nil {
		return models.RateList{}, err
	}

	daily := !date.Before(s.today())
	day := date
	if !list.Date.Equal(date) && daily {
		day = time.Time{}
	}

	if err := s.store.Save(ctx, list, day, daily); err != nil {
		return models.RateList{}, err
	}

	s.mu.Lock()
	s.cached = nil
	s.byDay = map[time.Time]*models.RateList{}
	s.mu.Unlock()

	if s.OnSave != nil {
		s.OnSave()
	}

	return list, nil
}

// backfillBatch is how many days one backfill asks for at most; the
// rest wait for the next one.
const backfillBatch = 500

// backfillFailures is how many failed fetches in a row end a backfill.
const backfillFailures = 3

// Backfill fetches the lists of past days with spending whose list in
// effect isn't known (see Store.Uncovered), newest first, pausing between
// fetches: at most backfillBatch days, until ctx is done or
// backfillFailures fetches fail in a row. A day that failed is asked for
// again next time. It reports how many days it fetched, and the last
// failure.
func (s *Service) Backfill(ctx context.Context) (int, error) {
	days, err := s.store.Uncovered(ctx, s.today(), backfillBatch)
	if err != nil {
		return 0, err
	}

	n, failed := 0, 0
	var last error
	for i, day := range days {
		if i > 0 && s.sched.Pause > 0 {
			t := time.NewTimer(s.sched.Pause)
			select {
			case <-ctx.Done():
				t.Stop()
				return n, ctx.Err()
			case <-t.C:
			}
		}

		if _, err := s.Refresh(ctx, day); err != nil {
			if ctx.Err() != nil {
				return n, ctx.Err()
			}

			last = fmt.Errorf("the list for %s: %w", day.Format(time.DateOnly), err)
			if failed++; failed == backfillFailures {
				break
			}
			continue
		}
		n, failed = n+1, 0
	}

	return n, last
}

// backfill runs Backfill, logging what it did.
func (s *Service) backfill() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.stop:
			cancel()
		case <-ctx.Done():
		}
	}()

	n, err := s.Backfill(ctx)
	if n > 0 {
		s.logger.Info("past exchange rate lists fetched", slog.Int("days", n))
	}

	if err != nil && !errors.Is(err, context.Canceled) {
		s.logger.Warn("fetching past NBS exchange rate lists failed", slog.Any("error", err))
	}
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

	done := func(error) {}
	if s.Track != nil {
		done = s.Track()
	}

	today := s.today()
	list, err := s.Refresh(ctx, today)
	done(err)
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

	s.backfill()

	for {
		wait := s.next(s.now(), fetched, failed).Sub(s.now())
		t := time.NewTimer(max(wait, 0))
		select {
		case <-s.stop:
			t.Stop()
			return
		case <-s.wake:
			t.Stop()
			s.backfill()
		case <-t.C:
			if s.attempt() {
				fetched, failed = s.now(), false
				s.backfill()
			} else {
				failed = true
			}
		}
	}
}

// Converter converts amounts spent on days to one currency, as
// rates.ConvertOn: an amount's dinar value at its own day's list, shown in
// another currency at today's. It records the lists and the currencies it
// converted with.
type Converter struct {
	To string
	// First and Last are the oldest and newest lists used; nil until one
	// is.
	First, Last *models.RateList
	// Used are the currencies converted from or to, but RSD.
	Used map[string]bool

	book  *Book
	today time.Time
}

// Converter converts to to with the book's lists; today is now's day
// (see Day).
func (b *Book) Converter(to string, today time.Time) *Converter {
	return &Converter{To: to, Used: map[string]bool{}, book: b, today: today}
}

// Today is today's list; nil when there is none.
func (c *Converter) Today() *models.RateList { return c.book.On(c.today) }

// Convert converts amount (minor units of from) spent on day, rounded;
// false when a rate it needs is missing.
func (c *Converter) Convert(amount int64, from string, day time.Time) (int64, bool) {
	v, ok := c.Exact(amount, from, day)
	if !ok {
		return 0, false
	}

	return rates.Round(v), true
}

// Exact is Convert before rounding, for adding up amounts exactly (round
// the sum with rates.Round).
func (c *Converter) Exact(amount int64, from string, day time.Time) (*big.Rat, bool) {
	if from == c.To {
		return big.NewRat(amount, 1), true
	}

	var dayList, todayList *models.RateList
	if from != models.DefaultCurrency {
		if dayList = c.book.On(day); dayList == nil {
			return nil, false
		}
	}
	if c.To != models.DefaultCurrency {
		if todayList = c.Today(); todayList == nil {
			return nil, false
		}
	}

	d, err := rates.Dinars(dayList, amount, from)
	if err != nil {
		return nil, false
	}
	v, err := rates.FromDinars(todayList, d, c.To)
	if err != nil {
		return nil, false
	}

	for _, l := range []*models.RateList{dayList, todayList} {
		if l == nil {
			continue
		}
		if c.First == nil || l.Date.Before(c.First.Date) {
			c.First = l
		}
		if c.Last == nil || l.Date.After(c.Last.Date) {
			c.Last = l
		}
	}

	for _, cur := range []string{from, c.To} {
		if cur != models.DefaultCurrency {
			c.Used[cur] = true
		}
	}

	return v, true
}
