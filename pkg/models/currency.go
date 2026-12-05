package models

import (
	"math/big"
	"slices"
	"time"
)

// ReportCurrencies are the currencies a user may choose to see amounts in:
// the dinar and the four most used foreign currencies, all on every NBS
// middle rate list. Amounts are shown in RSD while the chosen one has no
// rate (see services/reports).
var ReportCurrencies = []string{"RSD", "EUR", "USD", "CHF", "GBP"}

// ValidReportCurrency reports whether c is one of ReportCurrencies.
func ValidReportCurrency(c string) bool { return slices.Contains(ReportCurrencies, c) }

// minorUnits are the ISO 4217 exponents that aren't 2.
var minorUnits = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0,
	"RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// MinorUnits is how many decimal places a currency's amounts have: amounts
// are stored in units of 10^-MinorUnits (para for RSD).
func MinorUnits(currency string) int {
	if n, ok := minorUnits[currency]; ok {
		return n
	}

	return 2
}

// RateList is one of the National Bank of Serbia's official middle
// exchange rate lists: dinars per Unit of each currency.
type RateList struct {
	// No is the list's number within its year.
	No int
	// Date is the day the list is for (midnight UTC, the date only).
	Date  time.Time
	Rates map[string]Rate
}

// Rate is the middle rate of one currency.
type Rate struct {
	// Unit is how many of the currency the rate is for (100 for HUF and
	// JPY).
	Unit int
	// Middle is in dinars, exact (e.g. 117.65).
	Middle *big.Rat
}
