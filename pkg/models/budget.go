package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// A budget's month starts on a day of the month from 1 to MaxBudgetStartDay,
// so every month has it.
const (
	MaxBudgetStartDay = 28
	// WholeBudget is all of a budget in shares (basis points).
	WholeBudget = 10000
)

// Budget is how much a household means to spend in a month starting on
// StartDay, optionally split by category group.
type Budget struct {
	HouseholdID pgtype.UUID
	// Amount is in minor units of Currency.
	Amount   int64
	Currency string
	StartDay int
	// Advanced is set when the budget is split by group; Shares are kept
	// either way.
	Advanced bool
	// Shares are the split, by group, in basis points of WholeBudget;
	// empty when it was never split.
	Shares    []BudgetShare
	UpdatedAt time.Time
}

// BudgetShare is one category group's share of a budget, in basis points.
type BudgetShare struct {
	GroupID pgtype.UUID
	Share   int
	// Locked keeps the share put while the others are moved.
	Locked bool
}

// ValidBudgetStartDay reports whether d can start a budget's month.
func ValidBudgetStartDay(d int) bool { return d >= 1 && d <= MaxBudgetStartDay }

// BudgetPeriod returns the budget month holding now, in loc: from its
// start day this month (last month, before that day) to the day before
// the next one; to is the next start, exclusive.
func BudgetPeriod(now time.Time, startDay int, loc *time.Location) (from, to time.Time) {
	y, m, d := now.In(loc).Date()
	from = time.Date(y, m, startDay, 0, 0, 0, 0, loc)
	if d < startDay {
		from = from.AddDate(0, -1, 0)
	}

	return from, from.AddDate(0, 1, 0)
}

// Apportion splits total by weights, in proportion, into whole parts that
// add up to total exactly (largest remainder first, ties to the earlier
// weight). All weights zero (or none) give all zeros.
func Apportion(total int64, weights []int64) []int64 {
	out := make([]int64, len(weights))

	var sum int64
	for _, w := range weights {
		sum += max(w, 0)
	}

	if sum == 0 || total <= 0 {
		return out
	}

	type rest struct {
		i int
		r int64
	}

	rests := make([]rest, 0, len(weights))
	left := total
	for i, w := range weights {
		w = max(w, 0)
		// total*w can't overflow: amounts and spending are far below 2^63/2^31.
		out[i] = total * w / sum
		left -= out[i]
		rests = append(rests, rest{i, total * w % sum})
	}

	for left > 0 {
		best := -1
		for j, r := range rests {
			if r.r > 0 && (best < 0 || r.r > rests[best].r) {
				best = j
			}
		}

		if best < 0 {
			break
		}

		out[rests[best].i]++
		rests[best].r = 0
		left--
	}

	return out
}
