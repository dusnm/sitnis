package rates

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"slices"
	"sync"
	"testing"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/rates"
	"sitnis/pkg/repositories"
)

type memStore struct {
	mu      sync.Mutex
	lists   []models.RateList
	fetched time.Time
	clock   func() time.Time
	// needed are the days with spending; asked those saved with a day.
	needed []time.Time
	asked  map[time.Time]time.Time
}

func (m *memStore) Save(_ context.Context, l models.RateList, day time.Time, daily bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lists = slices.DeleteFunc(m.lists, func(x models.RateList) bool { return x.Date.Equal(l.Date) })
	m.lists = append(m.lists, l)
	if m.clock != nil && daily {
		m.fetched = m.clock()
	}
	if !day.IsZero() {
		if m.asked == nil {
			m.asked = map[time.Time]time.Time{}
		}
		m.asked[day] = l.Date
	}
	return nil
}

func (m *memStore) Earliest(context.Context) (models.RateList, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best *models.RateList
	for i := range m.lists {
		if best == nil || m.lists[i].Date.Before(best.Date) {
			best = &m.lists[i]
		}
	}
	if best == nil {
		return models.RateList{}, repositories.ErrNotFound
	}
	return *best, nil
}

func (m *memStore) Uncovered(_ context.Context, before time.Time, limit int) ([]time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []time.Time
	for _, d := range m.needed {
		_, asked := m.asked[d]
		dated := slices.ContainsFunc(m.lists, func(l models.RateList) bool { return l.Date.Equal(d) })
		if d.Before(before) && !asked && !dated {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b time.Time) int { return b.Compare(a) })
	return out[:min(len(out), limit)], nil
}

func (m *memStore) LastFetched(context.Context) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.lists) == 0 {
		return time.Time{}, repositories.ErrNotFound
	}
	return m.fetched, nil
}

func (m *memStore) Latest(_ context.Context, day time.Time) (models.RateList, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best *models.RateList
	for i := range m.lists {
		l := &m.lists[i]
		if !l.Date.After(day) && (best == nil || l.Date.After(best.Date)) {
			best = l
		}
	}
	if best == nil {
		return models.RateList{}, repositories.ErrNotFound
	}
	return *best, nil
}

type fetcher struct {
	mu    sync.Mutex
	calls int
	date  time.Time // the list date the NBS answers with
	err   error
	// byDate, when set, answers each date with its own list, an earlier
	// one on weekends (No is the day of the month, USD 100 + it).
	byDate bool
	asked  []time.Time
}

func (f *fetcher) Fetch(_ context.Context, date time.Time) (models.RateList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.asked = append(f.asked, date)
	if f.err != nil {
		return models.RateList{}, f.err
	}
	if f.byDate {
		for date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			date = date.AddDate(0, 0, -1)
		}
		return models.RateList{No: date.Day(), Date: date, Rates: map[string]models.Rate{
			"USD": {Unit: 1, Middle: big.NewRat(int64(100+date.Day()), 1)},
		}}, nil
	}
	return models.RateList{No: 1, Date: f.date, Rates: map[string]models.Rate{"EUR": {Unit: 1, Middle: big.NewRat(11765, 100)}}}, nil
}

func newService(store Store, f Fetcher, now time.Time) *Service {
	s := New(store, f, DefaultSchedule(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.now = func() time.Time { return now }
	return s
}

func TestNext(t *testing.T) {
	loc := DefaultSchedule().Location
	s := newService(&memStore{}, &fetcher{}, time.Now())
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, loc) }
	never := time.Time{}

	for _, c := range []struct {
		name    string
		now     time.Time
		fetched time.Time
		failed  bool
		want    time.Time
	}{
		{"before 08:05", at(2, 3, 0), at(1, 8, 5), false, at(2, 8, 5)},
		{"due", at(2, 9, 30), at(1, 8, 5), false, at(2, 9, 30)},
		{"fetched only before 08:05 today", at(2, 9, 30), at(2, 3, 0), false, at(2, 9, 30)},
		// On a weekend the NBS answers with Friday's list: still done.
		{"done today", at(2, 8, 6), at(2, 8, 5), false, at(3, 8, 5)},
		{"retry after a failure", at(2, 8, 5), at(1, 8, 5), true, at(2, 8, 35)},
		{"last retry may pass noon", at(2, 11, 50), at(1, 8, 5), true, at(2, 12, 20)},
		{"window over", at(2, 12, 1), at(1, 8, 5), true, at(3, 8, 5)},
		{"window over, never fetched", at(2, 13, 0), never, false, at(3, 8, 5)},
	} {
		if got := s.next(c.now, c.fetched, c.failed); !got.Equal(c.want) {
			t.Errorf("%s: next = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLatestAndConvert(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store := &memStore{}
	f := &fetcher{date: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}
	s := newService(store, f, now)

	if _, err := s.Latest(context.Background()); !errors.Is(err, ErrNoRates) {
		t.Fatalf("no lists yet: %v", err)
	}

	if _, err := s.Refresh(context.Background(), f.date); err != nil {
		t.Fatal(err)
	}

	v, list, err := s.Convert(context.Background(), 1250, "EUR", "RSD")
	if err != nil || v != 147063 || list.No != 1 {
		t.Fatalf("Convert = %d %d %v", v, list.No, err)
	}

	// A list dated tomorrow isn't in effect yet.
	_ = store.Save(context.Background(), models.RateList{No: 2, Date: f.date.AddDate(0, 0, 1)}, time.Time{}, true)
	s.cached = nil
	if l, _ := s.Latest(context.Background()); l.No != 1 {
		t.Fatalf("tomorrow's list used: %d", l.No)
	}
}

// fetches starts a service at now and reports how many fetches it made.
func fetches(t *testing.T, store *memStore, now time.Time) int {
	t.Helper()

	f := &fetcher{date: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)}
	s := newService(store, f, now)
	store.clock = s.now
	s.Start()
	time.Sleep(100 * time.Millisecond)
	_ = s.Close()

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls
}

func TestStart(t *testing.T) {
	loc := DefaultSchedule().Location
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, loc) }

	// Nothing stored: fetch at once, whatever the time.
	store := &memStore{}
	if n := fetches(t, store, at(5, 16)); n != 1 {
		t.Fatalf("empty store: %d fetches", n)
	}

	// Fetched at 16:00 on the 5th: a restart that day doesn't fetch again,
	// nor one at night, before the next 08:05.
	for _, now := range []time.Time{at(5, 17), at(6, 3)} {
		if n := fetches(t, store, now); n != 0 {
			t.Fatalf("restart at %v: %d fetches", now, n)
		}
	}

	// The next day after 08:05 it's due, once (a Saturday: the NBS has
	// Friday's list, which counts).
	if n := fetches(t, store, at(6, 9)); n != 1 {
		t.Fatalf("due: %d fetches", n)
	}

	if n := fetches(t, store, at(6, 10)); n != 0 {
		t.Fatalf("after today's fetch: %d fetches", n)
	}
}

