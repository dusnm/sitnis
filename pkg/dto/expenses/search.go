package expenses

import (
	"math/big"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// Search query bounds for GET /api/v1/search, in letters.
const (
	MinSearchLength = 2
	MaxSearchLength = 100
)

// maxPrice keeps typed amounts to what an int64 of minor units holds
// after conversion, with room to spare.
var maxPrice = big.NewRat(1_000_000_000_000, 1)

var (
	// An operator and an amount, once spaces between them are gone.
	priceBound = regexp.MustCompile(`^(>=|<=|≥|≤|>|<|=|~)(` + amountPattern + `)$`)
	// A range, from-to.
	priceRange = regexp.MustCompile(`^(` + amountPattern + `)-(` + amountPattern + `)$`)
	// Spaces after an operator and around a range's dash go, so "> 3.000"
	// and "1000 – 3000" read as one word.
	opSpace    = regexp.MustCompile(`(>=|<=|≥|≤|>|<|=|~)\s+(\d)`)
	rangeSpace = regexp.MustCompile(`(\d)\s*(?:-|–|\.\.)\s*(\d)`)
	thousands  = regexp.MustCompile(`^\d{1,3}(?:\.\d{3})+$`)
)

// An amount the Serbian way (3.000, 3.000,50, 3000,5) or with a decimal
// point (12.5).
const amountPattern = `\d{1,3}(?:\.\d{3})+(?:,\d+)?|\d+(?:[.,]\d+)?`

// parseAmount reads an amount matching amountPattern: dots group
// thousands when a comma follows or when they're followed by exactly
// three digits; otherwise a dot or comma is the decimal mark.
func parseAmount(s string) (*big.Rat, bool) {
	switch {
	case strings.Contains(s, ","):
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	case thousands.MatchString(s):
		s = strings.ReplaceAll(s, ".", "")
	}

	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Cmp(maxPrice) > 0 {
		return nil, false
	}

	return r, true
}

// ParseSearchQuery reads GET /api/v1/search: q is words and at most a
// few amount bounds (>3000, >=3000, <3000, <=3000, =3000, ~3000 for ±10%,
// 1000-3000; ≥ and ≤ too), in currency (ISO 4217, optional). Bounds
// combine: ">1000 <3000" is between the two; = and ~ stand alone. Words
// need MinSearchLength letters unless an amount is there; with one,
// fewer are ignored.
func ParseSearchQuery(q url.Values) (models.SearchQuery, error) {
	var v sienna.ValidationError
	raw := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(raw) > MaxSearchLength {
		v.AddParam("q", "must be at most 100 letters")
		return models.SearchQuery{}, v.Err()
	}

	var out models.SearchQuery
	if c := q.Get("currency"); c != "" {
		if !isCurrencyCode(c) {
			v.AddParam("currency", "must be a 3-letter ISO 4217 code")
		}

		out.Currency = strings.ToUpper(c)
	}

	norm := rangeSpace.ReplaceAllString(opSpace.ReplaceAllString(raw, "$1$2"), "$1-$2")

	var words []string
	var p models.Price
	priced, alone, bounds := false, false, 0

	lower := func(x *big.Rat, exclusive bool) {
		if p.Min == nil || x.Cmp(p.Min) > 0 || (x.Cmp(p.Min) == 0 && exclusive) {
			p.Min, p.MinExclusive = x, exclusive
		}
	}

	upper := func(x *big.Rat, exclusive bool) {
		if p.Max == nil || x.Cmp(p.Max) < 0 || (x.Cmp(p.Max) == 0 && exclusive) {
			p.Max, p.MaxExclusive = x, exclusive
		}
	}

	for _, w := range strings.Fields(norm) {
		if m := priceRange.FindStringSubmatch(w); m != nil {
			a, okA := parseAmount(m[1])
			b, okB := parseAmount(m[2])
			if !okA || !okB {
				v.AddParam("q", "has an amount too large")
				continue
			}

			if a.Cmp(b) > 0 {
				a, b = b, a
			}

			lower(a, false)
			upper(b, false)
			priced = true
			bounds++

			continue
		}

		m := priceBound.FindStringSubmatch(w)
		if m == nil {
			words = append(words, w)
			continue
		}

		x, ok := parseAmount(m[2])
		if !ok {
			v.AddParam("q", "has an amount too large")
			continue
		}

		priced = true
		bounds++

		switch m[1] {
		case ">":
			lower(x, true)
		case ">=", "≥":
			lower(x, false)
		case "<":
			upper(x, true)
		case "<=", "≤":
			upper(x, false)
		case "=":
			alone = true
			p.Exact = true
			lower(x, false)
			upper(x, false)
		case "~":
			alone = true
			lower(new(big.Rat).Mul(x, big.NewRat(9, 10)), false)
			upper(new(big.Rat).Mul(x, big.NewRat(11, 10)), false)
		}
	}

	if alone && bounds > 1 {
		v.AddParam("q", "can't combine = or ~ with another amount")
	}

	if p.Min != nil && p.Max != nil {
		if c := p.Min.Cmp(p.Max); c > 0 || (c == 0 && (p.MinExclusive || p.MaxExclusive)) {
			v.AddParam("q", "has amounts no number can meet")
		}
	}

	out.Text = strings.Join(words, " ")
	if priced {
		out.Price = &p
		if utf8.RuneCountInString(out.Text) < MinSearchLength {
			out.Text = ""
		}
	} else if utf8.RuneCountInString(out.Text) < MinSearchLength {
		v.AddParam("q", "must be 2 to 100 letters, or an amount such as >3000")
	}

	if err := v.Err(); err != nil {
		return models.SearchQuery{}, err
	}

	return out, nil
}

// SearchResults is the body of GET /api/v1/search. Each list is empty
// when nothing matches.
type SearchResults struct {
	// Merchants and Items are merchant and item names as printed: filter
	// GET /api/v1/expenses by merchant= or GET /api/v1/items by q= with
	// them.
	Merchants  []SearchName     `json:"merchants"`
	Items      []SearchName     `json:"items"`
	Categories []SearchCategory `json:"categories"`
	Groups     []SearchGroup    `json:"groups"`
	// Expenses are receipts of the amount searched for, newest first;
	// empty without an amount.
	Expenses []SearchExpense `json:"expenses"`
	// Price is the amount as read; absent without one.
	Price *SearchPrice `json:"price,omitempty"`
}

// SearchExpense is a receipt of the amount searched for.
type SearchExpense struct {
	ID       string    `json:"id" format:"uuid"`
	Merchant string    `json:"merchant" example:"MAXI DOO"`
	IssuedAt time.Time `json:"issued_at" format:"date-time"`
	// Total is in minor units of Currency.
	Total    int64  `json:"total" example:"345000"`
	Currency string `json:"currency" example:"RSD"`
}

// SearchPrice is the amount searched for as the server read it. Min and
// Max are in minor units of Currency (the currency asked for, or RSD
// without an exchange rate for it), absent when open; exclusive for > and
// <. Exact is =. MinTotal and MaxTotal are the same bounds in para,
// inclusive, to filter GET /api/v1/expenses and /items by.
type SearchPrice struct {
	Currency     string `json:"currency" example:"RSD"`
	Min          *int64 `json:"min,omitempty" example:"300000"`
	Max          *int64 `json:"max,omitempty"`
	MinExclusive bool   `json:"min_exclusive,omitempty"`
	MaxExclusive bool   `json:"max_exclusive,omitempty"`
	Exact        bool   `json:"exact,omitempty"`
	MinTotal     *int64 `json:"min_total,omitempty" example:"300001"`
	MaxTotal     *int64 `json:"max_total,omitempty"`
}

// SearchName is a merchant (Count expenses) or an item name (Count items),
// with when it was last bought.
type SearchName struct {
	Name   string    `json:"name" example:"MAXI DOO"`
	Count  int       `json:"count" example:"12"`
	LastAt time.Time `json:"last_at" format:"date-time"`
	// Logo is a merchant's shop logo, when it has one.
	Logo *ShopLogo `json:"logo,omitempty"`
}

// SearchCategory is a category and the group it is counted in.
type SearchCategory struct {
	ID        string `json:"id" format:"uuid"`
	Name      string `json:"name" example:"Čokolade"`
	GroupID   string `json:"group_id" format:"uuid"`
	GroupName string `json:"group_name" example:"Namirnice"`
}

// SearchGroup is a category group.
type SearchGroup struct {
	ID   string `json:"id" format:"uuid"`
	Name string `json:"name" example:"Namirnice"`
}

// FromSearchResults converts what a search found.
func FromSearchResults(r models.SearchResults) SearchResults {
	names := func(list []models.SearchName) []SearchName {
		out := make([]SearchName, len(list))
		for i, n := range list {
			out[i] = SearchName{Name: n.Name, Count: n.Count, LastAt: n.LastAt.UTC(), Logo: FromShopLogo(n.Logo)}
		}

		return out
	}

	out := SearchResults{
		Merchants:  names(r.Merchants),
		Items:      names(r.Items),
		Categories: make([]SearchCategory, len(r.Categories)),
		Groups:     make([]SearchGroup, len(r.Groups)),
		Expenses:   make([]SearchExpense, len(r.Expenses)),
	}

	for i, e := range r.Expenses {
		out.Expenses[i] = SearchExpense{ID: dto.FormatID(e.ID), Merchant: e.Merchant, IssuedAt: e.IssuedAt.UTC(), Total: e.Total, Currency: e.Currency}
	}

	if p := r.Price; p != nil {
		out.Price = &SearchPrice{
			Currency: p.Currency, Min: p.Min, Max: p.Max, MinExclusive: p.MinExclusive, MaxExclusive: p.MaxExclusive,
			Exact: p.Exact, MinTotal: p.MinTotal, MaxTotal: p.MaxTotal,
		}
	}

	for i, c := range r.Categories {
		out.Categories[i] = SearchCategory{ID: dto.FormatID(c.ID), Name: c.Name, GroupID: dto.FormatID(c.GroupID), GroupName: c.GroupName}
	}

	for i, g := range r.Groups {
		out.Groups[i] = SearchGroup{ID: dto.FormatID(g.ID), Name: g.Name}
	}

	return out
}
