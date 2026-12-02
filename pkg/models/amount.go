package models

import (
	"fmt"
	"math"
)

// Amount is a sum of money in minor units of its currency (para for RSD:
// 1 RSD = 100 para). The currency is stored next to it (Expense.Currency).
// Its underlying type is int64, so pgx scans bigint columns into it
// directly.
//
// String assumes two decimal places, as RSD, EUR and most currencies
// have; currencies with 0 (JPY) or 3 (KWD) need their own formatting.
type Amount int64

// String formats the amount the Serbian way, without grouping: 1234,50.
func (a Amount) String() string {
	sign := ""
	v := int64(a)
	if v < 0 {
		sign = "-"
		if v == math.MinInt64 {
			// -v overflows; format via uint64.
			u := uint64(math.MaxInt64) + 1
			return fmt.Sprintf("-%d,%02d", u/100, u%100)
		}

		v = -v
	}

	return fmt.Sprintf("%s%d,%02d", sign, v/100, v%100)
}
