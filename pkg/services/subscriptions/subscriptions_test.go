package subscriptions

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/storage"
	"sitnis/pkg/subscription"
)

var belgrade = Belgrade()

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// fakeStore keeps subscriptions in memory, for one household.
type fakeStore struct {
	mu      sync.Mutex
	subs    map[pgtype.UUID]models.Subscription
	charged []pgtype.UUID
	failSet bool
}

func newFakeStore() *fakeStore { return &fakeStore{subs: map[pgtype.UUID]models.Subscription{}} }

func (f *fakeStore) List(_ context.Context, household, owner pgtype.UUID) ([]models.Subscription, error) {
	var out []models.Subscription
	for _, s := range f.subs {
		if s.HouseholdID == household && (!owner.Valid || s.OwnerID == owner) {
			out = append(out, s)
		}
	}

	return out, nil
}

func (f *fakeStore) Get(_ context.Context, household, id pgtype.UUID) (models.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	s, ok := f.subs[id]
	if !ok || s.HouseholdID != household {
		return s, repositories.ErrNotFound
	}

	return s, nil
}

func (f *fakeStore) Insert(_ context.Context, s models.Subscription) error {
	if s.Website != "" {
		s.IconStatus = models.IconPending
	}

	f.subs[s.ID] = s

	return nil
}

func (f *fakeStore) Update(_ context.Context, s models.Subscription) (string, error) {
	old := f.subs[s.ID]
	icon := ""
	if old.Website != s.Website {
		icon, s.IconKey, s.IconStatus = old.IconKey, "", ""
		if s.Website != "" {
			s.IconStatus = models.IconPending
		}
	}

	f.subs[s.ID] = s

	return icon, nil
}

func (f *fakeStore) Cancel(_ context.Context, household, id pgtype.UUID) error {
	s, ok := f.subs[id]
	if !ok || s.HouseholdID != household {
		return repositories.ErrNotFound
	}

	now := time.Now()
	s.CancelledAt = &now
	f.subs[id] = s

	return nil
}

func (f *fakeStore) Resume(_ context.Context, household, id pgtype.UUID, next time.Time) error {
	s := f.subs[id]
	s.CancelledAt, s.AnchorOn, s.NextDueOn = nil, next, next
	f.subs[id] = s

	return nil
}

func (f *fakeStore) Delete(_ context.Context, household, id pgtype.UUID) (string, error) {
	s, ok := f.subs[id]
	if !ok || s.HouseholdID != household {
		return "", repositories.ErrNotFound
	}

	delete(f.subs, id)

	return s.IconKey, nil
}

func (f *fakeStore) DueIDs(_ context.Context, today time.Time) ([]pgtype.UUID, error) {
	var out []pgtype.UUID
	for id, s := range f.subs {
		if !s.Cancelled() && !s.NextDueOn.After(today) {
			out = append(out, id)
		}
	}

	return out, nil
}

// Charge moves the next charge on like the repository, counting charges.
func (f *fakeStore) Charge(_ context.Context, id pgtype.UUID, today time.Time, _ *time.Location) (int, error) {
	s, ok := f.subs[id]
	if !ok || s.Cancelled() || s.NextDueOn.After(today) {
		return 0, nil
	}

	due, next := subscription.Due(subscription.Period{Kind: s.Period, N: s.Months}, s.AnchorOn, s.NextDueOn, today)
	s.NextDueOn = next
	f.subs[id] = s
	f.charged = append(f.charged, id)

	return len(due), nil
}

func (f *fakeStore) PendingIcon(context.Context) (models.Subscription, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, s := range f.subs {
		if s.IconStatus == models.IconPending {
			return s, true, nil
		}
	}

	return models.Subscription{}, false, nil
}

func (f *fakeStore) SetIcon(_ context.Context, id pgtype.UUID, website, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.failSet {
		return false, errors.New("db down")
	}

	s, ok := f.subs[id]
	if !ok || s.Website != website || s.IconStatus != models.IconPending {
		return false, nil
	}

	s.IconKey, s.IconStatus = key, models.IconReady
	if key == "" {
		s.IconStatus = models.IconFailed
	}

	f.subs[id] = s

	return true, nil
}

// memFiles is a storage.Storage in memory.
type memFiles struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (m *memFiles) Put(_ context.Context, key string, r io.Reader, _ storage.Info) error {
	b, err := io.ReadAll(r)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[key] = b

	return err
}

func (m *memFiles) Get(_ context.Context, key string) (io.ReadCloser, storage.Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.files[key]
	if !ok {
		return nil, storage.Info{}, storage.ErrNotFound
	}

	return io.NopCloser(bytes.NewReader(b)), storage.Info{Size: int64(len(b))}, nil
}

