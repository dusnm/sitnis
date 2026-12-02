package rates

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"sync"
	"testing"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

type memStore struct {
	mu      sync.Mutex
	lists   []models.RateList
	fetched time.Time
	clock   func() time.Time
}

func (m *memStore) Save(_ context.Context, l models.RateList) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lists = append(m.lists, l)
	if m.clock != nil {
		m.fetched = m.clock()
	}
	return nil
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
}

func (f *fetcher) Fetch(_ context.Context, _ time.Time) (models.RateList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return models.RateList{}, f.err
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
	_ = store.Save(context.Background(), models.RateList{No: 2, Date: f.date.AddDate(0, 0, 1)})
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
