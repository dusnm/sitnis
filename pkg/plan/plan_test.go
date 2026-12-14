package plan

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	cases := []struct {
		name   string
		method string
		total  int64
		fee    int64
		typed  []int64
		ok     bool
	}{
		{"equal", MethodCard, 6000000, 60000, make([]int64, 12), true},
		{"one deferred payment", MethodDeferred, 100, 0, []int64{0}, true},
		{"typed cheques", MethodCheques, 1000, 0, []int64{500, 300, 200}, true},
		{"typed, not the total", MethodCheques, 1000, 0, []int64{500, 300, 100}, false},
		{"some typed", MethodCheques, 1000, 0, []int64{500, 0, 500}, false},
		{"negative amount", MethodOther, 1000, 0, []int64{1500, -500}, false},
		{"unknown method", "cash", 1000, 0, []int64{0, 0}, false},
		{"refund", MethodCard, -1000, 0, []int64{0, 0}, false},
		{"nothing", MethodCard, 0, 0, []int64{0, 0}, false},
		{"negative fee", MethodCard, 1000, -1, []int64{0, 0}, false},
		{"no installments", MethodCard, 1000, 0, nil, false},
		{"36 installments", MethodCard, 1000, 0, make([]int64, 36), true},
		{"37 installments", MethodCard, 1000, 0, make([]int64, 37), false},
	}
	for _, c := range cases {
		err := Check(c.method, c.total, c.fee, c.typed)
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Errorf("%s: Check = %v", c.name, err)
		}
	}
}

func TestSchedule(t *testing.T) {
	// 60.000 RSD in 12 installments with a 600 RSD fee: 5.050 a month.
	amounts, fees := Schedule(6000000, 60000, Weights(make([]int64, 12)))
	for i := range amounts {
		if amounts[i] != 500000 || fees[i] != 5000 {
			t.Fatalf("installment %d: %d + %d", i+1, amounts[i], fees[i])
		}
	}

	// 100,00 in 3: the first takes the odd para, of the fee too.
	amounts, fees = Schedule(10000, 100, Weights([]int64{0, 0, 0}))
	if !slices.Equal(amounts, []int64{3334, 3333, 3333}) || !slices.Equal(fees, []int64{34, 33, 33}) {
		t.Fatalf("thirds: %v, %v", amounts, fees)
	}

	// Typed amounts are kept, and a new total is spread in proportion.
	w := Weights([]int64{500000, 300000, 200000})
	if amounts, _ := Schedule(1000000, 0, w); !slices.Equal(amounts, []int64{500000, 300000, 200000}) {
		t.Fatalf("typed: %v", amounts)
	}
	if amounts, _ := Schedule(2000000, 0, w); !slices.Equal(amounts, []int64{1000000, 600000, 400000}) {
		t.Fatalf("new total: %v", amounts)
	}

	// No fee: zeros.
	if _, fees := Schedule(1000, 0, []int64{1, 1}); !slices.Equal(fees, []int64{0, 0}) {
		t.Fatalf("no fee: %v", fees)
	}
}

func TestMonthly(t *testing.T) {
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

	got := Monthly(day(2027, time.January, 31), 4)
	want := []time.Time{day(2027, time.January, 31), day(2027, time.February, 28), day(2027, time.March, 31), day(2027, time.April, 30)}
	if !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Fatalf("from 31 January: %v", got)
	}

	// Into a leap year, and over the year's end.
	got = Monthly(day(2027, time.November, 29), 4)
	want = []time.Time{day(2027, time.November, 29), day(2027, time.December, 29), day(2028, time.January, 29), day(2028, time.February, 29)}
	if !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Fatalf("from 29 November: %v", got)
	}

	if got := Monthly(day(2027, time.May, 5), 0); len(got) != 0 {
		t.Fatalf("none: %v", got)
	}
}

func TestScale(t *testing.T) {
	cases := []struct {
		parts       []int64
		part, whole int64
		want        []int64
	}{
		// All of the bill.
		{[]int64{3334, 3333, 3333}, 10000, 10000, []int64{3334, 3333, 3333}},
		// Half of 10.000 by largest remainder: the 1666,5s tie, so the
		// earlier one and the 1667 take the odd para.
		{[]int64{3333, 3333, 3334}, 5000, 10000, []int64{1667, 1666, 1667}},
		// A third of 60.000 over 12 months: 2.000.000 is 8 × 166.667 and
		// 4 × 166.666, the earlier months taking the extra para.
		{slices.Repeat([]int64{500000}, 12), 2000000, 6000000, append(slices.Repeat([]int64{166667}, 8), slices.Repeat([]int64{166666}, 4)...)},
		// No part.
		{[]int64{100, 100}, 0, 200, []int64{0, 0}},
	}
	for _, c := range cases {
		got := Scale(c.parts, c.part, c.whole)
		if !slices.Equal(got, c.want) {
			t.Errorf("Scale(%v, %d, %d) = %v, want %v", c.parts, c.part, c.whole, got, c.want)
		}

		var sum, all int64
		for i := range got {
			sum += got[i]
			all += c.parts[i]
		}
		if want := share(all, c.part, c.whole); sum != want {
			t.Errorf("Scale(%v, %d, %d) adds up to %d, want %d", c.parts, c.part, c.whole, sum, want)
		}
	}

	// Large values don't overflow.
	if got := Scale([]int64{9_000_000_000_000, 9_000_000_000_000}, 1, 2); !slices.Equal(got, []int64{4_500_000_000_000, 4_500_000_000_000}) {
		t.Errorf("large: %v", got)
	}
}

func TestOverChequeLimit(t *testing.T) {
	if !OverChequeLimit(MethodCheques, "RSD", []int64{500000, 400000}, []int64{1, 0}) {
		t.Error("5.000,01 RSD with the fee is over")
	}
	if OverChequeLimit(MethodCheques, "RSD", []int64{500000, 500000}, []int64{0, 0}) {
		t.Error("5.000 RSD is not over")
	}
	if OverChequeLimit(MethodCard, "RSD", []int64{900000}, []int64{0}) || OverChequeLimit(MethodCheques, "EUR", []int64{900000}, []int64{0}) {
		t.Error("only cheques in dinars")
	}
}

// Tiny parts, where rounding each one up would leave the last negative.
func TestScaleTinyParts(t *testing.T) {
	got := Scale([]int64{1, 1, 1, 1, 1}, 1, 2)
	var sum int64
	for _, v := range got {
		if v < 0 {
			t.Fatalf("Scale = %v, has a negative part", got)
		}
		sum += v
	}
	if sum != 3 {
		t.Fatalf("Scale = %v, sum %d, want 3", got, sum)
	}
}