func (m *memFiles) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, key)

	return nil
}

type poker struct{ n int }

func (p *poker) Poke() { p.n++ }

var (
	ana   = models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	today = day(2026, 12, 15)
)

func newService(t *testing.T) (*Service, *fakeStore, *memFiles, *poker) {
	t.Helper()

	store, files, p := newFakeStore(), &memFiles{files: map[string][]byte{}}, &poker{}
	svc := New(store, files, belgrade, slog.New(slog.DiscardHandler))
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 0, 30, 0, 0, belgrade) } // 14.12 23:30 UTC
	svc.Icons = p

	return svc, store, files, p
}

func TestToday(t *testing.T) {
	if got := Today(time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC), belgrade); !got.Equal(today) {
		t.Errorf("Today = %v", got)
	}
}

func TestCreate(t *testing.T) {
	svc, store, _, p := newService(t)
	ctx := t.Context()

	for name, sub := range map[string]models.Subscription{
		"no name":        {Amount: 100, Currency: "RSD", Period: subscription.Monthly, NextDueOn: today},
		"no amount":      {Name: "X", Currency: "RSD", Period: subscription.Monthly, NextDueOn: today},
		"bad currency":   {Name: "X", Amount: 100, Currency: "JPY", Period: subscription.Monthly, NextDueOn: today},
		"bad period":     {Name: "X", Amount: 100, Currency: "RSD", Period: "daily", NextDueOn: today},
		"months without": {Name: "X", Amount: 100, Currency: "RSD", Period: subscription.Months, NextDueOn: today},
	} {
		if _, err := svc.Create(ctx, ana, sub); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, err := svc.Create(ctx, ana, models.Subscription{Name: "X", Amount: 100, Currency: "RSD", Period: subscription.Monthly,
		NextDueOn: today.AddDate(0, 0, -1)}); !errors.Is(err, ErrPastDate) {
		t.Errorf("yesterday: %v", err)
	}

	// Due today: charged at once. Its owner is the member by default.
	got, err := svc.Create(ctx, ana, models.Subscription{Name: "Netflix", Amount: 119900, Currency: "RSD", Period: subscription.Monthly,
		NextDueOn: today, Website: "https://netflix.com"})
	if err != nil || got.OwnerID != ana.UserID || got.AddedBy != ana.UserID || !got.AnchorOn.Equal(today) ||
		!got.NextDueOn.Equal(day(2027, 1, 15)) || got.IconStatus != models.IconPending {
		t.Fatalf("Create = %+v, %v", got, err)
	}

	if len(store.charged) != 1 || p.n != 1 {
		t.Errorf("charged %d, icons poked %d", len(store.charged), p.n)
	}

	// Later: not charged yet; no website, no icon.
	if _, err := svc.Create(ctx, ana, models.Subscription{Name: "Teretana", Amount: 400000, Currency: "RSD", Period: subscription.Months,
		Months: 3, NextDueOn: today.AddDate(0, 0, 1)}); err != nil {
		t.Fatal(err)
	}

	if len(store.charged) != 1 || p.n != 1 {
		t.Errorf("later: charged %d, poked %d", len(store.charged), p.n)
	}
}

func TestUpdate(t *testing.T) {
	svc, store, files, p := newService(t)
	ctx := t.Context()

	sub, err := svc.Create(ctx, ana, models.Subscription{Name: "Spotify", Amount: 69900, Currency: "RSD", Period: subscription.Monthly,
		NextDueOn: day(2026, 12, 31), Website: "https://spotify.com"})
	if err != nil {
		t.Fatal(err)
	}

	// The icon came; a new website throws it away and fetches again.
	s := store.subs[sub.ID]
	s.IconKey, s.IconStatus = "households/h/subscriptions/s/icon-1.png", models.IconReady
	store.subs[sub.ID] = s
	files.files[s.IconKey] = []byte("png")

	amount, site := models.Amount(79900), "https://open.spotify.com"
	got, err := svc.Update(ctx, ana, sub.ID, Change{Amount: &amount, Website: &site})
	if err != nil || got.Amount != 79900 || !got.AnchorOn.Equal(day(2026, 12, 31)) || got.IconStatus != models.IconPending || len(files.files) != 0 || p.n != 2 {
		t.Fatalf("Update = %+v, %v; files %v, poked %d", got, err, files.files, p.n)
	}

	// A new period counts from the next charge; a new date re-anchors.
	period, months := subscription.Months, 6
	if got, _ = svc.Update(ctx, ana, sub.ID, Change{Period: &period, Months: &months}); got.Months != 6 || !got.AnchorOn.Equal(day(2026, 12, 31)) {
		t.Fatalf("period: %+v", got)
	}

	next := day(2027, 1, 10)
	if got, _ = svc.Update(ctx, ana, sub.ID, Change{NextDueOn: &next}); !got.AnchorOn.Equal(next) || !got.NextDueOn.Equal(next) {
		t.Fatalf("date: %+v", got)
	}

	past := day(2026, 12, 1)
	if _, err := svc.Update(ctx, ana, sub.ID, Change{NextDueOn: &past}); !errors.Is(err, ErrPastDate) {
		t.Fatalf("past: %v", err)
	}

	// Cancelled: no edits; resumed from a date, today or later.
	if _, err := svc.Cancel(ctx, ana, sub.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Update(ctx, ana, sub.ID, Change{Amount: &amount}); !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancelled update: %v", err)
	}

	if _, err := svc.Resume(ctx, ana, sub.ID, past); !errors.Is(err, ErrPastDate) {
		t.Fatalf("resume in the past: %v", err)
	}

	before := len(store.charged)
	if got, err = svc.Resume(ctx, ana, sub.ID, today); err != nil || got.Cancelled() || len(store.charged) != before+1 {
		t.Fatalf("Resume = %+v, %v", got, err)
	}

	// Another household's is not found.
	other := models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	if _, err := svc.Update(ctx, other, sub.ID, Change{Amount: &amount}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other household: %v", err)
	}

	if err := svc.Delete(ctx, other, sub.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other household's delete: %v", err)
	}

	if err := svc.Delete(ctx, ana, sub.ID); err != nil || len(store.subs) != 0 {
		t.Fatalf("Delete: %v", err)
	}
}

func TestAddToSums(t *testing.T) {
	cancelled := time.Now()
	subs := []models.Subscription{
		{Name: "Netflix", Amount: 119900, Currency: "RSD", Period: subscription.Monthly, AnchorOn: day(2026, 11, 20), NextDueOn: day(2026, 12, 20)},
		// Weekly from Tuesdays: 15, 22 and 29 December are left.
		{Name: "Pijaca", Amount: 100000, Currency: "RSD", Period: subscription.Weekly, AnchorOn: day(2026, 12, 1), NextDueOn: day(2026, 12, 15)},
		// Yearly in March: nothing this month.
		{Name: "Domen", Amount: 1200, Currency: "EUR", Period: subscription.Yearly, AnchorOn: day(2027, 3, 1), NextDueOn: day(2027, 3, 1)},
		{Name: "Otkazano", Amount: 5000, Currency: "RSD", Period: subscription.Monthly, AnchorOn: today, NextDueOn: today, CancelledAt: &cancelled},
	}

	sums := AddToSums([]models.ObligationSum{{Currency: "RSD", Remaining: 500000, ThisMonth: 50000}}, subs, today)
	want := []models.ObligationSum{
		{Currency: "RSD", Remaining: 500000, ThisMonth: 50000 + 119900 + 3*100000, SubscriptionsMonthly: 119900 + 433333},
		{Currency: "EUR", SubscriptionsMonthly: 100},
	}

	if len(sums) != len(want) || sums[0] != want[0] || sums[1] != want[1] {
		t.Errorf("AddToSums = %+v, want %+v", sums, want)
	}
}

type locker struct{ held, released bool }

func (l *locker) TryLock(context.Context) (func(), bool, error) {
	if l.held {
		return func() {}, false, nil
	}

	return func() { l.released = true }, true, nil
}

func TestChargerRun(t *testing.T) {
	store, lk := newFakeStore(), &locker{}
	h := models.NewID()
	for _, s := range []models.Subscription{
		// Two months behind: catches up three charges.
		{ID: models.NewID(), HouseholdID: h, Period: subscription.Monthly, AnchorOn: day(2026, 10, 15), NextDueOn: day(2026, 10, 15)},
		{ID: models.NewID(), HouseholdID: h, Period: subscription.Weekly, AnchorOn: day(2026, 12, 15), NextDueOn: day(2026, 12, 15)},
		{ID: models.NewID(), HouseholdID: h, Period: subscription.Monthly, AnchorOn: day(2026, 12, 16), NextDueOn: day(2026, 12, 16)},
	} {
		store.subs[s.ID] = s
	}

	c := NewCharger(store, lk, belgrade, slog.New(slog.DiscardHandler))
	c.now = func() time.Time { return time.Date(2026, 12, 15, 6, 0, 0, 0, belgrade) }

	sum, err := c.Run(t.Context())
	if want := (Summary{Day: today, Due: 2, Charges: 4}); err != nil || sum != want {
		t.Fatalf("Run = %+v, %v; want %+v", sum, err, want)
	}

	if !lk.released {
		t.Error("lock not released")
	}

	if sum, _ := c.Run(t.Context()); sum.Due != 0 {
		t.Errorf("again: %+v", sum)
	}

	lk.held = true
	if _, err := c.Run(t.Context()); !errors.Is(err, ErrLocked) {
		t.Errorf("locked: %v", err)
	}
}

// fakeFetcher returns an icon for good sites, fails for the others, and
// can change the store while it fetches.
type fakeFetcher struct {
	during func()
}

func (f *fakeFetcher) Fetch(_ context.Context, site string) ([]byte, error) {
	if f.during != nil {
		f.during()
	}

	if site == "https://bad.example" {
		return nil, errors.New("no icon")
	}

	return []byte("png of " + site), nil
}

func TestIcons(t *testing.T) {
	store, files := newFakeStore(), &memFiles{files: map[string][]byte{}}
	fetch := &fakeFetcher{}
	w := NewIcons(store, files, fetch, slog.New(slog.DiscardHandler))
	ctx := t.Context()

	good := models.Subscription{ID: models.NewID(), HouseholdID: models.NewID(), Website: "https://good.example", IconStatus: models.IconPending}
	bad := models.Subscription{ID: models.NewID(), HouseholdID: good.HouseholdID, Website: "https://bad.example", IconStatus: models.IconPending}
	store.subs[good.ID], store.subs[bad.ID] = good, bad

	for w.FetchNext(ctx) {
	}

	if s := store.subs[good.ID]; s.IconStatus != models.IconReady || string(files.files[s.IconKey]) != "png of https://good.example" {
		t.Fatalf("good: %+v", s)
	}

	if s := store.subs[bad.ID]; s.IconStatus != models.IconFailed || s.IconKey != "" || len(files.files) != 1 {
		t.Fatalf("bad: %+v, files %d", s, len(files.files))
	}

	// The website changes while its icon is fetched: the icon is thrown
	// away, and the new website stays pending.
	moved := models.Subscription{ID: models.NewID(), HouseholdID: good.HouseholdID, Website: "https://old.example", IconStatus: models.IconPending}
	store.subs[moved.ID] = moved
	fetch.during = func() {
		store.mu.Lock()
		s := store.subs[moved.ID]
		s.Website = "https://new.example"
		store.subs[moved.ID] = s
		store.mu.Unlock()
		fetch.during = nil
	}

	before := maps.Clone(files.files)
	if !w.FetchNext(ctx) {
		t.Fatal("nothing fetched")
	}

	if s := store.subs[moved.ID]; s.IconStatus != models.IconPending || s.Website != "https://new.example" || len(files.files) != len(before) {
		t.Fatalf("stale: %+v, %d files", s, len(files.files))
	}

	// It can't be recorded: the file goes, and it stays pending.
	store.failSet = true
	if w.FetchNext(ctx) || len(files.files) != len(before) || store.subs[moved.ID].IconStatus != models.IconPending {
		t.Fatalf("unrecorded: %d files, %+v", len(files.files), store.subs[moved.ID])
	}

	// A restart picks it up: Start drains what is pending.
	store.failSet = false
	w2 := NewIcons(store, files, fetch, slog.New(slog.DiscardHandler))
	w2.Start()
	deadline := time.Now().Add(5 * time.Second)
	for {
		store.mu.Lock()
		status := store.subs[moved.ID].IconStatus
		store.mu.Unlock()

		if status == models.IconReady {
			break
		}

		if time.Now().After(deadline) {
			t.Fatal("pending icon not fetched after start")
		}

		time.Sleep(10 * time.Millisecond)
	}

	if err := w2.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSchedule(t *testing.T) {
	cfg := DefaultSchedule()
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, belgrade) }
	if got := cfg.NextDaily(at(1, 5)); !got.Equal(at(1, 6)) {
		t.Errorf("before 06:00: %v", got)
	}

	if got := cfg.NextDaily(at(1, 6)); !got.Equal(at(2, 6)) {
		t.Errorf("at 06:00: %v", got)
	}

	if got := cfg.FirstRun(at(1, 15)); !got.Equal(at(1, 15).Add(cfg.CatchUpDelay)) {
		t.Errorf("catch up: %v", got)
	}
}
