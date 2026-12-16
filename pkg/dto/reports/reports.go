// Package reports holds the API types for spending reports and exchange
// rates.
package reports

import (
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/reports"
)

// Range is a span of whole days: From and To are dates, both included.
type Range struct {
	From string `json:"from" format:"date" example:"2026-12-01"`
	To   string `json:"to" format:"date" example:"2026-12-31"`
} //	@name	StatsRange

// RateUsed is the middle rate of a currency that was converted.
type RateUsed struct {
	Currency string `json:"currency" example:"EUR"`
	Unit     int    `json:"unit" example:"1"`
	// Middle is in dinars per Unit, exact.
	Middle string `json:"middle" example:"117.65"`
} //	@name	StatsRateUsed

// RatesInfo is the NBS lists conversions used: each amount converts at
// the list in effect on its own day. ListDate and NBSNo are the newest
// list used, and Used its rates; FirstListDate the oldest, set only when
// more than one list was used.
type RatesInfo struct {
	ListDate      string     `json:"list_date" format:"date"`
	NBSNo         int        `json:"nbs_no"`
	FirstListDate string     `json:"first_list_date,omitempty" format:"date"`
	Used          []RateUsed `json:"used"`
} //	@name	StatsRates

// Category is spending in one category; CategoryID is empty for
// uncategorized spending (items without a category, and amounts not
// itemized yet) and for the fees line.
type Category struct {
	CategoryID string `json:"category_id,omitempty"`
	Name       string `json:"name,omitempty"`
	// GroupID, with WholeBill, is the group whose receipts without items
	// this line is; Name is then the group's.
	GroupID   string `json:"group_id,omitempty"`
	WholeBill bool   `json:"whole_bill,omitempty"`
	// Fees marks the line of payment plans' fees ("Naknade za rate"),
	// without a category, group or name.
	Fees          bool  `json:"fees,omitempty"`
	Total         int64 `json:"total"`
	PreviousTotal int64 `json:"previous_total"`
} //	@name	StatsCategory

// Group is spending in one category group; GroupID is empty for
// uncategorized spending and for the fees line.
type Group struct {
	GroupID string `json:"group_id,omitempty"`
	Name    string `json:"name,omitempty"`
	// Fees marks the line of payment plans' fees ("Naknade za rate").
	Fees          bool  `json:"fees,omitempty"`
	Total         int64 `json:"total"`
	PreviousTotal int64 `json:"previous_total"`
} //	@name	StatsGroup

// Point is spending in a bucket starting on Start.
type Point struct {
	Start string `json:"start" format:"date"`
	Total int64  `json:"total"`
} //	@name	StatsPoint

// Merchant is spending at one merchant.
type Merchant struct {
	Name  string `json:"name"`
	TaxID string `json:"tax_id,omitempty"`
	Total int64  `json:"total"`
	Count int    `json:"count"`
} //	@name	StatsMerchant

// Item is one of the period's most expensive item lines. Total is in the
// report's currency; OriginalTotal is in Currency, the expense's.
type Item struct {
	ID            string    `json:"id" format:"uuid"`
	ExpenseID     string    `json:"expense_id" format:"uuid"`
	Name          string    `json:"name" example:"Usisivač"`
	Merchant      string    `json:"merchant" example:"Maxi"`
	IssuedAt      time.Time `json:"issued_at"`
	QuantityMilli int64     `json:"quantity_milli" example:"1000"`
	Total         int64     `json:"total"`
	OriginalTotal int64     `json:"original_total"`
	Currency      string    `json:"currency" example:"RSD"`
} //	@name	StatsItem

// Member is spending on expenses one member added.
type Member struct {
	UserID string `json:"user_id"`
	Total  int64  `json:"total"`
} //	@name	StatsMember

// CurrencyLine is spending in one original currency: OriginalTotal in
// it, ConvertedTotal in the report's currency.
type CurrencyLine struct {
	Currency       string `json:"currency"`
	OriginalTotal  int64  `json:"original_total"`
	ConvertedTotal int64  `json:"converted_total"`
	Count          int    `json:"count"`
} //	@name	StatsCurrency

