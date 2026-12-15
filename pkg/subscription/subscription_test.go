package subscription

import (
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestValid(t *testing.T) {
	for p, want := range map[Period]bool{
		{Weekly, 0}: true, {Monthly, 0}: true, {Yearly, 0}: true, {Months, 2}: true, {Months, 24}: true,
		{Months, 1}: false, {Months, 25}: false, {Months, 0}: false, {Monthly, 3}: false, {"daily", 0}: false, {}: false,
	} {
		if p.Valid() != want {
			t.Errorf("%+v.Valid() = %v", p, !want)
		}
	}
}

func TestNth(t *testing.T) {
	for name, c := range map[string]struct {
		p      Period
		anchor time.Time
		k      int
		want   time.Time
	}{
		"anchor":              {Period{Monthly, 0}, day(2026, 12, 15), 0, day(2026, 12, 15)},
		"month end clamps":    {Period{Monthly, 0}, day(2027, 1, 31), 1, day(2027, 2, 28)},
		"and comes back":      {Period{Monthly, 0}, day(2027, 1, 31), 2, day(2027, 3, 31)},
		"leap february":       {Period{Monthly, 0}, day(2028, 1, 30), 1, day(2028, 2, 29)},
		"quarterly":           {Period{Months, 3}, day(2026, 11, 30), 1, day(2027, 2, 28)},
		"quarterly twice":     {Period{Months, 3}, day(2026, 11, 30), 2, day(2027, 5, 30)},
		"yearly":              {Period{Yearly, 0}, day(2026, 12, 15), 3, day(2029, 12, 15)},
		"yearly from feb 29":  {Period{Yearly, 0}, day(2028, 2, 29), 1, day(2029, 2, 28)},
		"yearly to leap year": {Period{Yearly, 0}, day(2028, 2, 29), 4, day(2032, 2, 29)},
		"weekly":              {Period{Weekly, 0}, day(2026, 12, 29), 1, day(2027, 1, 5)},
		"time of day dropped": {Period{Weekly, 0}, time.Date(2026, 12, 1, 23, 0, 0, 0, time.UTC), 2, day(2026, 12, 15)},
	} {
		if got := Nth(c.p, c.anchor, c.k); !got.Equal(c.want) {
			t.Errorf("%s: Nth = %v, want %v", name, got, c.want)
		}
	}
}

func TestAfter(t *testing.T) {
	monthly := Period{Monthly, 0}
	for name, c := range map[string]struct {
		p           Period
		anchor, day time.Time
		want        time.Time
	}{
		"before anchor":    {monthly, day(2027, 1, 31), day(2026, 12, 1), day(2027, 1, 31)},
		"on anchor":        {monthly, day(2027, 1, 31), day(2027, 1, 31), day(2027, 2, 28)},
		"clamped one":      {monthly, day(2027, 1, 31), day(2027, 2, 28), day(2027, 3, 31)},
		"years later":      {monthly, day(2027, 1, 31), day(2031, 6, 1), day(2031, 6, 30)},
		"weekly":           {Period{Weekly, 0}, day(2026, 12, 1), day(2026, 12, 9), day(2026, 12, 15)},
		"weekly on charge": {Period{Weekly, 0}, day(2026, 12, 1), day(2026, 12, 15), day(2026, 12, 22)},
		"every 6 months":   {Period{Months, 6}, day(2026, 8, 31), day(2027, 3, 1), day(2027, 8, 31)},
		"yearly":           {Period{Yearly, 0}, day(2026, 12, 15), day(2040, 1, 1), day(2040, 12, 15)},
	} {
		if got := After(c.p, c.anchor, c.day); !got.Equal(c.want) {
			t.Errorf("%s: After = %v, want %v", name, got, c.want)
		}
	}
}

func TestDue(t *testing.T) {
	p := Period{Monthly, 0}
	anchor := day(2026, 10, 31)

	due, next := Due(p, anchor, day(2026, 10, 31), day(2026, 12, 15))
	want := []time.Time{day(2026, 10, 31), day(2026, 11, 30)}
	if len(due) != len(want) || !due[0].Equal(want[0]) || !due[1].Equal(want[1]) || !next.Equal(day(2026, 12, 31)) {
		t.Errorf("Due = %v, next %v", due, next)
	}

	if due, next := Due(p, anchor, day(2026, 12, 31), day(2026, 12, 15)); len(due) != 0 || !next.Equal(day(2026, 12, 31)) {
		t.Errorf("not due: %v, next %v", due, next)
	}

	// Due today is due.
	if due, _ := Due(p, anchor, day(2026, 12, 31), day(2026, 12, 31)); len(due) != 1 {
		t.Errorf("due today: %v", due)
	}

	// Years of weekly charges are capped.
	due, next = Due(Period{Weekly, 0}, day(2020, 1, 1), day(2020, 1, 1), day(2026, 12, 15))
	if len(due) != maxCatchUp || !next.Equal(day(2020, 1, 1).AddDate(0, 0, 7*maxCatchUp)) {
		t.Errorf("capped: %d charges, next %v", len(due), next)
	}
}

func TestInMonth(t *testing.T) {
	weekly := Period{Weekly, 0}
	if got := InMonth(weekly, day(2026, 12, 1), day(2026, 12, 15), day(2026, 12, 15)); len(got) != 3 {
		t.Errorf("weekly: %v", got) // 15, 22, 29
	}

	if got := InMonth(Period{Monthly, 0}, day(2026, 12, 20), day(2026, 12, 20), day(2026, 12, 15)); len(got) != 1 {
		t.Errorf("monthly: %v", got)
	}

	if got := InMonth(Period{Monthly, 0}, day(2027, 1, 2), day(2027, 1, 2), day(2026, 12, 15)); len(got) != 0 {
		t.Errorf("next month: %v", got)
	}
}

func TestMonthlyEquivalent(t *testing.T) {
	for _, c := range []struct {
		p      Period
		amount int64
		want   int64
	}{
		{Period{Monthly, 0}, 119900, 119900},
		{Period{Yearly, 0}, 1200000, 100000},
		{Period{Yearly, 0}, 100, 8}, // 8.33
		{Period{Months, 3}, 300000, 100000},
		{Period{Months, 6}, 1000, 167}, // 166.67
		{Period{Weekly, 0}, 1200, 5200},
		{Period{Weekly, 0}, 100, 433}, // 433.33
		{Period{Months, 2}, 3, 2},     // 1.5 rounds up
	} {
		if got := MonthlyEquivalent(c.p, c.amount); got != c.want {
			t.Errorf("MonthlyEquivalent(%+v, %d) = %d, want %d", c.p, c.amount, got, c.want)
		}
	}
}

func TestLabel(t *testing.T) {
	for _, c := range []struct {
		p    Period
		due  time.Time
		want string
	}{
		{Period{Monthly, 0}, day(2026, 12, 15), "Pretplata 12/2026"},
		{Period{Monthly, 0}, day(2027, 1, 31), "Pretplata 01/2027"},
		{Period{Months, 3}, day(2026, 12, 15), "Pretplata 12/2026–02/2027"},
		{Period{Months, 6}, day(2027, 1, 15), "Pretplata 01/2027–06/2027"},
		{Period{Months, 24}, day(2027, 1, 15), "Pretplata 01/2027–12/2028"},
		{Period{Yearly, 0}, day(2026, 12, 15), "Pretplata 2026"},
		{Period{Weekly, 0}, day(2026, 12, 1), "Pretplata 49. nedelja 2026"},
		{Period{Weekly, 0}, day(2026, 12, 15), "Pretplata 51. nedelja 2026"},
		{Period{Weekly, 0}, day(2027, 1, 1), "Pretplata 53. nedelja 2026"},
		{Period{Weekly, 0}, day(2027, 1, 5), "Pretplata 1. nedelja 2027"},
	} {
		if got := Label(c.p, c.due); got != c.want {
			t.Errorf("Label(%+v, %v) = %q, want %q", c.p, c.due.Format(time.DateOnly), got, c.want)
		}
	}
}
