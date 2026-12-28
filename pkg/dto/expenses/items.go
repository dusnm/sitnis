package expenses

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// Item list limits for GET /api/v1/items.
const (
	DefaultItemLimit = 20
	MaxItemLimit     = 500
)

var (
	itemSorts   = []string{string(models.ItemsNewest), string(models.ItemsOldest), string(models.ItemsTotalDesc), string(models.ItemsTotalAsc)}
	itemSources = []string{string(models.CategoryByUser), string(models.CategoryByLearning), string(models.CategoryByPriceList), string(models.CategoryByShop)}
)

// ParseItemQuery reads GET /api/v1/items' filters and sort (limit and
// offset are sienna.ParsePage's): category_id (repeatable),
// uncategorized, category_source (repeatable), min_total and max_total
// (para), from and to (RFC 3339), q, merchant, tax_id, expense_id,
// owner_id, currency, bookmarked and sort.
func ParseItemQuery(q url.Values) (models.ItemFilter, error) {
	var v sienna.ValidationError
	f := models.ItemFilter{Sort: models.ItemsNewest}

	for _, s := range q["category_id"] {
		id, err := dto.ParseID(s)
		if err != nil || !id.Valid {
			v.AddParam("category_id", "must be a UUID")
			continue
		}

		f.CategoryIDs = append(f.CategoryIDs, id)
	}

	for _, s := range q["category_group_id"] {
		id, err := dto.ParseID(s)
		if err != nil || !id.Valid {
			v.AddParam("category_group_id", "must be a UUID")
			continue
		}

		f.GroupIDs = append(f.GroupIDs, id)
	}

	if s := q.Get("uncategorized"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			v.AddParam("uncategorized", "must be true or false")
		}

		f.Uncategorized = b
	}

	if s := q.Get("bookmarked"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			v.AddParam("bookmarked", "must be true or false")
		}

		f.Bookmarked = b
	}

	switch s := q.Get("outside"); s {
	case "", models.ItemsCounted, models.ItemsOutside:
		f.Outside = s
	default:
		v.AddParam("outside", "must be counted or outside")
	}

	for _, s := range q["category_source"] {
		if !slices.Contains(itemSources, s) {
			v.AddParam("category_source", "must be one of "+strings.Join(itemSources, ", "))
			continue
		}

		f.Sources = append(f.Sources, models.CategorySource(s))
	}

	amount := func(name string) *models.Amount {
		s := q.Get(name)
		if s == "" {
			return nil
		}

		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			v.AddParam(name, "must be a whole number of para")
			return nil
		}

		a := models.Amount(n)

		return &a
	}

	f.MinTotal, f.MaxTotal = amount("min_total"), amount("max_total")
	if f.MinTotal != nil && f.MaxTotal != nil && *f.MinTotal > *f.MaxTotal {
		v.AddParam("max_total", "must not be below min_total")
	}

	for _, p := range []struct {
		name string
		dst  *time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		if s := q.Get(p.name); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				v.AddParam(p.name, "must be an RFC 3339 timestamp")
				continue
			}

			*p.dst = t
		}
	}

	if !f.From.IsZero() && !f.To.IsZero() && !f.To.After(f.From) {
		v.AddParam("to", "must be after from")
	}

	f.Query = strings.TrimSpace(q.Get("q"))
	f.Merchant = strings.TrimSpace(q.Get("merchant"))
	f.TaxID = strings.TrimSpace(q.Get("tax_id"))

	if s := q.Get("expense_id"); s != "" {
		id, err := dto.ParseID(s)
		if err != nil || !id.Valid {
			v.AddParam("expense_id", "must be a UUID")
		}

		f.ExpenseID = id
	}

	if s := q.Get("owner_id"); s != "" {
		id, err := dto.ParseID(s)
		if err != nil || !id.Valid {
			v.AddParam("owner_id", "must be a UUID")
		}

		f.OwnerID = id
	}

	if s := q.Get("currency"); s != "" {
		if !isCurrencyCode(s) {
			v.AddParam("currency", "must be a 3-letter ISO 4217 code")
		}

		f.Currency = strings.ToUpper(s)
	}

	if s := q.Get("sort"); s != "" {
		if !slices.Contains(itemSorts, s) {
			v.AddParam("sort", "must be one of "+strings.Join(itemSorts, ", "))
		}

		f.Sort = models.ItemSort(s)
	}

	return f, v.Err()
}

