package reports

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/rates"
	"sitnis/pkg/repositories/stats"
	ratesvc "sitnis/pkg/services/rates"
)

type fakeStore struct {
	cur, prev time.Time // From of the current and previous period
	members   int
}

func (f fakeStore) isPrev(fl stats.Filter) bool { return fl.From.Equal(f.prev) }

func (f fakeStore) Totals(_ context.Context, fl stats.Filter) ([]stats.CurrencyTotal, error) {
	if f.isPrev(fl) {
		return []stats.CurrencyTotal{{Currency: "RSD", Total: 100000, Count: 4}}, nil
	}
	return []stats.CurrencyTotal{
		{Currency: "EUR", Total: 1250, Count: 1},
		{Currency: "GBP", Total: 999, Count: 1},
		{Currency: "RSD", Total: 50000, Count: 3},
	}, nil
}

func (f fakeStore) Categories(_ context.Context, fl stats.Filter) ([]stats.CategoryTotal, error) {
	food, drinks := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	groceries := pgtype.UUID{Bytes: [16]byte{9}, Valid: true}
	if f.isPrev(fl) {
		return []stats.CategoryTotal{{Category: food, Name: "Hrana", Currency: "RSD", Total: 100000, Group: groceries, GroupName: "Namirnice"}}, nil
	}
	return []stats.CategoryTotal{
		{Category: food, Name: "Hrana", Currency: "RSD", Total: 30000, Group: groceries, GroupName: "Namirnice"},
		{Category: food, Name: "Hrana", Currency: "EUR", Total: 1250, Group: groceries, GroupName: "Namirnice"},
		{Category: drinks, Name: "Sokovi", Currency: "RSD", Total: 5000, Group: groceries, GroupName: "Namirnice"},
		{Name: "", Currency: "RSD", Total: 20000},
		{Name: "", Currency: "GBP", Total: 999},
		{Currency: "RSD", Total: 4000, Group: groceries, GroupName: "Namirnice", WholeBill: true},
	}, nil
}

func (f fakeStore) Buckets(_ context.Context, _ stats.Filter, bucket, _ string) ([]stats.BucketTotal, error) {
	return []stats.BucketTotal{
		{Start: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Currency: "RSD", Total: 50000},
		{Start: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Currency: "EUR", Total: 1250},
	}, nil
}

func (f fakeStore) Merchants(context.Context, stats.Filter) ([]stats.MerchantTotal, error) {
	out := []stats.MerchantTotal{
		{TaxID: "100", Name: "Maxi", Currency: "RSD", Total: 30000, Count: 2},
		{TaxID: "100", Name: "Maxi", Currency: "EUR", Total: 1250, Count: 1},
	}
	for i := range 12 {
		out = append(out, stats.MerchantTotal{Name: string(rune('a' + i)), Currency: "RSD", Total: int64(100 + i), Count: 1})
	}
	return out, nil
}

func (f fakeStore) TopItems(_ context.Context, _ stats.Filter, n int) ([]stats.ItemTotal, error) {
	if n != TopItems {
		return nil, nil
	}
	item := func(name, cur string, total int64) stats.ItemTotal {
		return stats.ItemTotal{ID: models.NewID(), ExpenseID: models.NewID(), Name: name, Quantity: 1000, Total: total, Currency: cur, Merchant: "M"}
	}
	return []stats.ItemTotal{
		item("Kafa", "EUR", 2000), // 2353.00 RSD: first
		item("Čaj", "GBP", 9999),  // no rate: left out
		item("A", "RSD", 200000), item("B", "RSD", 150000), item("C", "RSD", 100000), item("D", "RSD", 500), item("E", "RSD", 400),
	}, nil
}

func (f fakeStore) Members(context.Context, stats.Filter) ([]stats.MemberTotal, error) {
	return []stats.MemberTotal{{Owner: pgtype.UUID{Bytes: [16]byte{9}, Valid: true}, Currency: "EUR", Total: 1250}}, nil
}

func (f fakeStore) MemberCount(context.Context, pgtype.UUID) (int, error) { return f.members, nil }

// fakeRates has the 2nd of December's list, and with older that of the
// 10th of November for the days before the 2nd.
type fakeRates struct {
	err   error
	older bool
}

