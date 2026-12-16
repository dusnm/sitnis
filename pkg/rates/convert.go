// Package rates converts amounts between currencies with the National
// Bank of Serbia's official middle rates. Amounts are integers in minor
// units (see models.MinorUnits); the arithmetic is exact and the result
// is rounded half away from zero.
package rates

import (
	"errors"
	"fmt"
	"math/big"

	"sitnis/pkg/models"
)

// ErrNoRate means the list has no rate for a currency.
var ErrNoRate = errors.New("no exchange rate")

// dinars per one major unit of currency.
func perUnit(list models.RateList, currency string) (*big.Rat, error) {
	if currency == "RSD" {
		return big.NewRat(1, 1), nil
	}

	r, ok := list.Rates[currency]
	if !ok || r.Middle == nil || r.Unit <= 0 || r.Middle.Sign() <= 0 {
		return nil, fmt.Errorf("%w for %s", ErrNoRate, currency)
	}

	return new(big.Rat).Quo(r.Middle, big.NewRat(int64(r.Unit), 1)), nil
}

func pow10(n int) *big.Rat {
	return new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
}

// Factor is what an amount in from's minor units is multiplied by to get
// to's minor units.
func Factor(list models.RateList, from, to string) (*big.Rat, error) {
	if from == to {
		return big.NewRat(1, 1), nil
	}

	f, err := perUnit(list, from)
	if err != nil {
		return nil, err
	}

	t, err := perUnit(list, to)
	if err != nil {
		return nil, err
	}

	// minor(from) → major(from) → dinars → major(to) → minor(to)
	x := new(big.Rat).Quo(f, t)
	x.Mul(x, pow10(models.MinorUnits(to)))
	x.Quo(x, pow10(models.MinorUnits(from)))

	return x, nil
}

// Convert converts amount (minor units of from) to minor units of to.
func Convert(list models.RateList, amount int64, from, to string) (int64, error) {
	f, err := Factor(list, from, to)
	if err != nil {
		return 0, err
	}

	return Round(new(big.Rat).Mul(big.NewRat(amount, 1), f)), nil
}

// Round rounds half away from zero.
func Round(x *big.Rat) int64 {
	num, den := new(big.Int).Set(x.Num()), x.Denom()
	neg := num.Sign() < 0
	num.Abs(num)

	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}

	if neg {
		q.Neg(q)
	}

	return q.Int64()
}

// Dinars is amount (minor units of from) in dinars, exactly, at list's
// rate; list may be nil for dinars themselves.
func Dinars(list *models.RateList, amount int64, from string) (*big.Rat, error) {
	x := new(big.Rat).Quo(big.NewRat(amount, 1), pow10(models.MinorUnits(from)))
	if from == models.DefaultCurrency {
		return x, nil
	}

	if list == nil {
		return nil, fmt.Errorf("%w for %s", ErrNoRate, from)
	}

	f, err := perUnit(*list, from)
	if err != nil {
		return nil, err
	}

	return x.Mul(x, f), nil
}

// FromDinars is dinars in minor units of to at list's rate, exactly (not
// rounded); list may be nil for dinars themselves.
func FromDinars(list *models.RateList, dinars *big.Rat, to string) (*big.Rat, error) {
	x := new(big.Rat).Mul(dinars, pow10(models.MinorUnits(to)))
	if to == models.DefaultCurrency {
		return x, nil
	}

	if list == nil {
		return nil, fmt.Errorf("%w for %s", ErrNoRate, to)
	}

	t, err := perUnit(*list, to)
	if err != nil {
		return nil, err
	}

	return x.Quo(x, t), nil
}

// ConvertOn converts amount (minor units of from), spent on some day, to
// minor units of to: its dinar value is fixed at day's list, and shown in
// another currency at today's. An amount already in to stays as it is;
// day isn't needed for dinars, nor today to show dinars (either may be
// nil then). Rounded once, half away from zero.
func ConvertOn(day, today *models.RateList, amount int64, from, to string) (int64, error) {
	if from == to {
		return amount, nil
	}

	d, err := Dinars(day, amount, from)
	if err != nil {
		return 0, err
	}

	v, err := FromDinars(today, d, to)
	if err != nil {
		return 0, err
	}

	return Round(v), nil
}
