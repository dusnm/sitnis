package split

import (
	"slices"
	"testing"
)

func TestAmounts(t *testing.T) {
	cases := []struct {
		total   int64
		weights []int64
		want    []int64
	}{
		{300000, []int64{1, 1, 1}, []int64{100000, 100000, 100000}},
		// One para left over: the first weight gets it.
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{200, []int64{1, 1, 1}, []int64{67, 67, 66}},
		{1000, []int64{5000, 2500, 2500}, []int64{500, 250, 250}},
		// 33.33 % each of 1 RSD: the remainders are equal, earlier wins.
		{100, []int64{3334, 3333, 3333}, []int64{34, 33, 33}},
		{999, []int64{500, 499}, []int64{500, 499}},
		// Amounts proportional to a new total.
		{2000, []int64{600, 300, 100}, []int64{1200, 600, 200}},
		{1001, []int64{600, 300, 100}, []int64{601, 300, 100}},
		// Large values don't overflow.
		{9_000_000_000_000, []int64{9_000_000_000_000 - 1, 1}, []int64{9_000_000_000_000 - 1, 1}},
	}
	for _, c := range cases {
		got := Amounts(c.total, c.weights)
		if !slices.Equal(got, c.want) {
			t.Errorf("Amounts(%d, %v) = %v, want %v", c.total, c.weights, got, c.want)
		}
		var sum int64
		for _, g := range got {
			sum += g
		}
		if sum != c.total {
			t.Errorf("Amounts(%d, %v) adds up to %d", c.total, c.weights, sum)
		}
	}
}

func TestAmountsEmpty(t *testing.T) {
	if got := Amounts(100, nil); len(got) != 0 {
		t.Errorf("no weights: %v", got)
	}
	if got := Amounts(0, []int64{1, 1}); !slices.Equal(got, []int64{0, 0}) {
		t.Errorf("zero total: %v", got)
	}
}

func TestCheck(t *testing.T) {
	cases := []struct {
		mode    string
		total   int64
		weights []int64
		ok      bool
	}{
		{ModeEqual, 100, []int64{1, 1}, true},
		{ModeEqual, 100, []int64{1}, false},
		{ModeEqual, 100, []int64{1, 0}, false},
		{ModePercent, 100, []int64{5000, 5000}, true},
		{ModePercent, 100, []int64{5000, 4999}, false},
		{ModeAmounts, 100, []int64{60, 40}, true},
		{ModeAmounts, 100, []int64{60, 41}, false},
		{"shares", 100, []int64{1, 1}, false},
		{ModeEqual, 100, make([]int64, MaxParts+1), false},
	}
	for _, c := range cases {
		if err := Check(c.mode, c.total, c.weights); (err == nil) != c.ok {
			t.Errorf("Check(%s, %d, %v) = %v", c.mode, c.total, c.weights, err)
		}
	}
}
