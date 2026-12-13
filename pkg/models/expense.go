package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/productname"
)

// DefaultCurrency is used when an expense does not name one.
const DefaultCurrency = "RSD"

// Expense is one purchase. Its fields follow a Serbian fiscal receipt;
// an expense entered by hand has no InvoiceNumber or URL.
type Expense struct {
	ID pgtype.UUID
	// OwnerID is the member whose expense it is: they added it, or another
	// member added it for them. It moves with them between households.
	OwnerID pgtype.UUID
	// AddedBy is who entered it; invalid once they delete their account.
	AddedBy pgtype.UUID
	// HouseholdID is the household that can see and change it: always
	// its owner's.
	HouseholdID pgtype.UUID
	// InvoiceNumber identifies a fiscal receipt (e.g.
	// Z8XCEWBB-Z8XCEWBB-91159), so it is imported once.
	InvoiceNumber string
	IssuedAt      time.Time
	// Total is in minor units of Currency; items use the same currency.
	Total Amount
	// Currency is an ISO 4217 code; fiscal receipts are always RSD.
	Currency string
	// TaxID is the seller's PIB.
	TaxID    string
	Merchant string
	Location string
	// URL is the receipt's verification link; items are fetched from it.
	URL   string
	Items []Item
	// GroupID is the category group of an expense without items (a lost
	// receipt, entered by its total): what statistics count it in.
	// Invalid when it has items or nobody chose a group.
	GroupID pgtype.UUID
	// Matched is the sum of the items that matched a list's item filters
	// (ExpenseFilter.Query, CategoryIDs, GroupIDs, Uncategorized); nil
	// when the list had none. An expense without items counts as one item
	// of its whole total, in its group.
	Matched *Amount
	// Split is how the bill is divided among household members; nil when
	// it isn't.
	Split *Split
	// Portion is one member's part of the bill, when a list was filtered
	// by member (ExpenseFilter.OwnerID); nil otherwise. It equals Total
	// for an expense that isn't split.
	Portion *Amount
}

// Split is a bill divided among household members. Each member's part
// counts as their spending; the owner's is what the others' parts leave
// of the total, so it changes when a member leaves.
type Split struct {
	// Mode is split.ModeEqual, ModePercent or ModeAmounts.
	Mode  string
	Parts []SplitPart
}

// SplitPart is one member's part of a split bill.
type SplitPart struct {
	UserID pgtype.UUID
	// Weight is what was chosen: 1 for an equal split, basis points for
	// percentages, minor units for amounts.
	Weight int64
	// Amount is the member's part of the total, in its currency. For the
	// owner it is what the others' parts leave.
	Amount Amount
}

// Item is one line of an expense. Categories are per item, so a mixed
// receipt (food and cleaning supplies) is split correctly.
type Item struct {
	ID        pgtype.UUID
	ExpenseID pgtype.UUID
	// OwnerID and HouseholdID are its expense's.
	OwnerID     pgtype.UUID
	HouseholdID pgtype.UUID
	// CategoryID is invalid for an uncategorized item.
	CategoryID pgtype.UUID
	// CategoryName is the category's name when read with the item;
	// never stored on the item (categories can be renamed).
	CategoryName string
	// Name is exactly as printed on the receipt or typed by the user.
	Name     string
	Quantity Quantity
	// Total is as printed; negative for discounts.
	Total Amount
	// GTIN is the product's barcode as 14 digits, when the receipt has
	// a valid one; see pricelists.NormalizeGTIN.
	GTIN string
	// CategorySource says who set CategoryID; "" until someone did.
	CategorySource CategorySource
}

// CategorySource says who set an item's category.
type CategorySource string

const (
	// CategoryByUser is a choice the user made, clearing included;
	// automatic categorization never overrides it.
	CategoryByUser CategorySource = "user"
	// CategoryByPriceList was set automatically from the retail price
	// lists; a later import may change it.
	CategoryByPriceList CategorySource = "price_list"
	// CategoryByShop was set automatically from the shop's registered
	// activity, for a product no price list knows; weaker than
	// CategoryByPriceList, which replaces it when it can.
	CategoryByShop CategorySource = "shop"
	// CategoryByLearning was set automatically from the household's
	// earlier choices for the same product; stronger than the price lists
	// (for exact matches), and changed again when the choices change.
	CategoryByLearning CategorySource = "learned"
)

// ShopItem is an item with the shop its expense is from (zero for an
// expense entered by hand).
type ShopItem struct {
	Item
	Shop Shop
}

// Shop is who issued a receipt, as it names itself.
type Shop struct {
	// TaxID is the seller's PIB.
	TaxID string
	Name  string
}

// Automatic reports whether automatic categorization may set the item's
// category: nobody has, or it was set automatically before.
func (i Item) Automatic() bool {
	switch i.CategorySource {
	case "", CategoryByLearning, CategoryByPriceList, CategoryByShop:
		return true
	}

	return false
}

// NormalizedName is the item's name normalized for categorization (see
// package productname). It is derived when needed and never stored or
// shown; Name is what users see.
func (i Item) NormalizedName() productname.Name {
	return productname.Normalize(i.Name)
}

