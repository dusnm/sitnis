// Package split divides a bill's total among household members by
// weights, so that the parts add up to the total exactly.
package split

import (
	"errors"
	"math/big"
	"sort"
)

// Modes a bill can be split by. The weights mean, in order: one each,
// basis points (they add up to PercentTotal), and minor units of the
// bill's currency (they add up to its total).
const (
	ModeEqual   = "equal"
	ModePercent = "percent"
	ModeAmounts = "amounts"
)

// PercentTotal is what the weights of a split by percentages add up to:
// 100 % in basis points.
const PercentTotal = 10000

// Limits on the number of people a bill can be split among.
const (
	MinParts = 2
	MaxParts = 20
)

// ErrInvalid means the weights don't fit the mode: a weight that isn't
// positive, or weights that don't add up to what the mode needs.
var ErrInvalid = errors.New("split: invalid weights")

// Valid reports whether mode is one of the modes.
func Valid(mode string) bool {
	return mode == ModeEqual || mode == ModePercent || mode == ModeAmounts
}

// Check reports whether weights fit mode for a bill of total.
func Check(mode string, total int64, weights []int64) error {
	if !Valid(mode) || len(weights) < MinParts || len(weights) > MaxParts {
		return ErrInvalid
	}

	var sum int64
	for _, w := range weights {
		if w <= 0 {
			return ErrInvalid
		}
		sum += w
	}

	switch mode {
	case ModePercent:
		if sum != PercentTotal {
			return ErrInvalid
		}
	case ModeAmounts:
		if sum != total {
			return ErrInvalid
		}
	}

	return nil
}

// Amounts divides total (positive, in minor units) in proportion to
// weights (each positive) by largest remainder: each part is rounded
// down, and the units left over go to the largest remainders, ties to
// the earlier weight. The parts add up to total.
func Amounts(total int64, weights []int64) []int64 {
	out := make([]int64, len(weights))
	if len(weights) == 0 || total <= 0 {
		return out
	}

	sum := new(big.Int)
	for _, w := range weights {
		sum.Add(sum, big.NewInt(w))
	}
	if sum.Sign() <= 0 {
		return out
	}

	rems := make([]*big.Int, len(weights))
	var given int64
	t := big.NewInt(total)
	for i, w := range weights {
		q, r := new(big.Int).QuoRem(new(big.Int).Mul(t, big.NewInt(w)), sum, new(big.Int))
		out[i] = q.Int64()
		rems[i] = r
		given += out[i]
	}

	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rems[order[a]].Cmp(rems[order[b]]) > 0 })
	for k := 0; given < total; k++ {
		out[order[k%len(order)]]++
		given++
	}

	return out
}
