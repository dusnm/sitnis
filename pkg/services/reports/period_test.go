package reports

import (
	"errors"
	"testing"
	"time"
)

func TestResolve(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	now := time.Date(2026, 12, 2, 23, 30, 0, 0, loc) // a Wednesday, late evening
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, loc) }

	for _, c := range []struct {
		spec       Spec
		from, to   time.Time
		pfrom, pto time.Time
		bucket     Bucket
	}{
		{Spec{Kind: LastWeek}, d(2026, 11, 26), d(2026, 12, 3), d(2026, 11, 19), d(2026, 11, 26), Day},
		{Spec{Kind: LastWeek, Offset: -1}, d(2026, 11, 19), d(2026, 11, 26), d(2026, 11, 12), d(2026, 11, 19), Day},
		// In progress: compared with the same days before (Monday–Wednesday).
		{Spec{Kind: CalendarWeek}, d(2026, 11, 30), d(2026, 12, 7), d(2026, 11, 23), d(2026, 11, 26), Day},
		{Spec{Kind: CalendarWeek, Offset: -1}, d(2026, 11, 23), d(2026, 11, 30), d(2026, 11, 16), d(2026, 11, 23), Day},
		{Spec{Kind: LastMonth}, d(2026, 11, 3), d(2026, 12, 3), d(2026, 10, 4), d(2026, 11, 3), Day},
		{Spec{Kind: CalendarMonth}, d(2026, 12, 1), d(2027, 1, 1), d(2026, 11, 1), d(2026, 11, 3), Day},
		{Spec{Kind: CalendarMonth, Offset: -1}, d(2026, 11, 1), d(2026, 12, 1), d(2026, 10, 1), d(2026, 11, 1), Day},
		{Spec{Kind: CalendarMonth, Offset: -12}, d(2025, 12, 1), d(2026, 1, 1), d(2025, 11, 1), d(2025, 12, 1), Day},
		{Spec{Kind: Months, N: 3}, d(2026, 10, 1), d(2027, 1, 1), d(2026, 7, 1), d(2026, 9, 3), Week},
		{Spec{Kind: Months, N: 6, Offset: -1}, d(2026, 1, 1), d(2026, 7, 1), d(2025, 7, 1), d(2026, 1, 1), Month},
		{Spec{Kind: CalendarYear}, d(2026, 1, 1), d(2027, 1, 1), d(2025, 1, 1), d(2025, 12, 3), Month},
		// Across the end of daylight saving time (25 Oct 2026): still midnights.
		{Spec{Kind: Custom, From: "2026-10-20", To: "2026-10-30"}, d(2026, 10, 20), d(2026, 10, 31), d(2026, 10, 9), d(2026, 10, 20), Day},
		{Spec{Kind: Custom, From: "2026-10-20", To: "2026-10-30", Offset: -1}, d(2026, 10, 9), d(2026, 10, 20), d(2026, 9, 28), d(2026, 10, 9), Day},
	} {
		cur, prev, err := Resolve(c.spec, now, loc)
		if err != nil {
			t.Fatalf("%+v: %v", c.spec, err)
		}

		if !cur.From.Equal(c.from) || !cur.To.Equal(c.to) || !prev.From.Equal(c.pfrom) || !prev.To.Equal(c.pto) || cur.Bucket() != c.bucket {
			t.Errorf("%+v: %v–%v (prev %v–%v, %s)", c.spec, cur.From, cur.To, prev.From, prev.To, cur.Bucket())
		}

		if cur.From.Hour() != 0 || cur.To.Hour() != 0 {
			t.Errorf("%+v: not midnights", c.spec)
		}
	}

	for _, bad := range []Spec{
		{Kind: "fortnight"},
		{Kind: Months, N: 0},
		{Kind: Months, N: 25},
		{Kind: LastWeek, Offset: 1},
		{Kind: Custom, From: "2026-12-10", To: "2026-12-01"},
		{Kind: Custom, From: "2020-01-01", To: "2026-12-01"},
		{Kind: Custom, From: "1.12.2026"},
	} {
		if _, _, err := Resolve(bad, now, loc); !errors.Is(err, ErrPeriod) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

// The previous month ends on the same date as today, or is whole when
// that date doesn't exist.
func TestResolveMonthToDate(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Belgrade")
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, loc) }

	for _, c := range []struct {
		now, pto time.Time
	}{
		{d(2026, 12, 9).Add(10 * time.Hour), d(2026, 11, 10)}, // 1–9 November
		{d(2026, 12, 1), d(2026, 11, 2)},                      // the first day
		{d(2026, 12, 31).Add(23 * time.Hour), d(2026, 12, 1)}, // all of November
		{d(2027, 3, 30), d(2027, 3, 1)},                       // no 30 February: all of it
		{d(2027, 3, 28), d(2027, 3, 1)},                       // 28 February is its last day
		{d(2027, 3, 27), d(2027, 2, 28)},
	} {
		_, prev, err := Resolve(Spec{Kind: CalendarMonth}, c.now, loc)
		if err != nil {
			t.Fatal(err)
		}

		if !prev.To.Equal(c.pto) {
			t.Errorf("on %v: previous ends %v, want %v", c.now, prev.To, c.pto)
		}
	}
}
