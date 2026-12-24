package models

import (
	"slices"
	"testing"
	"time"
)

func TestBudgetPeriod(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		t.Skip(err)
	}

	day := func(s string) time.Time {
		d, _ := time.ParseInLocation(time.DateOnly, s, loc)
		return d
	}

	for _, c := range []struct {
		now      time.Time
		start    int
		from, to string
	}{
		{day("2026-12-24").Add(23 * time.Hour), 1, "2026-12-01", "2027-01-01"},
		{day("2026-12-01"), 1, "2026-12-01", "2027-01-01"},
		{day("2026-12-24"), 15, "2026-12-15", "2027-01-15"},
		{day("2026-12-14"), 15, "2026-11-15", "2026-12-15"},
		{day("2027-01-10"), 15, "2026-12-15", "2027-01-15"},
		{day("2027-02-27"), 28, "2027-01-28", "2027-02-28"},
		{day("2027-02-28"), 28, "2027-02-28", "2027-03-28"},
		{day("2027-03-01"), 28, "2027-02-28", "2027-03-28"},
		// Near midnight in UTC, still the 15th in Belgrade.
		{time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC), 15, "2026-12-15", "2027-01-15"},
	} {
		from, to := BudgetPeriod(c.now, c.start, loc)
		if from.Format(time.DateOnly) != c.from || to.Format(time.DateOnly) != c.to {
			t.Errorf("BudgetPeriod(%v, %d) = %v – %v, want %s – %s", c.now, c.start, from, to, c.from, c.to)
		}
	}
}

func TestApportion(t *testing.T) {
	for _, c := range []struct {
		total   int64
		weights []int64
		want    []int64
	}{
		{10000, []int64{1, 1, 1}, []int64{3334, 3333, 3333}},
		{100, []int64{50, 30, 20}, []int64{50, 30, 20}},
		{7, []int64{1, 2}, []int64{2, 5}},
		{100, []int64{0, 0}, []int64{0, 0}},
		{100, []int64{-5, 5}, []int64{0, 100}},
		{100, nil, []int64{}},
	} {
		if got := Apportion(c.total, c.weights); !slices.Equal(got, c.want) {
			t.Errorf("Apportion(%d, %v) = %v, want %v", c.total, c.weights, got, c.want)
		}
	}
}
