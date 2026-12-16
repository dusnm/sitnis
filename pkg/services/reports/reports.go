// Package reports summarizes a household's spending over a period, in
// one currency: an amount in another currency keeps its dinar value at
// the NBS official middle rate of the day it counts, shown in a currency
// other than dinars at today's rate (see services/rates.Converter). Amounts that can't be converted (no rate) are reported
// apart, never dropped silently. When the currency asked for has no rate
// itself, the report is in dinars (Report.Requested says so).
package reports

import (
	"cmp"
	"context"
	"math/big"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/rates"
	"sitnis/pkg/repositories/stats"
	ratesvc "sitnis/pkg/services/rates"
)

// TopMerchants is how many merchants a report lists.
const TopMerchants = 10

// TopItems is how many of the most expensive items a report lists.
const TopItems = 5

// Store sums spending; *repositories/stats.Repository implements it.
type Store interface {
	Totals(ctx context.Context, f stats.Filter) ([]stats.CurrencyTotal, error)
	Categories(ctx context.Context, f stats.Filter) ([]stats.CategoryTotal, error)
	Buckets(ctx context.Context, f stats.Filter, bucket, tz string) ([]stats.BucketTotal, error)
	Merchants(ctx context.Context, f stats.Filter) ([]stats.MerchantTotal, error)
	TopItems(ctx context.Context, f stats.Filter, n int) ([]stats.ItemTotal, error)
	Members(ctx context.Context, f stats.Filter) ([]stats.MemberTotal, error)
	MemberCount(ctx context.Context, householdID pgtype.UUID) (int, error)
}

// Rates gives the exchange rate list in effect on a day;
// *services/rates.Service implements it.
type Rates interface {
	On(ctx context.Context, day time.Time) (models.RateList, error)
}

// Users gives the user's currency; *repositories/users.Repository
// implements it.
type Users interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
}

// Query asks for a report.
type Query struct {
	Spec Spec
	// Owner limits it to one member's expenses; invalid for all.
	Owner pgtype.UUID
	// Currency to report in; empty for the user's own.
	Currency string
	// Basis is when spending counts: when paid (the default) or bought.
	Basis stats.Basis
}

// Report is spending in a period, all in Currency.
type Report struct {
	Period, Previous Period
	Bucket           Bucket
	// Basis is when spending counted, stats.Paid or stats.Bought.
	Basis    stats.Basis
	Currency string
	// Requested is the currency asked for when the report is in RSD
	// instead, because there was no rate for it; empty otherwise.
	Requested string
	// Rates is the newest list conversions used, and FirstRates the
	// oldest (the same one when they used one); nil when nothing needed
	// one or no list is available. An amount's dinar value is at its own
	// day's list; in another currency, at today's.
	Rates, FirstRates *models.RateList
	// RatesUsed are the currencies converted.
	RatesUsed []string

	Total, PreviousTotal int64
	Count                int
	Categories           []CategoryLine
	// Groups are the categories summed by their groups; ID is invalid
	// for uncategorized spending.
	Groups    []CategoryLine
	OverTime  []Point
	Merchants []MerchantLine
	// Items are the most expensive item lines, at most TopItems.
	Items []ItemLine
	// Members is set when the household has more than one member.
	Members     []MemberLine
	ByCurrency  []CurrencyLine
	Unconverted []CurrencyLine
}

// CategoryLine is one category; ID is invalid for uncategorized spending.
type CategoryLine struct {
	ID              pgtype.UUID
	Name            string
	Total, Previous int64
	// WholeBill marks receipts without items in a group: ID and Name are
	// then the group's.
	WholeBill bool
	// Fees marks the payment plans' fees, by category and by group: ID
	// is invalid and Name empty.
	Fees bool
}

// Point is spending in the bucket starting on Start (a date).
type Point struct {
	Start time.Time
	Total int64
}

// MerchantLine is one merchant.
type MerchantLine struct {
	TaxID, Name string
	Total       int64
	Count       int
}

