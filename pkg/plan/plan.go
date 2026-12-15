// Package plan schedules paying an expense over time: card installments,
// post-dated cheques, a deferred payment or another arrangement. A plan's
// installments add up to the expense's total exactly, the way package
// split divides a bill among members, and its fee is spread over them
// equally.
package plan

import (
	"errors"
	"math/big"
	"time"

	"sitnis/pkg/split"
)

// Methods a plan pays by: card installments, post-dated cheques, the
// whole amount (or a few parts) paid later, and anything else.
const (
	MethodCard     = "card"
	MethodCheques  = "cheques"
	MethodDeferred = "deferred"
	MethodOther    = "other"
)

// Limits on the number of installments in a plan.
const (
	MinInstallments = 1
	MaxInstallments = 36
)

// ChequeLimit is the most a cheque is usually written for, 5.000 RSD in
// para. Larger ones are allowed; clients only warn about them.
const ChequeLimit = 500000

// ErrInvalid means a plan doesn't fit the rules of Check.
var ErrInvalid = errors.New("plan: invalid")

// Valid reports whether method is one of the methods.
func Valid(method string) bool {
	switch method {
	case MethodCard, MethodCheques, MethodDeferred, MethodOther:
		return true
	}

	return false
}

// Check reports whether a plan by method, with a fee, of len(typed)
// installments fits a bill of total. typed are the installments' amounts
// as the user typed them: all 0 to spread the total equally, or all
// positive and adding up to the total.
func Check(method string, total, fee int64, typed []int64) error {
	if !Valid(method) || total <= 0 || fee < 0 || len(typed) < MinInstallments || len(typed) > MaxInstallments {
		return ErrInvalid
	}

	var sum int64
	zeros := 0
	for _, a := range typed {
		switch {
		case a < 0:
			return ErrInvalid
		case a == 0:
			zeros++
		}
		sum += a
	}

	if zeros == len(typed) || (zeros == 0 && sum == total) {
		return nil
	}

	return ErrInvalid
}

// Weights are the weights to store for typed amounts (see Check): 1 each
// when none was typed, else the amounts themselves, so a new total is
// spread in the same proportions.
func Weights(typed []int64) []int64 {
	out := make([]int64, len(typed))
	for i, a := range typed {
		out[i] = a
		if a == 0 {
			out[i] = 1
		}
	}

	return out
}

// Schedule spreads total over installments by weights, by largest
// remainder (split.Amounts), and fee over them equally; the earlier
// installments take the odd para of the fee.
func Schedule(total, fee int64, weights []int64) (amounts, fees []int64) {
	equal := make([]int64, len(weights))
	for i := range equal {
		equal[i] = 1
	}

	return split.Amounts(total, weights), split.Amounts(fee, equal)
}

// Monthly returns count dates a month apart from first, on the same day
// of the month, clamped to the month's last day: from 31 January, 28 (or
// 29) February, then 31 March.
func Monthly(first time.Time, count int) []time.Time {
	out := make([]time.Time, 0, max(count, 0))
	for k := range count {
		out = append(out, AddMonths(first, k))
	}

	return out
}

// AddMonths returns the date k months after anchor, on the same day of
// the month clamped to that month's last day, as midnight UTC: 31 January
// and 1 month is 28 (or 29) February, and 2 months 31 March.
func AddMonths(anchor time.Time, k int) time.Time {
	y, m, d := anchor.Date()
	month := time.Date(y, m+time.Month(k), 1, 0, 0, 0, 0, time.UTC)
	last := month.AddDate(0, 1, -1).Day()

	return month.AddDate(0, 0, min(d, last)-1)
}

// Scale gives one member's share of a plan's parts (installment amounts,
// or their fees): the share of their sum, part/whole of it rounded half
// up, spread over the parts in proportion by largest remainder
// (split.Amounts), so the member's parts add up to it exactly and none
// goes negative. A member with all of the bill (part == whole) gets the
// parts as they are.
func Scale(parts []int64, part, whole int64) []int64 {
	out := make([]int64, len(parts))
	if part == whole || whole <= 0 {
		copy(out, parts)
		return out
	}

	if len(parts) == 0 || part <= 0 {
		return out
	}

	var sum int64
	for _, p := range parts {
		sum += p
	}

	return split.Amounts(share(sum, part, whole), parts)
}

// share is v × part / whole, rounded half up (v, part and whole positive
// or 0), without overflow.
func share(v, part, whole int64) int64 {
	n := new(big.Int).Mul(big.NewInt(v), big.NewInt(part))
	n.Mul(n, big.NewInt(2))
	n.Add(n, big.NewInt(whole))

	return n.Quo(n, big.NewInt(2*whole)).Int64()
}

// OverChequeLimit reports whether a cheque plan in currency has a cheque
// above ChequeLimit; the limit is in dinars, so only RSD plans are checked.
func OverChequeLimit(method, currency string, amounts, fees []int64) bool {
	if method != MethodCheques || currency != "RSD" {
		return false
	}

	for i, a := range amounts {
		f := int64(0)
		if i < len(fees) {
			f = fees[i]
		}
		if a+f > ChequeLimit {
			return true
		}
	}

	return false
}
