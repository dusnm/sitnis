// Package subscription schedules recurring payments that never end by
// themselves (Netflix, a gym, insurance): every period a charge falls
// due and becomes an expense, until the subscription is cancelled.
// Charges are counted from an anchor date, the way package plan counts
// monthly installments, so a monthly subscription from 31 January is
// charged on 28 February, then 31 March.
package subscription

import (
	"fmt"
	"math/big"
	"time"

	"sitnis/pkg/plan"
)

// Periods a subscription repeats in.
const (
	Weekly  = "weekly"
	Monthly = "monthly"
	// Months is every N months (MinMonths to MaxMonths): quarterly, twice
	// a year.
	Months = "months"
	Yearly = "yearly"
)

// Limits on N for a subscription charged every N months; 1 and 12 are
// Monthly and Yearly.
const (
	MinMonths = 2
	MaxMonths = 24
)

// maxCatchUp bounds how many charges Due returns at once, so a
// subscription left alone for years can't flood its owner with expenses
// in one run (a weekly one over a year is 53).
const maxCatchUp = 60

// Period is how often a subscription is charged: Weekly, Monthly, Yearly,
// or Months with N.
type Period struct {
	Kind string
	// N is the number of months for Months; 0 otherwise.
	N int
}

// Valid reports whether p is one of the periods, with N in range for
// Months and 0 for the others.
func (p Period) Valid() bool {
	switch p.Kind {
	case Weekly, Monthly, Yearly:
		return p.N == 0
	case Months:
		return p.N >= MinMonths && p.N <= MaxMonths
	}

	return false
}

// months is the length of p in months; 0 for Weekly.
func (p Period) months() int {
	switch p.Kind {
	case Monthly:
		return 1
	case Months:
		return p.N
	case Yearly:
		return 12
	}

	return 0
}

// Nth returns the date of charge k (0 for anchor itself) of a
// subscription charged every p from anchor, as midnight UTC.
func Nth(p Period, anchor time.Time, k int) time.Time {
	y, m, d := anchor.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if p.Kind == Weekly {
		return day.AddDate(0, 0, 7*k)
	}

	return plan.AddMonths(day, k*p.months())
}

// After returns the first charge of a subscription charged every p from
// anchor that falls after day; anchor itself when it does.
func After(p Period, anchor, day time.Time) time.Time {
	// Estimate k from the distance, then step: months are uneven.
	k := 0
	if days := int(day.Sub(anchor).Hours() / 24); days > 0 {
		if p.Kind == Weekly {
			k = days / 7
		} else {
			k = days / 31 / p.months()
		}
	}

	for k > 0 && Nth(p, anchor, k-1).After(day) {
		k--
	}

	for !Nth(p, anchor, k).After(day) {
		k++
	}

	return Nth(p, anchor, k)
}

// Due returns the charges of a subscription charged every p from anchor
// whose dates are from next to today, at most maxCatchUp of them, and
// the next date after them. next is a charge date of the subscription.
func Due(p Period, anchor, next, today time.Time) (due []time.Time, after time.Time) {
	for !next.After(today) && len(due) < maxCatchUp {
		due = append(due, next)
		next = After(p, anchor, next)
	}

	return due, next
}

// InMonth returns the charges still to come this month of a subscription
// charged every p from anchor: from next, its next charge, to the end of
// today's month. Several for a weekly one, none when next is later.
func InMonth(p Period, anchor, next, today time.Time) []time.Time {
	y, m, _ := today.Date()
	end := time.Date(y, m+1, 1, 0, 0, 0, 0, time.UTC)

	var out []time.Time
	for next.Before(end) && len(out) < 6 {
		out = append(out, next)
		next = After(p, anchor, next)
	}

	return out
}

// MonthlyEquivalent is what a subscription of amount every p costs a
// month, rounded half up: a yearly one a twelfth, every N months an Nth,
// a weekly one 52/12 of it.
func MonthlyEquivalent(p Period, amount int64) int64 {
	num, den := big.NewInt(amount), big.NewInt(1)
	switch p.Kind {
	case Weekly:
		num.Mul(num, big.NewInt(52))
		den.SetInt64(12)
	default:
		den.SetInt64(int64(max(p.months(), 1)))
	}

	// (2·num + den) / (2·den), half up for non-negative amounts.
	num.Mul(num, big.NewInt(2)).Add(num, den)
	den.Mul(den, big.NewInt(2))

	return num.Quo(num, den).Int64()
}

// Label is the name of the item a charge's expense has, by period:
//
//	monthly        Pretplata 12/2026
//	every N months Pretplata 12/2026–02/2027 (the months it covers)
//	yearly         Pretplata 2026
//	weekly         Pretplata 51. nedelja 2026 (ISO week and year)
func Label(p Period, due time.Time) string {
	switch p.Kind {
	case Weekly:
		y, w := due.ISOWeek()
		return fmt.Sprintf("Pretplata %d. nedelja %d", w, y)
	case Yearly:
		return fmt.Sprintf("Pretplata %d", due.Year())
	case Months:
		y, m, _ := due.Date()
		last := time.Date(y, m+time.Month(p.N-1), 1, 0, 0, 0, 0, time.UTC)

		return fmt.Sprintf("Pretplata %02d/%d–%02d/%d", int(m), y, int(last.Month()), last.Year())
	}

	return fmt.Sprintf("Pretplata %02d/%d", int(due.Month()), due.Year())
}