// ItemLine is one item line: Total converted, Original in Currency.
type ItemLine struct {
	ID, ExpenseID   pgtype.UUID
	Name, Merchant  string
	Quantity        models.Quantity
	IssuedAt        time.Time
	Total, Original int64
	Currency        string
}

// MemberLine is spending by expenses one member added.
type MemberLine struct {
	UserID pgtype.UUID
	Total  int64
}

// CurrencyLine is spending in one original currency: Original in that
// currency, Converted in the report's (zero when unconverted).
type CurrencyLine struct {
	Currency            string
	Original, Converted int64
	Count               int
}

// Service builds reports.
type Service struct {
	store Store
	rates Rates
	users Users
	loc   *time.Location
	now   func() time.Time
}

// New creates the service; loc is the household's time zone (Belgrade).
func New(store Store, rates Rates, users Users, loc *time.Location) *Service {
	return &Service{store: store, rates: rates, users: users, loc: loc, now: time.Now}
}

// exact adds up converted amounts exactly (see ratesvc.Converter.Exact).
type exact struct{ big.Rat }

func (e *exact) add(v *big.Rat) { e.Add(&e.Rat, v) }

// round is the sum rounded half away from zero; 0 for nil.
func (e *exact) round() int64 {
	if e == nil {
		return 0
	}
	return rates.Round(&e.Rat)
}

// sumOf is m's sum for k, added when missing.
func sumOf[K comparable](m map[K]*exact, k K) *exact {
	if m[k] == nil {
		m[k] = &exact{}
	}
	return m[k]
}

