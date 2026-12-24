package budgets

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/services/reports"
)

type fakeStore struct {
	b   *models.Budget
	put *models.Budget
}

func (f *fakeStore) Get(context.Context, pgtype.UUID) (models.Budget, error) {
	if f.b == nil {
		return models.Budget{}, repositories.ErrNotFound
	}

	return *f.b, nil
}

func (f *fakeStore) Put(_ context.Context, b models.Budget) (models.Budget, error) {
	f.put = &b
	return b, nil
}

func (f *fakeStore) Delete(context.Context, pgtype.UUID) error {
	if f.b == nil {
		return repositories.ErrNotFound
	}

	return nil
}

type fakeGroups []models.CategoryGroup

func (f fakeGroups) Groups(context.Context, pgtype.UUID) ([]models.CategoryGroup, error) {
	return f, nil
}

// fakeReports answers by the period's first day.
type fakeReports struct {
	by   map[string]reports.Report
	asks []reports.Query
}

func (f *fakeReports) Report(_ context.Context, _ models.Scope, q reports.Query) (reports.Report, error) {
	f.asks = append(f.asks, q)
	r := f.by[q.Spec.From]
	r.Currency = q.Currency
	for _, l := range r.Groups {
		r.Total += l.Total
	}

	return r, nil
}

func TestView(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	food, other, own, gone := models.NewID(), models.NewID(), models.NewID(), models.NewID()
	groups := fakeGroups{{ID: food, Name: "Namirnice", Code: 1}, {ID: own, Name: "Putovanja"}, {ID: other, Name: "Ostalo", Code: 13}}

	rep := &fakeReports{by: map[string]reports.Report{
		// This month: food, and items not sorted yet (Ostalo).
		"2026-12-15": {Groups: []reports.CategoryLine{{ID: food, Total: 300000}, {Total: 50000}}},
		// The three months before.
		"2026-09-15": {Groups: []reports.CategoryLine{{ID: food, Total: 6000000}, {ID: other, Total: 3000000}}},
	}}

	sc := models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	now := func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, loc) }

	// Without a budget: the calendar month, a suggestion by the past.
	rep.by["2026-12-01"] = rep.by["2026-12-15"]
	rep.by["2026-09-01"] = rep.by["2026-09-15"]
	svc := New(&fakeStore{}, groups, rep, loc)
	svc.now = now
	o, err := svc.View(t.Context(), sc, "EUR")
	if err != nil {
		t.Fatal(err)
	}

	if o.Budget != nil || o.From.Format(time.DateOnly) != "2026-12-01" || o.DaysLeft != 8 || o.Currency != "EUR" || o.Spent != 350000 || o.Proposed != 3000000 {
		t.Fatalf("without a budget: %+v", o)
	}

	if got := []int{o.Suggested[0].Share, o.Suggested[1].Share, o.Suggested[2].Share}; got[0] != 6667 || got[1] != 0 || got[2] != 3333 {
		t.Fatalf("suggested %v", got)
	}

	if o.Groups[0].Spent != 300000 || o.Groups[2].Spent != 50000 || o.Groups[0].Allotted != 0 {
		t.Fatalf("groups %+v", o.Groups)
	}

	// With one from the 15th, its currency, and a split with a group
	// since deleted: the rest takes its share.
	b := models.Budget{Amount: 1000000, Currency: "RSD", StartDay: 15, Advanced: true,
		Shares: []models.BudgetShare{{GroupID: food, Share: 3000}, {GroupID: own, Share: 3000}, {GroupID: gone, Share: 4000}}}
	svc = New(&fakeStore{b: &b}, groups, rep, loc)
	svc.now = now
	o, err = svc.View(t.Context(), sc, "EUR")
	if err != nil {
		t.Fatal(err)
	}

	if o.Budget == nil || o.From.Format(time.DateOnly) != "2026-12-15" || o.To.Format(time.DateOnly) != "2027-01-15" || o.DaysLeft != 22 ||
		o.Currency != "RSD" || o.Remaining != 650000 {
		t.Fatalf("with a budget: %+v", o)
	}

	if o.Groups[0].Share != 5000 || o.Groups[1].Share != 5000 || o.Groups[2].Share != 0 || o.Groups[0].Allotted != 500000 || o.Groups[1].Allotted != 500000 {
		t.Fatalf("split %+v", o.Groups)
	}

	// No history at all: a typical household's split, none for its own groups.
	svc = New(&fakeStore{}, groups, &fakeReports{by: map[string]reports.Report{}}, loc)
	svc.now = now
	o, _ = svc.View(t.Context(), sc, "")
	if o.Suggested[0].Share != 9722 || o.Suggested[1].Share != 0 || o.Suggested[2].Share != 278 || o.Proposed != 0 {
		t.Fatalf("typical split %+v", o.Suggested)
	}
}

func TestPut(t *testing.T) {
	a, c := models.NewID(), models.NewID()
	groups := fakeGroups{{ID: a, Code: 1}, {ID: c, Code: 13}}
	sc := models.Scope{HouseholdID: models.NewID()}

	for _, shares := range [][]models.BudgetShare{
		{{GroupID: a, Share: 5000}, {GroupID: c, Share: 4000}},
		{{GroupID: a, Share: 5000}, {GroupID: a, Share: 5000}},
		{{GroupID: a, Share: 5000}, {GroupID: models.NewID(), Share: 5000}},
		{{GroupID: a, Share: -1}, {GroupID: c, Share: 10001}},
		{},
	} {
		svc := New(&fakeStore{}, groups, &fakeReports{}, time.UTC)
		if _, err := svc.Put(t.Context(), sc, models.Budget{Amount: 1, Shares: shares}); !errors.Is(err, ErrInvalidShares) {
			t.Errorf("shares %v: %v", shares, err)
		}
	}

	store := &fakeStore{}
	svc := New(store, groups, &fakeReports{}, time.UTC)
	if _, err := svc.Put(t.Context(), sc, models.Budget{Amount: 1, Shares: []models.BudgetShare{{GroupID: a, Share: 10000}}}); err != nil ||
		store.put.HouseholdID != sc.HouseholdID {
		t.Fatalf("Put: %v, %+v", err, store.put)
	}

	// No shares: the stored split stays, so no group is checked.
	if _, err := svc.Put(t.Context(), sc, models.Budget{Amount: 1}); err != nil || store.put.Shares != nil {
		t.Fatalf("Put without shares: %v, %+v", err, store.put)
	}

	if err := svc.Delete(t.Context(), sc); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete without a budget: %v", err)
	}
}