// ItemDetails is an expense item in the item routes' responses, with what
// its expense says about it. In lists, an expense without items is one
// MissingItems line: its whole total, no ID, name or category, and the
// expense's group.
type ItemDetails struct {
	ID        string `json:"id,omitempty"`
	ExpenseID string `json:"expense_id"`
	// OwnerID is the household member whose expense it is, AddedBy who
	// entered it (absent once they deleted their account).
	OwnerID string `json:"owner_id"`
	AddedBy string `json:"added_by,omitempty" format:"uuid"`
	Name    string `json:"name"`
	// QuantityMilli is in thousandths (1.5 kg = 1500).
	QuantityMilli int64 `json:"quantity_milli"`
	// Total is the line total in minor units of Currency; negative for
	// discounts.
	Total int64 `json:"total"`
	// OutsideQuantityMilli and OutsideTotal are how much of the line
	// people outside the household had (as in ExpenseItem); for an
	// expense without items, OutsideTotal is what they had of it. Only
	// Total - OutsideTotal counts as spending. Absent when none.
	OutsideQuantityMilli int64  `json:"outside_quantity_milli,omitempty"`
	OutsideTotal         int64  `json:"outside_total,omitempty"`
	Currency             string `json:"currency"`
	// CategoryID, CategoryName and CategorySource as in ExpenseItem.
	CategoryID     string `json:"category_id,omitempty"`
	CategoryName   string `json:"category_name,omitempty"`
	CategorySource string `json:"category_source,omitempty" enums:"user,learned,price_list,shop"`
	GTIN           string `json:"gtin,omitempty"`
	// IssuedAt is the expense's time.
	IssuedAt      string   `json:"issued_at"`
	InvoiceNumber string   `json:"invoice_number,omitempty"`
	Merchant      Merchant `json:"merchant"`
	// MissingItems marks the line of an expense without items.
	MissingItems bool `json:"missing_items,omitempty"`
	// CategoryGroupID and CategoryGroupName are that expense's group;
	// absent without one.
	CategoryGroupID   string `json:"category_group_id,omitempty" format:"uuid"`
	CategoryGroupName string `json:"category_group_name,omitempty"`
	// Portion, in a list filtered by owner_id, is that member's part of
	// the line: all of it, or in proportion to their part of a split
	// bill. Absent otherwise.
	Portion *int64 `json:"portion,omitempty"`
} //	@name	ItemDetails

// Merchant is who an expense was paid to; an expense entered by hand has a
// name only.
type Merchant struct {
	Name string `json:"name"`
	// TaxID is the seller's PIB.
	TaxID    string `json:"tax_id,omitempty" example:"106888660"`
	Location string `json:"location,omitempty"`
} //	@name	Merchant

// FromListedItem converts a listed item for an API response.
func FromListedItem(it models.ListedItem) ItemDetails {
	out := fromListedItem(it)
	if it.Portion != nil {
		p := int64(*it.Portion)
		out.Portion = &p
	}

	return out
}

