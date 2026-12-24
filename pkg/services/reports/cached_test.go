package reports

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/cache"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories/stats"
)

// countingStore counts the reports computed: each sums this period's
// totals and the previous one's.
type countingStore struct {
	Store
	n *atomic.Int32
}

func (s countingStore) Totals(ctx context.Context, f stats.Filter) ([]stats.CurrencyTotal, error) {
	s.n.Add(1)
	return s.Store.Totals(ctx, f)
}

func TestCachedReport(t *testing.T) {
	var n atomic.Int32
	s := newReports(fakeRates{}, 2)
	s.store = countingStore{Store: s.store, n: &n}
	gens := cache.NewGenerations()
	c := NewCached(s, cache.New[Report]("report", gens, cache.DefaultConfig(), nil))
	ctx := context.Background()

	id := func(b byte) pgtype.UUID { return pgtype.UUID{Bytes: [16]byte{b}, Valid: true} }
	home, other := id(1), id(2)
	ana := models.Scope{UserID: id(10), HouseholdID: home}
	marko := models.Scope{UserID: id(11), HouseholdID: home}
	month := Query{Spec: Spec{Kind: CalendarMonth}}

	computed := func() int {
		t.Helper()
		return int(n.Swap(0)) / 2
	}
	report := func(sc models.Scope, q Query) Report {
		t.Helper()
		r, err := c.Report(ctx, sc, q)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	first := report(ana, month)
	again := report(ana, month)
	if got := computed(); got != 1 {
		t.Fatalf("computed %d times for the same report, want 1", got)
	}
	if again.Total != first.Total || again.Total == 0 {
		t.Errorf("the cached report differs: %d, %d", again.Total, first.Total)
	}

	// Every input of a report gets a report of its own.
	variants := []struct {
		name string
		sc   models.Scope
		q    Query
	}{
		{"another member", marko, month},
		{"one member's", ana, Query{Spec: month.Spec, Owner: ana.UserID}},
		{"in euros", ana, Query{Spec: month.Spec, Currency: "EUR"}},
		{"counted when bought", ana, Query{Spec: month.Spec, Basis: stats.Bought}},
		{"another period", ana, Query{Spec: Spec{Kind: LastWeek}}},
		{"an earlier month", ana, Query{Spec: Spec{Kind: CalendarMonth, Offset: -1}}},
	}
	for _, v := range variants {
		report(v.sc, v.q)
		if got := computed(); got != 1 {
			t.Errorf("%s: computed %d times, want 1 (a report of its own)", v.name, got)
		}
	}

	gens.Bump(other)
	report(ana, month)
	if got := computed(); got != 0 {
		t.Error("another household's write invalidated the report")
	}

	gens.Bump(home)
	report(ana, month)
	if got := computed(); got != 1 {
		t.Error("a write to the household left the old report in use")
	}

	gens.BumpAll() // e.g. a new exchange rate list
	report(ana, month)
	if got := computed(); got != 1 {
		t.Error("BumpAll left the old report in use")
	}

	// A new day moves the periods.
	s.now = func() time.Time { return time.Date(2026, 12, 3, 9, 0, 0, 0, s.loc) }
	report(ana, month)
	if got := computed(); got != 1 {
		t.Error("the next day used the day before's report")
	}
}
