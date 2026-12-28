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
// bill's currency (they add up to its total). ModeItems splits it by its
// item lines, each with weights of its own (see Line); a member's part
// is the sum of theirs.
const (
	ModeEqual   = "equal"
	ModePercent = "percent"
	ModeAmounts = "amounts"
	ModeItems   = "items"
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
	return mode == ModeEqual || mode == ModePercent || mode == ModeAmounts || mode == ModeItems
}

// Check reports whether weights fit mode for a bill of total.
func Check(mode string, total int64, weights []int64) error {
	if !Valid(mode) || mode == ModeItems || len(weights) < MinParts || len(weights) > MaxParts {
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

// Line divides an item line's amount (minor units; negative for a
// discount or a deposit returned) by weights as Amounts does, on its
// size: the parts have its sign and add up to it.
func Line(amount int64, weights []int64) []int64 {
	if amount >= 0 {
		return Amounts(amount, weights)
	}

	out := Amounts(-amount, weights)
	for i := range out {
		out[i] = -out[i]
	}

	return out
}

// OutsideLine is the part of an item line of total (minor units; negative
// for a discount) for outside of its quantity (both in thousandths, 0 <=
// outside <= quantity), rounded half away from zero: all of it is exactly
// total, none of it 0.
func OutsideLine(total, quantity, outside int64) int64 {
	if quantity <= 0 || outside <= 0 {
		return 0
	}

	if outside >= quantity {
		return total
	}

	n := new(big.Int).Mul(big.NewInt(total), big.NewInt(outside))
	q, r := new(big.Int).QuoRem(n, big.NewInt(quantity), new(big.Int))
	// Round half away from zero: |2r| >= quantity moves q away from zero.
	if new(big.Int).Abs(new(big.Int).Mul(r, big.NewInt(2))).Cmp(big.NewInt(quantity)) >= 0 {
		q.Add(q, big.NewInt(int64(n.Sign())))
	}

	return q.Int64()
}