// Stats is GET /api/v1/stats. Amounts are in minor units of Currency.
type Stats struct {
	Period   Range  `json:"period"`
	Previous Range  `json:"previous"`
	Bucket   string `json:"bucket" enums:"day,week,month"`
	// Basis is when spending counted: paid (a payment plan's
	// installments on their dates, with their fees) or bought (all of it
	// on the day of purchase).
	Basis    string `json:"basis" enums:"paid,bought"`
	Currency string `json:"currency" example:"RSD"`
	// RequestedCurrency is the currency asked for (yours, or the currency
	// parameter) when the report is in RSD instead because there was no
	// exchange rate for it.
	RequestedCurrency string `json:"requested_currency,omitempty" example:"EUR"`
	// Rates is set when amounts in other currencies were converted.
	Rates         *RatesInfo `json:"rates,omitempty"`
	Total         int64      `json:"total"`
	PreviousTotal int64      `json:"previous_total"`
	Count         int        `json:"count"`
	ByCategory    []Category `json:"by_category"`
	// ByGroup is ByCategory summed by the categories' groups.
	ByGroup      []Group        `json:"by_group"`
	OverTime     []Point        `json:"over_time"`
	TopMerchants []Merchant     `json:"top_merchants"`
	TopItems     []Item         `json:"top_items"`
	ByMember     []Member       `json:"by_member,omitempty"`
	ByCurrency   []CurrencyLine `json:"by_currency"`
	// Unconverted are amounts in currencies without a rate; they are not
	// in the totals.
	Unconverted []CurrencyLine `json:"unconverted,omitempty"`
} //	@name	Stats

func rng(p svc.Period) Range {
	return Range{From: p.From.Format(time.DateOnly), To: p.To.AddDate(0, 0, -1).Format(time.DateOnly)}
}

// FromReport converts a report.
func FromReport(r svc.Report) Stats {
	out := Stats{
		Period: rng(r.Period), Previous: rng(r.Previous), Bucket: string(r.Bucket), Basis: string(r.Basis), Currency: r.Currency,
		RequestedCurrency: r.Requested,
		Total:             r.Total, PreviousTotal: r.PreviousTotal, Count: r.Count,
		ByCategory: []Category{}, ByGroup: []Group{}, OverTime: []Point{}, TopMerchants: []Merchant{}, TopItems: []Item{}, ByCurrency: []CurrencyLine{},
	}

	if r.Rates != nil {
		info := RatesInfo{ListDate: r.Rates.Date.Format(time.DateOnly), NBSNo: r.Rates.No, Used: []RateUsed{}}
		if r.FirstRates != nil && !r.FirstRates.Date.Equal(r.Rates.Date) {
			info.FirstListDate = r.FirstRates.Date.Format(time.DateOnly)
		}
		for _, c := range r.RatesUsed {
			if rate, ok := r.Rates.Rates[c]; ok {
				info.Used = append(info.Used, RateUsed{Currency: c, Unit: rate.Unit, Middle: Decimal(rate.Middle)})
			}
		}
		out.Rates = &info
	}

	for _, c := range r.Categories {
		line := Category{Name: c.Name, Fees: c.Fees, Total: c.Total, PreviousTotal: c.Previous}
		switch {
		case c.WholeBill:
			line.GroupID, line.WholeBill = dto.FormatID(c.ID), true
		case c.ID.Valid:
			line.CategoryID = dto.FormatID(c.ID)
		}
		out.ByCategory = append(out.ByCategory, line)
	}

	for _, g := range r.Groups {
		line := Group{Name: g.Name, Fees: g.Fees, Total: g.Total, PreviousTotal: g.Previous}
		if g.ID.Valid {
			line.GroupID = dto.FormatID(g.ID)
		}
		out.ByGroup = append(out.ByGroup, line)
	}

	for _, p := range r.OverTime {
		out.OverTime = append(out.OverTime, Point{Start: p.Start.Format(time.DateOnly), Total: p.Total})
	}

	for _, m := range r.Merchants {
		out.TopMerchants = append(out.TopMerchants, Merchant{Name: m.Name, TaxID: m.TaxID, Total: m.Total, Count: m.Count})
	}

	for _, it := range r.Items {
		out.TopItems = append(out.TopItems, Item{
			ID: dto.FormatID(it.ID), ExpenseID: dto.FormatID(it.ExpenseID), Name: it.Name, Merchant: it.Merchant,
			IssuedAt: it.IssuedAt, QuantityMilli: int64(it.Quantity), Total: it.Total, OriginalTotal: it.Original, Currency: it.Currency,
		})
	}

	for _, m := range r.Members {
		out.ByMember = append(out.ByMember, Member{UserID: dto.FormatID(m.UserID), Total: m.Total})
	}

	for _, c := range r.ByCurrency {
		out.ByCurrency = append(out.ByCurrency, CurrencyLine{Currency: c.Currency, OriginalTotal: c.Original, ConvertedTotal: c.Converted, Count: c.Count})
	}

	for _, c := range r.Unconverted {
		out.Unconverted = append(out.Unconverted, CurrencyLine{Currency: c.Currency, OriginalTotal: c.Original, Count: c.Count})
	}

	return out
}