func fromListedItem(it models.ListedItem) ItemDetails {
	if it.Missing {
		return ItemDetails{
			ExpenseID:         dto.FormatID(it.ExpenseID),
			OwnerID:           dto.FormatID(it.OwnerID),
			AddedBy:           dto.FormatID(it.AddedBy),
			Total:             int64(it.Total),
			OutsideTotal:      int64(it.OutsideTotal),
			Currency:          it.Currency,
			IssuedAt:          it.IssuedAt.UTC().Format(time.RFC3339),
			InvoiceNumber:     it.InvoiceNumber,
			Merchant:          Merchant{Name: it.Merchant.Name, TaxID: it.Merchant.TaxID, Location: it.Merchant.Location},
			MissingItems:      true,
			CategoryGroupID:   dto.FormatID(it.GroupID),
			CategoryGroupName: it.GroupName,
		}
	}

	return ItemDetails{
		ID:            dto.FormatID(it.ID),
		ExpenseID:     dto.FormatID(it.ExpenseID),
		OwnerID:       dto.FormatID(it.OwnerID),
		AddedBy:       dto.FormatID(it.AddedBy),
		Name:          it.Name,
		QuantityMilli: int64(it.Quantity),
		Total:         int64(it.Total),
		Currency:      it.Currency,

		OutsideQuantityMilli: int64(it.OutsideQuantity),
		OutsideTotal:         int64(it.OutsideTotal),
		CategoryID:           dto.FormatID(it.CategoryID),
		CategoryName:         it.CategoryName,
		CategorySource:       string(it.CategorySource),
		GTIN:                 it.GTIN,
		IssuedAt:             it.IssuedAt.UTC().Format(time.RFC3339),
		InvoiceNumber:        it.InvoiceNumber,
		Merchant:             Merchant{Name: it.Merchant.Name, TaxID: it.Merchant.TaxID, Location: it.Merchant.Location},
	}
}

// FromListedItems converts listed items for an API response.
func FromListedItems(list []models.ListedItem) []ItemDetails {
	out := make([]ItemDetails, 0, len(list))
	for _, it := range list {
		out = append(out, FromListedItem(it))
	}

	return out
}

// Purchase is one purchase in a price history: a receipt's lines of the
// product, added up; ItemID is the first of them.
type Purchase struct {
	ItemID    string   `json:"item_id" format:"uuid"`
	ExpenseID string   `json:"expense_id" format:"uuid"`
	OwnerID   string   `json:"owner_id" format:"uuid"`
	IssuedAt  string   `json:"issued_at"`
	Currency  string   `json:"currency"`
	Merchant  Merchant `json:"merchant"`
	// QuantityMilli is in thousandths (1.5 kg = 1500).
	QuantityMilli int64 `json:"quantity_milli"`
	Total         int64 `json:"total"`
	// UnitPrice is Total over the quantity, in minor units.
	UnitPrice int64 `json:"unit_price"`
	// PreviousUnitPrice is that of the purchase before it in the same
	// currency; absent for the first.
	PreviousUnitPrice *int64 `json:"previous_unit_price,omitempty"`
} //	@name	Purchase

// PriceHistory is what the household paid for an item's product.
type PriceHistory struct {
	Item ItemDetails `json:"item"`
	// ByBarcode: purchases were matched by barcode too, in any shop.
	ByBarcode bool `json:"by_barcode"`
	// Purchases are the newest first.
	Purchases []Purchase `json:"purchases"`
} //	@name	PriceHistory

// FromPriceHistory converts a price history for an API response.
func FromPriceHistory(h models.PriceHistory) PriceHistory {
	out := PriceHistory{Item: FromListedItem(h.Item), ByBarcode: h.ByBarcode, Purchases: make([]Purchase, 0, len(h.Purchases))}
	for _, p := range h.Purchases {
		var prev *int64
		if p.Previous != nil {
			v := int64(*p.Previous)
			prev = &v
		}

		out.Purchases = append(out.Purchases, Purchase{
			ItemID:            dto.FormatID(p.ItemID),
			ExpenseID:         dto.FormatID(p.ExpenseID),
			OwnerID:           dto.FormatID(p.OwnerID),
			IssuedAt:          p.IssuedAt.UTC().Format(time.RFC3339),
			Currency:          p.Currency,
			Merchant:          Merchant{Name: p.Merchant.Name, TaxID: p.Merchant.TaxID, Location: p.Merchant.Location},
			QuantityMilli:     int64(p.Quantity),
			Total:             int64(p.Total),
			UnitPrice:         int64(p.UnitPrice),
			PreviousUnitPrice: prev,
		})
	}

	return out
}
