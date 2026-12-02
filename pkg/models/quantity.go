package models

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/jackc/pgx/v5/pgtype"
)

// Quantity is an item quantity in thousandths (1.5 kg = 1500), the
// precision fiscal receipts use. It maps to a numeric(12, 3) column.
type Quantity int64

// QuantityOne is a quantity of 1.
const QuantityOne Quantity = 1000

var errInexactQuantity = errors.New("quantity has more than three decimals")

// NumericValue implements pgtype.NumericValuer.
func (q Quantity) NumericValue() (pgtype.Numeric, error) {
	return pgtype.Numeric{Int: big.NewInt(int64(q)), Exp: -3, Valid: true}, nil
}

// ScanNumeric implements pgtype.NumericScanner.
func (q *Quantity) ScanNumeric(v pgtype.Numeric) error {
	if !v.Valid || v.NaN || v.InfinityModifier != pgtype.Finite {
		return fmt.Errorf("cannot scan %v into a quantity", v)
	}

	// Rescale v.Int × 10^v.Exp to thousandths.
	n := new(big.Int).Set(v.Int)
	shift := int64(v.Exp) + 3
	ten := big.NewInt(10)

	if shift >= 0 {
		n.Mul(n, new(big.Int).Exp(ten, big.NewInt(shift), nil))
	} else {
		var rem big.Int
		n.QuoRem(n, new(big.Int).Exp(ten, big.NewInt(-shift), nil), &rem)
		if rem.Sign() != 0 {
			return errInexactQuantity
		}
	}

	if !n.IsInt64() {
		return fmt.Errorf("quantity %v out of range", v)
	}

	*q = Quantity(n.Int64())

	return nil
}

// String formats the quantity with three decimals and a decimal comma:
// 1,500.
func (q Quantity) String() string {
	sign, v := "", int64(q)
	if v < 0 {
		sign, v = "-", -v
	}

	return fmt.Sprintf("%s%d,%03d", sign, v/1000, v%1000)
}
