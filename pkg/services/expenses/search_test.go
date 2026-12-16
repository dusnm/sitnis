package expenses

import (
	"context"
	"math/big"
	"testing"

	"sitnis/pkg/models"
	ratesvc "sitnis/pkg/services/rates"
)

type fakeRates struct {
	list models.RateList
	err  error
}

func (f fakeRates) Latest(context.Context) (models.RateList, error) { return f.list, f.err }

// One euro is 117.2 dinars.
var euro = fakeRates{list: models.RateList{Rates: map[string]models.Rate{"EUR": {Unit: 1, Middle: big.NewRat(1172, 10)}}}}

func price(t *testing.T, min, max string, minExcl, maxExcl, exact bool) *models.Price {
	t.Helper()
	p := &models.Price{MinExclusive: minExcl, MaxExclusive: maxExcl, Exact: exact}
	if min != "" {
		p.Min, _ = new(big.Rat).SetString(min)
	}
	if max != "" {
		p.Max, _ = new(big.Rat).SetString(max)
	}

	return p
}

func ranges(f models.SearchFilter) map[string][2]string {
	out := map[string][2]string{}
	s := func(v *int64) string {
		if v == nil {
			return "-"
		}
		return big.NewInt(*v).String()
	}
	for _, r := range f.Amounts {
		out[r.Currency] = [2]string{s(r.Min), s(r.Max)}
	}

	// Receipts in other currencies, by their dinar value at their own day
	// (in SQL): the bounds in dinars; ( and ) for open ones.
	lo := func(x *big.Rat, open bool) string {
		switch {
		case x == nil:
			return "-"
		case open:
			return "(" + x.RatString()
		}
		return "[" + x.RatString()
	}
	hi := func(x *big.Rat, open bool) string {
		switch {
		case x == nil:
			return "-"
		case open:
			return x.RatString() + ")"
		}
		return x.RatString() + "]"
	}
	for _, r := range f.Converted {
		out[r.Currency+" din"] = [2]string{lo(r.Lo, r.LoOpen), hi(r.Hi, r.HiOpen)}
	}

	return out
}

func TestSearchAmounts(t *testing.T) {
	ctx := context.Background()

	for _, c := range []struct {
		name     string
		rates    Rates
		q        models.SearchQuery
		want     map[string][2]string
		currency string
		total    [2]string
	}{
		{
			name:     "over 3000 dinars: strictly more, in para",
			rates:    euro,
			q:        models.SearchQuery{Price: price(t, "3000", "", true, false, false)},
			want:     map[string][2]string{"RSD": {"300001", "-"}, "EUR din": {"(3000", "-"}},
			currency: "RSD", total: [2]string{"300001", "-"},
		},
		{
			name:  "over 30 euros, at 117.2: 3516 dinars and more than 3001 cents",
			rates: euro,
			q:     models.SearchQuery{Price: price(t, "30", "", true, false, false), Currency: "EUR"},
			// 3000 cents × 117.2 = 351600 para exactly, so strictly more is 351601.
			want:     map[string][2]string{"RSD din": {"(3516", "-"}, "EUR": {"3001", "-"}},
			currency: "EUR", total: [2]string{"351601", "-"},
		},
		{
			name:     "exactly 3000: what rounds to it, in para",
			rates:    euro,
			q:        models.SearchQuery{Price: price(t, "3000", "3000", false, false, true)},
			want:     map[string][2]string{"RSD": {"300000", "300000"}, "EUR din": {"[599999/200", "600001/200)"}},
			currency: "RSD", total: [2]string{"300000", "300000"},
		},
		{
			name:     "under 1000 and up to 2000",
			rates:    euro,
			q:        models.SearchQuery{Price: price(t, "1000", "2000", false, true, false)},
			want:     map[string][2]string{"RSD": {"100000", "199999"}, "EUR din": {"[1000", "2000)"}},
			currency: "RSD", total: [2]string{"100000", "199999"},
		},
		{
			name:  "without rates, euros are read as dinars (euro receipts match only with their day's rate)",
			rates: fakeRates{err: ratesvc.ErrNoRates},
			q:     models.SearchQuery{Price: price(t, "30", "", true, false, false), Currency: "EUR"},
			want:  map[string][2]string{"RSD": {"3001", "-"}, "EUR din": {"(30", "-"}},
			// The currency is the one the amount was read in.
			currency: "RSD", total: [2]string{"3001", "-"},
		},
	} {
		store := newStore()
		store.currencies = []string{"EUR", "RSD"}
		svc := New(store, nil)
		svc.Rates = c.rates

		res, err := svc.Search(ctx, owner, c.q)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if !store.searched.Priced || len(ranges(store.searched)) != len(c.want) {
			t.Errorf("%s: filter %+v", c.name, ranges(store.searched))
		}

		for cur, w := range c.want {
			if got := ranges(store.searched)[cur]; got != w {
				t.Errorf("%s: %s %v, want %v", c.name, cur, got, w)
			}
		}

		p := res.Price
		s := func(v *int64) string {
			if v == nil {
				return "-"
			}
			return big.NewInt(*v).String()
		}
		if p == nil || p.Currency != c.currency || [2]string{s(p.MinTotal), s(p.MaxTotal)} != c.total {
			t.Errorf("%s: price %+v", c.name, p)
		}
	}

	// Without an amount, nothing is converted.
	store := newStore()
	svc := New(store, nil)
	if res, err := svc.Search(ctx, owner, models.SearchQuery{Text: "maxi"}); err != nil || store.searched.Priced || res.Price != nil {
		t.Fatalf("text only: %+v, %+v, %v", store.searched, res.Price, err)
	}

	// The amount as typed comes back in minor units.
	store = newStore()
	store.currencies = []string{"RSD"}
	svc = New(store, nil)
	res, err := svc.Search(ctx, owner, models.SearchQuery{Price: price(t, "2700", "3300", false, false, false)})
	if err != nil || res.Price.Min == nil || *res.Price.Min != 270000 || *res.Price.Max != 330000 {
		t.Fatalf("typed bounds: %+v, %v", res.Price, err)
	}
}
