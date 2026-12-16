package expenses

import (
	"context"
	"errors"
	"math/big"

	"sitnis/pkg/models"
	"sitnis/pkg/rates"
	ratesvc "sitnis/pkg/services/rates"
)

// SearchLimit is how many of each kind Search returns: enough to pick
// from while typing.
const SearchLimit = 5

// Rates gives today's exchange rate list; *services/rates.Service
// implements it.
type Rates interface {
	Latest(ctx context.Context) (models.RateList, error)
}

// Search finds the household's merchants, item names, categories and
// groups containing q's words, up to SearchLimit of each. With an amount,
// only receipts and items of that amount count, and the receipts
// themselves are listed: the amount is in q.Currency (dinars when empty,
// or without today's rate for it), and a receipt in another currency
// matches by its dinar value at the NBS list of its own day, against the
// amount's in dinars at today's.
func (s *Service) Search(ctx context.Context, sc models.Scope, q models.SearchQuery) (models.SearchResults, error) {
	f := models.SearchFilter{Text: q.Text}
	if q.Price == nil {
		return s.store.Search(ctx, sc.HouseholdID, f, SearchLimit)
	}

	var list *models.RateList
	if s.Rates != nil {
		l, err := s.Rates.Latest(ctx)
		switch {
		case err == nil:
			list = &l
		case !errors.Is(err, ratesvc.ErrNoRates):
			return models.SearchResults{}, err
		}
	}

	cur := q.Currency
	if cur == "" {
		cur = models.DefaultCurrency
	}

	if cur != models.DefaultCurrency {
		if _, err := factor(list, cur, models.DefaultCurrency); err != nil {
			cur = models.DefaultCurrency
		}
	}

	b := toMinor(*q.Price, cur)

	currencies, err := s.store.Currencies(ctx, sc.HouseholdID)
	if err != nil {
		return models.SearchResults{}, err
	}

	// The bounds in dinars (exact; for =, what rounds to the amount).
	toDinars, err := factor(list, cur, models.DefaultCurrency)
	if err != nil {
		return models.SearchResults{}, err
	}
	toDinars.Quo(toDinars, big.NewRat(100, 1))
	dinars := func(x *big.Rat) *big.Rat {
		if x == nil {
			return nil
		}
		return new(big.Rat).Mul(x, toDinars)
	}

	f.Priced = true
	for _, c := range currencies {
		if c != cur {
			f.Converted = append(f.Converted, models.ConvertedRange{
				Currency: c, Lo: dinars(b.lo), Hi: dinars(b.hi), LoOpen: b.loOpen, HiOpen: b.hiOpen,
			})
		} else if r, ok := b.in(list, cur, c); ok {
			f.Amounts = append(f.Amounts, r)
		}
	}

	res, err := s.store.Search(ctx, sc.HouseholdID, f, SearchLimit)
	if err != nil {
		return models.SearchResults{}, err
	}

	p := &models.SearchPrice{
		Currency: cur, MinExclusive: q.Price.MinExclusive, MaxExclusive: q.Price.MaxExclusive, Exact: q.Price.Exact,
		Min: roundRat(scaled(q.Price.Min, cur)), Max: roundRat(scaled(q.Price.Max, cur)),
	}

	if r, ok := b.in(list, cur, models.DefaultCurrency); ok {
		p.MinTotal, p.MaxTotal = r.Min, r.Max
	}

	res.Price = p

	return res, nil
}

// bounds are an amount's bounds in minor units of the currency typed in,
// as rationals. For =, exact is the amount: in that currency everything
// that rounds to it, in another the amount nearest to it.
type bounds struct {
	lo, hi         *big.Rat
	loOpen, hiOpen bool
	exact          *big.Rat
}

func toMinor(p models.Price, cur string) bounds {
	b := bounds{lo: scaled(p.Min, cur), hi: scaled(p.Max, cur), loOpen: p.MinExclusive, hiOpen: p.MaxExclusive}
	if p.Exact && b.lo != nil {
		b.exact = b.lo
		half := big.NewRat(1, 2)
		b.lo = new(big.Rat).Sub(b.lo, half)
		b.hi = new(big.Rat).Add(b.hi, half)
		b.loOpen, b.hiOpen = false, true
	}

	return b
}

// in is b in whole minor units of currency c, inclusive; false when c
// can't be converted to or no whole amount fits.
func (b bounds) in(list *models.RateList, from, c string) (models.AmountRange, bool) {
	f, err := factor(list, from, c)
	if err != nil {
		return models.AmountRange{}, false
	}

	r := models.AmountRange{Currency: c}
	if b.exact != nil && from != c {
		v := rates.Round(new(big.Rat).Mul(b.exact, f))
		r.Min, r.Max = &v, &v

		return r, true
	}

	if b.lo != nil {
		x := new(big.Rat).Mul(b.lo, f)
		v := ceil(x)
		if b.loOpen && x.IsInt() {
			v++
		}
		r.Min = &v
	}

	if b.hi != nil {
		x := new(big.Rat).Mul(b.hi, f)
		v := floor(x)
		if b.hiOpen && x.IsInt() {
			v--
		}
		r.Max = &v
	}

	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return models.AmountRange{}, false
	}

	return r, true
}

// factor converts minor units of from to minor units of to; without a
// list, only a currency to itself.
func factor(list *models.RateList, from, to string) (*big.Rat, error) {
	if from == to {
		return big.NewRat(1, 1), nil
	}

	if list == nil {
		return nil, rates.ErrNoRate
	}

	return rates.Factor(*list, from, to)
}

// scaled is an amount in major units as minor units of cur; nil stays nil.
func scaled(x *big.Rat, cur string) *big.Rat {
	if x == nil {
		return nil
	}

	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(models.MinorUnits(cur))), nil)

	return new(big.Rat).Mul(x, new(big.Rat).SetInt(scale))
}

func roundRat(x *big.Rat) *int64 {
	if x == nil {
		return nil
	}

	v := rates.Round(x)

	return &v
}

func floor(x *big.Rat) int64 {
	q := new(big.Int).Div(x.Num(), x.Denom()) // Euclidean: floor for a positive denominator
	return q.Int64()
}

func ceil(x *big.Rat) int64 {
	v := floor(x)
	if !x.IsInt() {
		v++
	}

	return v
}
