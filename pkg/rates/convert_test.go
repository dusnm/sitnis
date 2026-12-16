package rates

import (
	"errors"
	"math/big"
	"testing"

	"sitnis/pkg/models"
)

var list = models.RateList{Rates: map[string]models.Rate{
	"EUR": {Unit: 1, Middle: big.NewRat(11765, 100)},      // 117.65
	"USD": {Unit: 1, Middle: big.NewRat(1082929, 10000)},  // 108.2929
	"HUF": {Unit: 100, Middle: big.NewRat(318671, 10000)}, // 31.8671 per 100
	"JPY": {Unit: 100, Middle: big.NewRat(673556, 10000)}, // 67.3556 per 100
	"KWD": {Unit: 1, Middle: big.NewRat(3500446, 10000)},  // 350.0446
}}

func TestConvert(t *testing.T) {
	for _, c := range []struct {
		amount   int64
		from, to string
		want     int64
	}{
		{1250, "EUR", "RSD", 147063},   // 12.50 EUR = 1470.625 RSD → 1470.63
		{-1250, "EUR", "RSD", -147063}, // refunds round away from zero too
		{100, "EUR", "RSD", 11765},     // 1 EUR
		{100000, "HUF", "RSD", 31867},  // 1000 HUF = 318.671 RSD
		{1000, "JPY", "RSD", 67356},    // 1000 JPY (no minor units) = 673.556 RSD
		{1000, "KWD", "RSD", 35004},    // 1.000 KWD (3 minor units)
		{11765, "RSD", "EUR", 100},     // back to 1 EUR
		{100, "USD", "EUR", 92},        // cross rate: 108.2929 / 117.65 = 0.9205
		{4200, "RSD", "RSD", 4200},
		{0, "EUR", "RSD", 0},
	} {
		got, err := Convert(list, c.amount, c.from, c.to)
		if err != nil || got != c.want {
			t.Errorf("%d %s → %s = %d, %v; want %d", c.amount, c.from, c.to, got, err, c.want)
		}
	}

	if _, err := Convert(list, 100, "GBP", "RSD"); !errors.Is(err, ErrNoRate) {
		t.Fatalf("unknown currency: %v", err)
	}
}

func TestRound(t *testing.T) {
	for _, c := range []struct {
		num, den int64
		want     int64
	}{{5, 2, 3}, {-5, 2, -3}, {49, 10, 5}, {44, 10, 4}, {-44, 10, -4}, {7, 1, 7}} {
		if got := Round(big.NewRat(c.num, c.den)); got != c.want {
			t.Errorf("Round(%d/%d) = %d, want %d", c.num, c.den, got, c.want)
		}
	}
}

// A USD amount keeps its dinar value from its day; shown in euros, that
// value converts at today's rate.
func TestConvertOn(t *testing.T) {
	day := &models.RateList{Rates: map[string]models.Rate{
		"USD": {Unit: 1, Middle: big.NewRat(100, 1)}, "EUR": {Unit: 1, Middle: big.NewRat(116, 1)},
	}}
	today := &models.RateList{Rates: map[string]models.Rate{
		"USD": {Unit: 1, Middle: big.NewRat(110, 1)}, "EUR": {Unit: 1, Middle: big.NewRat(120, 1)},
	}}

	for _, c := range []struct {
		amount   int64
		from, to string
		day      *models.RateList
		want     int64
	}{
		{1000, "USD", "RSD", day, 100000}, // 10 USD at the day's 100
		{1000, "USD", "EUR", day, 833},    // 1.000 RSD at today's 120: 8,333…
		{120000, "RSD", "EUR", nil, 1000}, // dinars need no day's list
		{1000, "EUR", "EUR", nil, 1000},   // already in the currency shown
		{1000, "EUR", "RSD", day, 116000}, // the day's 116, not today's 120
		{-1000, "USD", "EUR", day, -833},  // a refund
	} {
		got, err := ConvertOn(c.day, today, c.amount, c.from, c.to)
		if err != nil || got != c.want {
			t.Errorf("%d %s→%s = %d, %v; want %d", c.amount, c.from, c.to, got, err, c.want)
		}
	}

	if _, err := ConvertOn(nil, today, 1000, "USD", "RSD"); !errors.Is(err, ErrNoRate) {
		t.Errorf("no day's list: %v", err)
	}
	if _, err := ConvertOn(day, nil, 1000, "USD", "EUR"); !errors.Is(err, ErrNoRate) {
		t.Errorf("no list today: %v", err)
	}
}