// Category groups spending, e.g. "Hrana i piće".
type Category struct {
	ID pgtype.UUID
	// HouseholdID is the household whose members share it.
	HouseholdID pgtype.UUID
	Name        string
	// Code is the taxonomy category (1 to taxonomy.MaxCode) the category
	// stands for, or 0 for the user's own.
	Code int
	// Items is how many items are in it, when listed.
	Items int
	// GroupID is the group it is counted in for statistics.
	GroupID pgtype.UUID
}

// CategoryGroup groups a household's categories for statistics: spending
// is summed by group. It never affects automatic categorization.
type CategoryGroup struct {
	ID          pgtype.UUID
	HouseholdID pgtype.UUID
	Name        string
	// Code is the default group (1 to taxonomy.MaxGroup) it stands for, or
	// 0 for the household's own; taxonomy.Other (Ostalo) can't be deleted.
	Code int
}

// ExpenseFilter selects expenses; zero fields don't filter. From
// (inclusive) and To (exclusive) bound IssuedAt; Limit 0 means no limit,
// and Offset skips that many of the matching expenses. OwnerID, when
// valid, keeps one member's expenses.
type ExpenseFilter struct {
	From, To time.Time
	Limit    int
	Offset   int
	OwnerID  pgtype.UUID
	// Merchant matches the merchant's name, case-insensitively, anywhere
	// in it.
	Merchant string
	// MinTotal and MaxTotal bound the expense's total, inclusive.
	MinTotal, MaxTotal *Amount
	// Query, CategoryIDs, GroupIDs and Uncategorized are item filters, as
	// in ItemFilter: they keep expenses with at least one such item, an
	// expense without items standing as one.
	Query         string
	CategoryIDs   []pgtype.UUID
	GroupIDs      []pgtype.UUID
	Uncategorized bool
	// Sort orders by IssuedAt (newest by default) or by Total.
	Sort ItemSort
}

// Totals is how many of a list's rows match in all, and their sums by
// currency.
type Totals struct {
	Count int
	Sums  []CurrencySum
}

// CurrencySum is the sum of the matching rows in one currency. Matched,
// on expenses filtered by items, is the sum of their matching items.
type CurrencySum struct {
	Currency string
	Count    int
	Total    Amount
	Matched  *Amount
	// Portion, on a list filtered by member, is the sum of that member's
	// parts of the rows (see Expense.Portion); nil otherwise.
	Portion *Amount
}

// ItemFilters reports whether f filters by items.
func (f ExpenseFilter) ItemFilters() bool {
	return f.Query != "" || len(f.CategoryIDs) > 0 || len(f.GroupIDs) > 0 || f.Uncategorized
}

// Scope is who acts on a household's data: a user and their household.
// Every member may read and change all of it; new expenses are the user's
// unless they add them for another member.
type Scope struct {
	UserID      pgtype.UUID
	HouseholdID pgtype.UUID
}

// Merchant is who an expense was paid to, as its receipt names it; an
// expense entered by hand has only a Name.
type Merchant struct {
	Name string
	// TaxID is the seller's PIB.
	TaxID    string
	Location string
}

// ListedItem is an item with what its expense says about it. An expense
// without items is listed as one, Missing: its whole total, no name or
// category, its expense's group (GroupID, GroupName), and the expense's
// ID as its own.
type ListedItem struct {
	Item
	IssuedAt      time.Time
	Currency      string
	InvoiceNumber string
	Merchant      Merchant
	Missing       bool
	GroupID       pgtype.UUID
	GroupName     string
	// AddedBy is who entered its expense (see Expense.AddedBy).
	AddedBy pgtype.UUID
	// Portion, on a list filtered by member, is that member's part of the
	// line: all of it, or a share in proportion to their part of a split
	// bill. nil otherwise.
	Portion *Amount
}

// ItemSort orders listed items; ties are broken by item ID.
type ItemSort string

const (
	// ItemsNewest lists the latest expenses' items first (the default).
	ItemsNewest ItemSort = "newest"
	// ItemsOldest lists the earliest first.
	ItemsOldest ItemSort = "oldest"
	// ItemsTotalDesc lists the most expensive lines first.
	ItemsTotalDesc ItemSort = "total_desc"
	// ItemsTotalAsc lists the cheapest lines first.
	ItemsTotalAsc ItemSort = "total_asc"
)

// ItemFilter selects listed items; zero fields don't filter.
type ItemFilter struct {
	// CategoryIDs keeps items in any of these categories, GroupIDs those
	// in these groups' categories and expenses without items in these
	// groups, and Uncategorized items without a category and expenses
	// without items or a group; together, any of them.
	CategoryIDs   []pgtype.UUID
	GroupIDs      []pgtype.UUID
	Uncategorized bool
	// Sources keeps items whose category was set this way.
	Sources []CategorySource
	// MinTotal and MaxTotal bound the line total, inclusive.
	MinTotal, MaxTotal *Amount
	// From (inclusive) and To (exclusive) bound the expense's IssuedAt.
	From, To time.Time
	// Query and Merchant match the item's and the merchant's names,
	// case-insensitively, anywhere in them.
	Query, Merchant string
	TaxID           string
	Currency        string
	ExpenseID       pgtype.UUID
	// OwnerID keeps the items of one member's expenses.
	OwnerID pgtype.UUID
	Sort    ItemSort
}
