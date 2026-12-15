package expenses_test

import (
	"math/big"
	"net/url"
	"testing"

	"sitnis/pkg/dto/expenses"
)

func TestParseSearchQuery(t *testing.T) {
	rat := func(s string) string {
		if s == "" {
			return "open"
		}

		r, _ := new(big.Rat).SetString(s)
		return r.RatString()
	}

	for _, c := range []struct {
		q, text          string
		min, max         string // "" open
		minExcl, maxExcl bool
		exact, noPrice   bool
	}{
		{q: "maxi", text: "maxi", noPrice: true},
		{q: "  mleko 2,8%  ", text: "mleko 2,8%", noPrice: true},
		{q: ">3000", min: "3000", minExcl: true},
		{q: "> 3.000", min: "3000", minExcl: true},
		{q: ">=3000", min: "3000"},
		{q: "≥3000", min: "3000"},
		{q: "<3000", max: "3000", maxExcl: true},
		{q: "<=3.000,50", max: "3000.5"},
		{q: "≤12.5", max: "12.5"},
		{q: "=3000", min: "3000", max: "3000", exact: true},
		{q: "~3000", min: "2700", max: "3300"},
		{q: "1000-3000", min: "1000", max: "3000"},
		{q: "1.000 – 3.000", min: "1000", max: "3000"},
		{q: "3000..1000", min: "1000", max: "3000"},
		{q: ">1000 <3000", min: "1000", max: "3000", minExcl: true, maxExcl: true},
		{q: ">1000 >=2000", min: "2000"},
		{q: "maxi >3000", text: "maxi", min: "3000", minExcl: true},
		{q: ">3000 čokolada milka", text: "čokolada milka", min: "3000", minExcl: true},
		// One letter beside an amount is dropped, not an error.
		{q: "a >3000", text: "", min: "3000", minExcl: true},
		// Not amounts: a number alone, a date.
		{q: "kifla 3000", text: "kifla 3000", noPrice: true},
		{q: "2026-12-01", text: "2026-12-01", noPrice: true},
	} {
		got, err := expenses.ParseSearchQuery(url.Values{"q": {c.q}})
		if err != nil {
			t.Errorf("%q: %v", c.q, err)
			continue
		}

		if got.Text != c.text {
			t.Errorf("%q: text %q, want %q", c.q, got.Text, c.text)
		}

		if c.noPrice {
			if got.Price != nil {
				t.Errorf("%q: price %+v, want none", c.q, got.Price)
			}

			continue
		}

		p := got.Price
		if p == nil {
			t.Errorf("%q: no price", c.q)
			continue
		}

		str := func(r *big.Rat) string {
			if r == nil {
				return "open"
			}

			return r.RatString()
		}

		if str(p.Min) != rat(c.min) || str(p.Max) != rat(c.max) || p.MinExclusive != c.minExcl || p.MaxExclusive != c.maxExcl || p.Exact != c.exact {
			t.Errorf("%q: %s(%v)–%s(%v) exact %v, want %s(%v)–%s(%v) exact %v", c.q,
				str(p.Min), p.MinExclusive, str(p.Max), p.MaxExclusive, p.Exact, rat(c.min), c.minExcl, rat(c.max), c.maxExcl, c.exact)
		}
	}

	for _, q := range []string{"", "a", ">", "=3000 >1000", "~3000 <5000", ">3000 <1000", ">3000 <3000", ">99999999999999"} {
		if _, err := expenses.ParseSearchQuery(url.Values{"q": {q}}); err == nil {
			t.Errorf("%q: no error", q)
		}
	}

	got, err := expenses.ParseSearchQuery(url.Values{"q": {">30"}, "currency": {"eur"}})
	if err != nil || got.Currency != "EUR" {
		t.Fatalf("currency = %q, %v", got.Currency, err)
	}

	if _, err := expenses.ParseSearchQuery(url.Values{"q": {">30"}, "currency": {"euro"}}); err == nil {
		t.Fatal("bad currency accepted")
	}
}