// Report builds the report for the caller's household.
func (s *Service) Report(ctx context.Context, sc models.Scope, q Query) (Report, error) {
	cur, prev, err := Resolve(q.Spec, s.now(), s.loc)
	if err != nil {
		return Report{}, err
	}

	to := q.Currency
	if to == "" {
		u, err := s.users.GetByID(ctx, sc.UserID)
		if err != nil {
			return Report{}, err
		}
		to = cmp.Or(u.Currency, models.DefaultCurrency)
	}

	book := ratesvc.NewBook(ctx, s.rates.On)

	// Without a rate today for the currency asked for, report in dinars
	// instead (as the app shows amounts).
	var requested string
	if today := book.On(ratesvc.Day(s.now())); to != models.DefaultCurrency && (today == nil || !hasRate(*today, to)) {
		requested, to = to, models.DefaultCurrency
	}
	conv := book.Converter(to, ratesvc.Day(s.now()))

	basis := q.Basis
	if basis != stats.Bought {
		basis = stats.Paid
	}

	// The previous period counts the same way.
	f := stats.Filter{HouseholdID: sc.HouseholdID, Owner: q.Owner, From: cur.From, To: cur.To, Basis: basis}
	pf := f
	pf.From, pf.To = prev.From, prev.To

	r := Report{Period: cur, Previous: prev, Bucket: cur.Bucket(), Basis: basis, Currency: to, Requested: requested}

	// Totals, and what couldn't be converted.
	totals, err := s.store.Totals(ctx, f)
	if err != nil {
		return Report{}, err
	}

	// Per currency, what converted and what didn't (a day without a rate
	// for it): totals come per currency and day, in currency order.
	line := func(lines *[]CurrencyLine, cur string) *CurrencyLine {
		if n := len(*lines); n > 0 && (*lines)[n-1].Currency == cur {
			return &(*lines)[n-1]
		}
		*lines = append(*lines, CurrencyLine{Currency: cur})
		return &(*lines)[len(*lines)-1]
	}

	// Converted amounts add up exactly, each sum rounded once.
	var total exact
	byCur := map[string]*exact{}
	for _, t := range totals {
		r.Count += t.Count
		v, ok := conv.Exact(t.Total, t.Currency, t.Day)
		if !ok {
			l := line(&r.Unconverted, t.Currency)
			l.Original += t.Total
			l.Count += t.Count
			continue
		}

		total.add(v)
		l := line(&r.ByCurrency, t.Currency)
		l.Original += t.Total
		l.Count += t.Count
		sumOf(byCur, t.Currency).add(v)
	}

	r.Total = total.round()
	for i := range r.ByCurrency {
		r.ByCurrency[i].Converted = byCur[r.ByCurrency[i].Currency].round()
	}

	prevTotals, err := s.store.Totals(ctx, pf)
	if err != nil {
		return Report{}, err
	}

	var before exact
	for _, t := range prevTotals {
		if v, ok := conv.Exact(t.Total, t.Currency, t.Day); ok {
			before.add(v)
		}
	}
	r.PreviousTotal = before.round()

	// Categories, now and before.
	type catKey struct {
		id          pgtype.UUID
		name        string
		whole, fees bool
	}

	type catSums struct{ now, before exact }
	cats, groups := map[catKey]*catSums{}, map[catKey]*catSums{}
	add := func(m map[catKey]*catSums, k catKey, v *big.Rat, previous bool) {
		sums := m[k]
		if sums == nil {
			sums = &catSums{}
			m[k] = sums
		}

		if previous {
			sums.before.add(v)
		} else {
			sums.now.add(v)
		}
	}
	lines := func(m map[catKey]*catSums) map[catKey]*CategoryLine {
		out := map[catKey]*CategoryLine{}
		for k, sums := range m {
			out[k] = &CategoryLine{
				ID: k.id, Name: k.name, WholeBill: k.whole, Fees: k.fees, Total: sums.now.round(), Previous: sums.before.round(),
			}
		}
		return out
	}

	addCats := func(rows []stats.CategoryTotal, previous bool) {
		for _, c := range rows {
			v, ok := conv.Exact(c.Total, c.Currency, c.Day)
			if !ok {
				continue
			}

			// By category, a group's receipts without items are a line of
			// their own; by group, they're the group's like its categories.
			// Plans' fees are a line of their own in both.
			if c.Fees {
				add(cats, catKey{fees: true}, v, previous)
				add(groups, catKey{fees: true}, v, previous)
				continue
			}

			if c.WholeBill {
				add(cats, catKey{id: c.Group, name: c.GroupName, whole: true}, v, previous)
			} else {
				add(cats, catKey{id: c.Category, name: c.Name}, v, previous)
			}
			add(groups, catKey{id: c.Group, name: c.GroupName}, v, previous)
		}
	}

	rows, err := s.store.Categories(ctx, f)
	if err != nil {
		return Report{}, err
	}
	addCats(rows, false)

	if rows, err = s.store.Categories(ctx, pf); err != nil {
		return Report{}, err
	}
	addCats(rows, true)

	r.Categories, r.Groups = categoryLines(lines(cats)), categoryLines(lines(groups))

	// Over time, every bucket of the period, empty ones included.
	buckets, err := s.store.Buckets(ctx, f, string(r.Bucket), s.loc.String())
	if err != nil {
		return Report{}, err
	}

	byStart := map[string]*exact{}
	for _, b := range buckets {
		if v, ok := conv.Exact(b.Total, b.Currency, b.Day); ok {
			sumOf(byStart, b.Start.Format(time.DateOnly)).add(v)
		}
	}

	for _, start := range bucketStarts(cur, r.Bucket) {
		r.OverTime = append(r.OverTime, Point{Start: start, Total: sumOf(byStart, start.Format(time.DateOnly)).round()})
	}

	// Top merchants.
	merchants, err := s.store.Merchants(ctx, f)
	if err != nil {
		return Report{}, err
	}

	type merchantKey struct{ taxID, name string }
	merged, mTotals := map[merchantKey]*MerchantLine{}, map[merchantKey]*exact{}
	for _, m := range merchants {
		v, ok := conv.Exact(m.Total, m.Currency, m.Day)
		if !ok {
			continue
		}

		k := merchantKey{m.TaxID, ""}
		if m.TaxID == "" {
			k.name = m.Name
		}

		line := merged[k]
		if line == nil {
			line = &MerchantLine{TaxID: m.TaxID, Name: m.Name}
			merged[k] = line
		}

		sumOf(mTotals, k).add(v)
		line.Count += m.Count
	}

	for k, line := range merged {
		line.Total = mTotals[k].round()
		r.Merchants = append(r.Merchants, *line)
	}

	slices.SortFunc(r.Merchants, func(a, b MerchantLine) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	r.Merchants = r.Merchants[:min(len(r.Merchants), TopMerchants)]

	// The most expensive items, ranked in the report's currency.
	items, err := s.store.TopItems(ctx, f, TopItems)
	if err != nil {
		return Report{}, err
	}

	for _, it := range items {
		v, ok := conv.Convert(it.Total, it.Currency, ratesvc.Day(it.IssuedAt))
		if !ok {
			continue
		}

		r.Items = append(r.Items, ItemLine{
			ID: it.ID, ExpenseID: it.ExpenseID, Name: it.Name, Merchant: it.Merchant, Quantity: it.Quantity,
			IssuedAt: it.IssuedAt, Total: v, Original: it.Total, Currency: it.Currency,
		})
	}

	slices.SortStableFunc(r.Items, func(a, b ItemLine) int { return cmp.Compare(b.Total, a.Total) })
	r.Items = r.Items[:min(len(r.Items), TopItems)]

	// Members, in a shared household.
	n, err := s.store.MemberCount(ctx, sc.HouseholdID)
	if err != nil {
		return Report{}, err
	}

	if n > 1 {
		members, err := s.store.Members(ctx, f)
		if err != nil {
			return Report{}, err
		}

		byMember := map[pgtype.UUID]*exact{}
		for _, m := range members {
			if v, ok := conv.Exact(m.Total, m.Currency, m.Day); ok {
				sumOf(byMember, m.Owner).add(v)
			}
		}

		for id, total := range byMember {
			r.Members = append(r.Members, MemberLine{UserID: id, Total: total.round()})
		}

		slices.SortFunc(r.Members, func(a, b MemberLine) int { return cmp.Compare(b.Total, a.Total) })
	}

	if err := book.Err(); err != nil {
		return Report{}, err
	}

	if len(conv.Used) > 0 {
		r.Rates, r.FirstRates = conv.Last, conv.First
		for c := range conv.Used {
			r.RatesUsed = append(r.RatesUsed, c)
		}
		slices.Sort(r.RatesUsed)
	}

	return r, nil
}

// bucketStarts lists the first day of every bucket that overlaps p:
// weeks start on Monday, months on the 1st.
func bucketStarts(p Period, b Bucket) []time.Time {
	start := p.From
	switch b {
	case Week:
		start = start.AddDate(0, 0, -((int(start.Weekday()) + 6) % 7))
	case Month:
		start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, start.Location())
	}

	var out []time.Time
	for t := start; t.Before(p.To); {
		out = append(out, time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC))
		switch b {
		case Day:
			t = t.AddDate(0, 0, 1)
		case Week:
			t = t.AddDate(0, 0, 7)
		default:
			t = t.AddDate(0, 1, 0)
		}
	}

	return out
}

// hasRate reports whether the list has a rate for currency.
func hasRate(list models.RateList, currency string) bool {
	_, ok := list.Rates[currency]
	return ok
}

// categoryLines lists the lines with spending now or before, largest
// first.
func categoryLines[K comparable](m map[K]*CategoryLine) []CategoryLine {
	var out []CategoryLine
	for _, line := range m {
		if line.Total != 0 || line.Previous != 0 {
			out = append(out, *line)
		}
	}

	slices.SortFunc(out, func(a, b CategoryLine) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(b.Previous, a.Previous), cmp.Compare(a.Name, b.Name))
	})

	return out
}