func (r fakeRates) On(_ context.Context, day time.Time) (models.RateList, error) {
	if r.err != nil {
		return models.RateList{}, r.err
	}
	if r.older && day.Before(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)) {
		return models.RateList{No: 215, Date: time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
			Rates: map[string]models.Rate{"EUR": {Unit: 1, Middle: big.NewRat(117, 1)}}}, nil
	}
	return models.RateList{No: 230, Date: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		Rates: map[string]models.Rate{"EUR": {Unit: 1, Middle: big.NewRat(11765, 100)}}}, nil
}

type fakeUsers struct{}

func (fakeUsers) GetByID(context.Context, pgtype.UUID) (models.User, error) {
	return models.User{Currency: "RSD"}, nil
}

func newReports(rates Rates, members int) *Service {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	s := New(fakeStore{
		cur:     time.Date(2026, 12, 1, 0, 0, 0, 0, loc),
		prev:    time.Date(2026, 11, 1, 0, 0, 0, 0, loc),
		members: members,
	}, rates, fakeUsers{}, loc)
	s.now = func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, loc) }
	return s
}

func TestReport(t *testing.T) {
	r, err := newReports(fakeRates{}, 2).Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}})
	if err != nil {
		t.Fatal(err)
	}

	// 12.50 EUR at 117.65 = 1470.63 RSD; GBP has no rate.
	if r.Currency != "RSD" || r.Total != 50000+147063 || r.Count != 5 || r.PreviousTotal != 100000 {
		t.Fatalf("totals: %d (%d), previous %d", r.Total, r.Count, r.PreviousTotal)
	}

	if len(r.Unconverted) != 1 || r.Unconverted[0].Currency != "GBP" || r.Unconverted[0].Original != 999 {
		t.Fatalf("unconverted %+v", r.Unconverted)
	}

	if r.Rates == nil || r.Rates.No != 230 || len(r.RatesUsed) != 1 || r.RatesUsed[0] != "EUR" {
		t.Fatalf("rates used %v", r.RatesUsed)
	}

	// Receipts without items in a group are a line of their own.
	if len(r.Categories) != 4 || r.Categories[0].Name != "Hrana" || r.Categories[0].Total != 30000+147063 || r.Categories[0].Previous != 100000 ||
		r.Categories[1].ID.Valid || r.Categories[1].Total != 20000 || r.Categories[2].Total != 5000 ||
		!r.Categories[3].WholeBill || r.Categories[3].Name != "Namirnice" || r.Categories[3].Total != 4000 {
		t.Fatalf("categories %+v", r.Categories)
	}

	// Groups sum their categories and receipts; uncategorized spending stays apart.
	if len(r.Groups) != 2 || r.Groups[0].Name != "Namirnice" || r.Groups[0].Total != 30000+147063+5000+4000 || r.Groups[0].Previous != 100000 ||
		r.Groups[1].ID.Valid || r.Groups[1].Total != 20000 {
		t.Fatalf("groups %+v", r.Groups)
	}

	// December by day: 31 points, the 2nd has everything.
	if len(r.OverTime) != 31 || r.OverTime[1].Total != 50000+147063 || r.OverTime[0].Total != 0 {
		t.Fatalf("over time: %d points, %+v", len(r.OverTime), r.OverTime[:3])
	}

	if len(r.Merchants) != TopMerchants || r.Merchants[0].TaxID != "100" || r.Merchants[0].Total != 30000+147063 || r.Merchants[0].Count != 3 {
		t.Fatalf("merchants %+v", r.Merchants[:2])
	}

	// Ranked after conversion; 5 at most; GBP has no rate.
	if len(r.Items) != TopItems || r.Items[0].Name != "Kafa" || r.Items[0].Total != 235300 || r.Items[0].Original != 2000 || r.Items[0].Currency != "EUR" ||
		r.Items[1].Name != "A" || r.Items[4].Name != "D" {
		t.Fatalf("items %+v", r.Items)
	}

	if len(r.Members) != 1 || r.Members[0].Total != 147063 {
		t.Fatalf("members %+v", r.Members)
	}
}

