package pdfreport

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"sitnis/pkg/models"
)

// months are the Serbian (Latin) month names, as in "novembar 2026.".
var months = [...]string{
	"januar", "februar", "mart", "april", "maj", "jun",
	"jul", "avgust", "septembar", "oktobar", "novembar", "decembar",
}

// MonthName is a month as Serbian writes it: "novembar 2026.".
func MonthName(t time.Time) string {
	return fmt.Sprintf("%s %d.", months[t.Month()-1], t.Year())
}

func capitalize(s string) string {
	if s == "" {
		return s
	}

	return strings.ToUpper(s[:1]) + s[1:]
}

// Money formats minor units of a currency the Serbian way, with dots
// between thousands and a decimal comma: "3.456,00 RSD".
func Money(minor int64, currency string) string {
	return Number(minor, models.MinorUnits(currency)) + " " + currency
}

// Number formats an integer with decimals implied digits after the
// decimal comma, and dots between thousands: Number(345600, 2) is
// "3.456,00".
func Number(v int64, decimals int) string {
	neg := v < 0
	u := uint64(v)
	if neg {
		u = uint64(-v)
	}

	digits := strconv.FormatUint(u, 10)
	if len(digits) <= decimals {
		digits = strings.Repeat("0", decimals-len(digits)+1) + digits
	}

	whole, frac := digits[:len(digits)-decimals], digits[len(digits)-decimals:]

	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}

	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}

	if decimals > 0 {
		b.WriteByte(',')
		b.WriteString(frac)
	}

	return b.String()
}

// Quantity formats thousandths without trailing zeros: 1500 is "1,5",
// 2000 is "2".
func Quantity(q models.Quantity) string {
	s := Number(int64(q), 3)
	if strings.Contains(s, ",") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ",")
	}

	return s
}

// Percent formats a ratio as "12,3 %"; signed adds a "+" to increases.
func Percent(ratio float64, signed bool) string {
	v := math.Round(ratio * 1000)
	s := Number(int64(v), 1) + " %"
	if signed && v > 0 {
		s = "+" + s
	}

	return s
}

// Date formats a day as "12.11.2026.".
func Date(t time.Time) string {
	return t.Format("02.01.2006.")
}