// Rate is one currency in GET /api/v1/exchange-rates.
type Rate struct {
	Currency string `json:"currency" example:"EUR"`
	Unit     int    `json:"unit" example:"1"`
	// Middle is dinars per Unit, exact (up to 6 decimals).
	Middle string `json:"middle" example:"117.65"`
	// MinorUnits is the currency's number of decimal places.
	MinorUnits int `json:"minor_units" example:"2"`
} //	@name	ExchangeRate

// RateList is GET /api/v1/exchange-rates: the NBS official middle rates
// in effect today. To convert an amount (minor units) from A to B, as the
// server does, exactly: amount × (middle_A / unit_A) ÷ (middle_B / unit_B)
// × 10^minor_B ÷ 10^minor_A, rounded half away from zero; RSD is middle 1,
// unit 1, minor units 2.
type RateList struct {
	ListDate string `json:"list_date" format:"date" example:"2026-12-02"`
	NBSNo    int    `json:"nbs_no" example:"230"`
	Rates    []Rate `json:"rates"`
	// Source must be shown with converted amounts.
	Source string `json:"source" example:"Narodna banka Srbije"`
} //	@name	ExchangeRates

// RatesOnDays is GET /api/v1/exchange-rates/days: the lists in effect on
// the days asked for.
type RatesOnDays struct {
	// Days maps each day asked for (YYYY-MM-DD) to the date of the list
	// in effect on it, one of Lists.
	Days  map[string]string `json:"days"`
	Lists []RateList        `json:"lists"`
} //	@name	ExchangeRatesOnDays

// FromRatesOn converts the lists in effect on days (day → list date),
// lists oldest first.
func FromRatesOn(days map[string]string, lists map[time.Time]models.RateList) RatesOnDays {
	out := RatesOnDays{Days: days, Lists: []RateList{}}
	for _, d := range slices.SortedFunc(maps.Keys(lists), time.Time.Compare) {
		out.Lists = append(out.Lists, FromRateList(lists[d]))
	}

	return out
}

// FromRateList converts a list, currencies in alphabetical order.
func FromRateList(list models.RateList) RateList {
	out := RateList{ListDate: list.Date.Format(time.DateOnly), NBSNo: list.No, Rates: []Rate{}, Source: "Narodna banka Srbije"}
	for _, cur := range slices.Sorted(maps.Keys(list.Rates)) {
		r := list.Rates[cur]
		out.Rates = append(out.Rates, Rate{Currency: cur, Unit: r.Unit, Middle: Decimal(r.Middle), MinorUnits: models.MinorUnits(cur)})
	}

	return out
}

// Decimal writes an exact rate (at most 6 decimals) without trailing
// zeros.
func Decimal(r *big.Rat) string {
	s := strings.TrimRight(r.FloatString(6), "0")
	return strings.TrimSuffix(s, ".")
}