func TestReportWithoutRates(t *testing.T) {
	r, err := newReports(fakeRates{err: ratesvc.ErrNoRates}, 1).Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}})
	if err != nil {
		t.Fatal(err)
	}

	// Dinars still add up; foreign amounts are reported apart.
	if r.Total != 50000 || len(r.Unconverted) != 2 || r.Rates != nil || r.Members != nil {
		t.Fatalf("total %d, unconverted %+v", r.Total, r.Unconverted)
	}
}

func TestBucketStarts(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	p := Period{From: time.Date(2026, 10, 1, 0, 0, 0, 0, loc), To: time.Date(2027, 1, 1, 0, 0, 0, 0, loc)}
	weeks := bucketStarts(p, Week)
	if weeks[0].Format(time.DateOnly) != "2026-09-28" || weeks[len(weeks)-1].Format(time.DateOnly) != "2026-12-28" || len(weeks) != 14 {
		t.Fatalf("weeks %v … %v (%d)", weeks[0], weeks[len(weeks)-1], len(weeks))
	}

	if months := bucketStarts(p, Month); len(months) != 3 || months[2].Format(time.DateOnly) != "2026-12-01" {
		t.Fatalf("months %v", months)
	}
}

func TestReportInEuros(t *testing.T) {
	r, err := newReports(fakeRates{}, 1).Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}, Currency: "EUR"})
	if err != nil {
		t.Fatal(err)
	}

	list, _ := fakeRates{}.On(context.Background(), time.Time{})
	dinars, err := rates.Convert(list, 50000, "RSD", "EUR")
	if err != nil {
		t.Fatal(err)
	}

	// 500.00 RSD in euros, plus 12.50 EUR as is; GBP has no rate.
	if r.Currency != "EUR" || r.Requested != "" || r.Total != dinars+1250 || len(r.Unconverted) != 1 {
		t.Fatalf("currency %s (requested %q), total %d, unconverted %+v", r.Currency, r.Requested, r.Total, r.Unconverted)
	}

	// The euro's own rate is what the dinars went through; RSD has none.
	if r.Rates == nil || len(r.RatesUsed) != 1 || r.RatesUsed[0] != "EUR" {
		t.Fatalf("rates used %v", r.RatesUsed)
	}
}

func TestReportFallsBackToDinars(t *testing.T) {
	cases := []struct {
		name     string
		rates    fakeRates
		currency string
	}{
		{"no rate for CHF", fakeRates{}, "CHF"},
		{"no list at all", fakeRates{err: ratesvc.ErrNoRates}, "EUR"},
	}

	for _, c := range cases {
		r, err := newReports(c.rates, 1).Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}, Currency: c.currency})
		if err != nil {
			t.Fatal(err)
		}

		if r.Currency != "RSD" || r.Requested != c.currency {
			t.Errorf("%s: currency %s, requested %q", c.name, r.Currency, r.Requested)
		}

		if c.rates.err == nil && r.Total != 50000+147063 {
			t.Errorf("%s: total %d, want the dinar report's", c.name, r.Total)
		}
	}
}

// basisStore records the filters it was asked for, and has plans' fees
// among its categories.
type basisStore struct {
	fakeStore
	filters *[]stats.Filter
}

func (s basisStore) Totals(ctx context.Context, fl stats.Filter) ([]stats.CurrencyTotal, error) {
	*s.filters = append(*s.filters, fl)
	return s.fakeStore.Totals(ctx, fl)
}

func (s basisStore) Categories(_ context.Context, fl stats.Filter) ([]stats.CategoryTotal, error) {
	*s.filters = append(*s.filters, fl)
	if s.isPrev(fl) {
		return []stats.CategoryTotal{{Currency: "RSD", Total: 300, Fees: true}}, nil
	}

	return []stats.CategoryTotal{{Currency: "RSD", Total: 500, Fees: true}, {Currency: "RSD", Total: 20000}}, nil
}

