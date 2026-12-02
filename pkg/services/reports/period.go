package reports

import (
	"errors"
	"fmt"
	"time"
)

// Kind is how a report's period is chosen.
type Kind string

const (
	// LastWeek is the last 7 days, today included.
	LastWeek Kind = "week"
	// CalendarWeek is Monday to Sunday.
	CalendarWeek Kind = "calendar_week"
	// LastMonth is the last 30 days, today included.
	LastMonth Kind = "month"
	// CalendarMonth is the 1st to the last day of a month.
	CalendarMonth Kind = "calendar_month"
	// Months is the last N calendar months, this one included.
	Months Kind = "months"
	// CalendarYear is January to December.
	CalendarYear Kind = "calendar_year"
	// Custom is from a date to a date, both included.
	Custom Kind = "custom"
)

// Kinds lists the kinds, for validation and docs.
var Kinds = []Kind{LastWeek, CalendarWeek, LastMonth, CalendarMonth, Months, CalendarYear, Custom}

const (
	maxMonths     = 24
	maxCustomDays = 3*366 + 1
)

// ErrPeriod means the period's parameters are invalid.
var ErrPeriod = errors.New("invalid report period")

// Bucket is the unit of a report's spending over time.
type Bucket string

const (
	Day   Bucket = "day"
	Week  Bucket = "week"
	Month Bucket = "month"
)

// Period is a span of whole days in loc: From inclusive, To exclusive,
// both at midnight.
type Period struct {
	From, To time.Time
}

// Days is the period's length in calendar days.
func (p Period) Days() int {
	a, b := p.From, p.To
	return int(time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

// Bucket is the bucket size for spending over time: days up to a month,
// weeks up to a quarter, else months.
func (p Period) Bucket() Bucket {
	switch d := p.Days(); {
	case d <= 31:
		return Day
	case d <= 92:
		return Week
	}

	return Month
}

// Spec asks for a period: Kind, N (Months only), Offset (0 the current
// period, -1 the one before, …), From and To (Custom only, YYYY-MM-DD,
// both included).
type Spec struct {
	Kind     Kind
	N        int
	Offset   int
	From, To string
}

func midnight(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// Resolve turns a spec into the period and the one before it (of the same
// length, or the previous calendar unit), as of now.
//
// A calendar period still in progress (this week, month, n months or
// year) is compared like for like: the previous one ends on the same
// calendar date as today, so on 9 December it is 1–9 November, not all
// of November. When that date doesn't exist (31 March against February),
// the previous period is whole.
func Resolve(s Spec, now time.Time, loc *time.Location) (cur, prev Period, err error) {
	today := midnight(now, loc)
	days := func(from time.Time, n int) Period { return Period{From: from, To: from.AddDate(0, 0, n)} }
	shiftDays := func(p Period, n int) Period { return Period{From: p.From.AddDate(0, 0, n), To: p.To.AddDate(0, 0, n)} }
	months := func(from time.Time, n int) Period { return Period{From: from, To: from.AddDate(0, n, 0)} }

	if s.Offset > 0 || s.Offset < -1000 {
		return cur, prev, fmt.Errorf("%w: offset must be 0 or less", ErrPeriod)
	}

	switch s.Kind {
	case LastWeek, LastMonth:
		n := 7
		if s.Kind == LastMonth {
			n = 30
		}
		cur = shiftDays(days(today.AddDate(0, 0, 1-n), n), n*s.Offset)
		prev = shiftDays(cur, -n)
	case CalendarWeek:
		monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		cur = shiftDays(days(monday, 7), 7*s.Offset)
		prev = shiftDays(cur, -7)
	case CalendarMonth, Months:
		n := 1
		if s.Kind == Months {
			if s.N < 1 || s.N > maxMonths {
				return cur, prev, fmt.Errorf("%w: n must be 1 to %d", ErrPeriod, maxMonths)
			}
			n = s.N
		}
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 1-n+n*s.Offset, 0)
		cur = months(first, n)
		prev = months(first.AddDate(0, -n, 0), n)
	case CalendarYear:
		first := time.Date(today.Year()+s.Offset, 1, 1, 0, 0, 0, 0, loc)
		cur = Period{From: first, To: first.AddDate(1, 0, 0)}
		prev = Period{From: first.AddDate(-1, 0, 0), To: first}
	case Custom:
		from, err1 := time.ParseInLocation(time.DateOnly, s.From, loc)
		to, err2 := time.ParseInLocation(time.DateOnly, s.To, loc)
		if err1 != nil || err2 != nil {
			return cur, prev, fmt.Errorf("%w: from and to must be YYYY-MM-DD", ErrPeriod)
		}
		cur = Period{From: from, To: to.AddDate(0, 0, 1)}
		n := cur.Days()
		if n < 1 || n > maxCustomDays {
			return cur, prev, fmt.Errorf("%w: to must be on or after from, at most 3 years later", ErrPeriod)
		}
		cur = shiftDays(cur, n*s.Offset)
		prev = shiftDays(cur, -n)
	default:
		return cur, prev, fmt.Errorf("%w: unknown kind %q", ErrPeriod, s.Kind)
	}

	if !today.Before(cur.From) && today.Before(cur.To) {
		tomorrow := today.AddDate(0, 0, 1)
		var end time.Time
		switch s.Kind {
		case CalendarWeek:
			end = tomorrow.AddDate(0, 0, -7)
		case CalendarMonth:
			end = tomorrow.AddDate(0, -1, 0)
		case Months:
			end = tomorrow.AddDate(0, -s.N, 0)
		case CalendarYear:
			end = tomorrow.AddDate(-1, 0, 0)
		}

		// AddDate normalizes a missing day (Feb 31) into the next month,
		// past the previous period's end: then it stays whole.
		if !end.IsZero() && end.Before(prev.To) {
			prev.To = end
		}
	}

	return cur, prev, nil
}