func date(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

// A past day keeps converting at its own list after newer ones come; a
// day still to come converts at today's; one before every list at the
// earliest.
func TestOn(t *testing.T) {
	ctx := context.Background()
	store := &memStore{}
	f := &fetcher{byDate: true}
	s := newService(store, f, time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC))

	if _, err := s.On(ctx, date(12, 1)); !errors.Is(err, ErrNoRates) {
		t.Fatalf("no lists: %v", err)
	}

	for _, d := range []int{2, 4} {
		if _, err := s.Refresh(ctx, date(12, d)); err != nil {
			t.Fatal(err)
		}
	}

	// A USD expense on Thursday the 3rd: the 2nd's list, 102 RSD per USD.
	conv := func(day time.Time) int64 {
		t.Helper()
		list, err := s.On(ctx, day)
		if err != nil {
			t.Fatal(err)
		}
		v, err := rates.Convert(list, 1000, "USD", "RSD")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	if v := conv(date(12, 3)); v != 102000 {
		t.Fatalf("10 USD on the 3rd = %d, want 1020.00 RSD", v)
	}

	// Newer lists arrive: the 3rd keeps its value (cached or not).
	for _, d := range []int{15, 16} {
		if _, err := s.Refresh(ctx, date(12, d)); err != nil {
			t.Fatal(err)
		}
	}
	if v := conv(date(12, 3)); v != 102000 {
		t.Fatalf("after newer lists: %d", v)
	}

	// The backfilled list of the 3rd itself then takes over.
	if _, err := s.Refresh(ctx, date(12, 3)); err != nil {
		t.Fatal(err)
	}
	if v := conv(date(12, 3)); v != 103000 {
		t.Fatalf("with the 3rd's own list: %d", v)
	}

	// Still to come: today's (the 16th's); before every list: the 2nd's.
	if v := conv(date(12, 30)); v != 116000 {
		t.Fatalf("a day to come: %d", v)
	}
	if v := conv(date(11, 20)); v != 102000 {
		t.Fatalf("before every list: %d", v)
	}
}

// Backfill asks for each past day with spending whose list isn't known,
// once: a weekend day answered with Friday's list is recorded too.
func TestBackfill(t *testing.T) {
	ctx := context.Background()
	store := &memStore{needed: []time.Time{date(12, 5), date(12, 4), date(12, 16), date(12, 1)}}
	f := &fetcher{byDate: true}
	s := newService(store, f, time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC))
	s.sched.Pause = 0
	_ = store.Save(ctx, models.RateList{No: 1, Date: date(12, 1)}, time.Time{}, true)

	n, err := s.Backfill(ctx)
	if err != nil || n != 2 {
		t.Fatalf("Backfill = %d, %v", n, err)
	}

	// Today waits for the daily fetch; the 1st has its list.
	if want := []time.Time{date(12, 5), date(12, 4)}; !slices.Equal(f.asked, want) {
		t.Fatalf("asked for %v, want %v", f.asked, want)
	}

	if got := store.asked[date(12, 5)]; !got.Equal(date(12, 4)) {
		t.Fatalf("Saturday the 5th recorded with %v", got)
	}

	if n, err := s.Backfill(ctx); err != nil || n != 0 || len(f.asked) != 2 {
		t.Fatalf("again: %d, %v, %d fetches", n, err, len(f.asked))
	}

	// Failures stop it after a few in a row; the days are asked again.
	store.needed = append(store.needed, date(11, 2), date(11, 3), date(11, 4), date(11, 5))
	f.err = errors.New("down")
	if n, err := s.Backfill(ctx); err == nil || n != 0 || len(f.asked) != 2+backfillFailures {
		t.Fatalf("failing: %d, %v, %d fetches", n, err, len(f.asked))
	}
}

// Today's own list may come later in the day: asking for today before it
// does isn't recorded.
func TestRefreshRecordsDay(t *testing.T) {
	ctx := context.Background()
	store := &memStore{}
	f := &fetcher{date: date(12, 15)}
	s := newService(store, f, time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC))

	if _, err := s.Refresh(ctx, date(12, 16)); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.asked[date(12, 16)]; ok {
		t.Fatal("today recorded with yesterday's list")
	}

	if _, err := s.Refresh(ctx, date(12, 14)); err != nil {
		t.Fatal(err)
	}
	if got := store.asked[date(12, 14)]; !got.Equal(date(12, 15)) {
		t.Fatalf("the 14th: %v", got)
	}
}