// Spending counts when paid unless asked otherwise, the previous period
// the same way; plans' fees are a line of their own by category and by
// group.
func TestReportBasis(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	for _, c := range []struct{ asked, want stats.Basis }{{"", stats.Paid}, {stats.Paid, stats.Paid}, {stats.Bought, stats.Bought}} {
		var filters []stats.Filter
		store := basisStore{fakeStore{cur: time.Date(2026, 12, 1, 0, 0, 0, 0, loc), prev: time.Date(2026, 11, 1, 0, 0, 0, 0, loc), members: 1}, &filters}
		s := New(store, fakeRates{}, fakeUsers{}, loc)
		s.now = func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, loc) }

		r, err := s.Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}, Basis: c.asked})
		if err != nil {
			t.Fatal(err)
		}

		if r.Basis != c.want || len(filters) != 4 {
			t.Fatalf("%q: basis %q, %d queries", c.asked, r.Basis, len(filters))
		}

		for _, f := range filters {
			if f.Basis != c.want {
				t.Errorf("%q: asked for %+v", c.asked, f)
			}
		}

		var fees, groupFees *CategoryLine
		for i := range r.Categories {
			if r.Categories[i].Fees {
				fees = &r.Categories[i]
			}
		}
		for i := range r.Groups {
			if r.Groups[i].Fees {
				groupFees = &r.Groups[i]
			}
		}

		if fees == nil || fees.Total != 500 || fees.Previous != 300 || fees.ID.Valid || len(r.Categories) != 2 ||
			groupFees == nil || groupFees.Total != 500 || len(r.Groups) != 2 {
			t.Fatalf("%q: categories %+v, groups %+v", c.asked, r.Categories, r.Groups)
		}
	}
}

// perDayStore has 10 EUR spent on the 1st of December and 10 on the 2nd.
type perDayStore struct{ fakeStore }

func (perDayStore) Totals(_ context.Context, fl stats.Filter) ([]stats.CurrencyTotal, error) {
	return []stats.CurrencyTotal{
		{Currency: "EUR", Day: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Total: 1000, Count: 2},
		{Currency: "EUR", Day: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Total: 1000},
	}, nil
}

// Each amount converts at its own day's list: a newer list doesn't change
// what was spent before it.
func TestReportConvertsPerDay(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	s := New(perDayStore{fakeStore{cur: time.Date(2026, 12, 1, 0, 0, 0, 0, loc), prev: time.Date(2026, 11, 1, 0, 0, 0, 0, loc)}},
		fakeRates{older: true}, fakeUsers{}, loc)
	s.now = func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, loc) }

	r, err := s.Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}})
	if err != nil {
		t.Fatal(err)
	}

	// 10 EUR at 117 on the 1st, 10 at 117.65 on the 2nd.
	if r.Total != 117000+117650 || r.Count != 2 {
		t.Fatalf("total %d (%d)", r.Total, r.Count)
	}

	if len(r.ByCurrency) != 1 || r.ByCurrency[0] != (CurrencyLine{Currency: "EUR", Original: 2000, Converted: 234650, Count: 2}) {
		t.Fatalf("by currency %+v", r.ByCurrency)
	}

	if r.Rates == nil || r.FirstRates == nil || r.Rates.No != 230 || r.FirstRates.No != 215 {
		t.Fatalf("lists %+v %+v", r.Rates, r.FirstRates)
	}
}

type rsdDaysStore struct{ fakeStore }

func (rsdDaysStore) Totals(_ context.Context, fl stats.Filter) ([]stats.CurrencyTotal, error) {
	var out []stats.CurrencyTotal
	for d := 1; d <= 3; d++ {
		out = append(out, stats.CurrencyTotal{Currency: "RSD", Day: time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC), Total: 50, Count: 1})
	}
	return out, nil
}

// Dinars shown in euros: at today's rate, whatever their day, added up
// exactly and rounded once (three 0,50 RSD days are 1,50 RSD: one cent,
// though each alone rounds to none).
func TestReportRoundsOnce(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	s := New(rsdDaysStore{fakeStore{cur: time.Date(2026, 12, 1, 0, 0, 0, 0, loc), prev: time.Date(2026, 11, 1, 0, 0, 0, 0, loc)}},
		fakeRates{older: true}, fakeUsers{}, loc)
	s.now = func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, loc) }

	r, err := s.Report(context.Background(), models.Scope{}, Query{Spec: Spec{Kind: CalendarMonth}, Currency: "EUR"})
	if err != nil {
		t.Fatal(err)
	}

	if r.Currency != "EUR" || r.Total != 1 || len(r.ByCurrency) != 1 || r.ByCurrency[0].Converted != 1 {
		t.Fatalf("%s %d %+v", r.Currency, r.Total, r.ByCurrency)
	}
}
