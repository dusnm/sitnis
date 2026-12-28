package models

import (
	"math/big"
	"strconv"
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
	// Outside is what people outside the household had of the bill and
	// paid back: not the household's spending, which is Own. With items,
	// the sum of their OutsideTotal; 0 when all of it is the household's.
	Outside Amount
	// Currency is an ISO 4217 code; fiscal receipts are always RSD.
	Currency string
	// TaxID is the seller's PIB.
	TaxID    string
	Merchant string
	Location string
	// URL is the receipt's verification link; items are fetched from it.
	URL   string
	Items []Item
	// InvoiceType is a fiscal receipt's type from its QR code (normal or
	// advance); nil for an expense entered by hand or imported before it
	// was stored.
	InvoiceType *VPInvoiceType
	// PaymentMethods are how a fiscal receipt was paid (PaymentCard, …),
	// as the portal reports it; nil until its details are fetched, for an
	// expense entered by hand, or when the portal names none.
	PaymentMethods []string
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
	// Plan is how the expense is paid over time; nil when it was paid
	// at once, when it was issued.
	Plan *Plan
	// Bookmark is the requesting member's bookmark on the expense; nil
	// when they haven't bookmarked it. Each member's are their own.
	Bookmark *Bookmark
	// Logo is the logo of the shop: a subscription charge's
	// subscription's icon, or for a seller whose price list is in the
	// open data catalog its logo; nil otherwise.
	Logo *ShopLogo
	// SubscriptionID is the subscription this expense is a charge of;
	// invalid for any other expense, and once it is deleted.
	SubscriptionID pgtype.UUID
}

// Plan is an expense paid over time, in installments that add up to its
// total; see package plan. Its spending counts when each installment
// falls due, the fee included.
type Plan struct {
	// Method is plan.MethodCard, MethodCheques, MethodDeferred or
	// MethodOther.
	Method string
	// Fee is what the plan costs on top of the total, in minor units of
	// the expense's currency; spread over the installments equally.
	Fee Amount
	// Bank is a free-text label, e.g. "Intesa"; "" for none.
	Bank string
	// Installments are in date order, numbered from 1.
	Installments []Installment
	// OverChequeLimit reports that a cheque is above plan.ChequeLimit;
	// set when read.
	OverChequeLimit bool
}

// Installment is one part of a plan.
type Installment struct {
	// N numbers the installments from 1, in date order.
	N int
	// DueOn is the day it falls due, as midnight UTC (a date in Belgrade).
	DueOn time.Time
	// Weight is what was chosen: 1 for equal parts, minor units for an
	// amount the user typed. 0 when setting a plan means none was typed.
	Weight int64
	// Amount and Fee are its parts of the total and of the plan's fee.
	Amount Amount
	Fee    Amount
	// ChequeNumber is the cheque's number, when the user gave it.
	ChequeNumber string
	// Uncashed marks a cheque the user says is not cashed yet: it stays
	// open after its date.
	Uncashed bool
	// Paid reports that its date has passed (in Belgrade) and it isn't
	// Uncashed; set when read.
	Paid bool
}

// OutsideLine is how much of one of a bill's item lines people outside
// the household had (see Expense.Outside).
type OutsideLine struct {
	ItemID   pgtype.UUID
	Quantity Quantity
}

// Own is the household's part of the bill: Total less what people
// outside the household had (Outside). It is what counts as spending.
func (e Expense) Own() Amount { return e.Total - e.Outside }

// PaidCount is how many of the plan's installments are paid.
func (p Plan) PaidCount() int {
	n := 0
	for _, i := range p.Installments {
		if i.Paid {
			n++
		}
	}

	return n
}

// Remaining is what is left to pay of the plan: its open installments,
// fees included.
func (p Plan) Remaining() Amount {
	var sum Amount
	for _, i := range p.Installments {
		if !i.Paid {
			sum += i.Amount + i.Fee
		}
	}

	return sum
}

// Obligation is an open installment of one of a household's plans: due
// today or later, or a cheque not cashed yet.
type Obligation struct {
	ExpenseID pgtype.UUID
	OwnerID   pgtype.UUID
	Merchant  string
	Currency  string
	Method    string
	Bank      string
	// N of Count is which installment it is.
	N, Count     int
	DueOn        time.Time
	ChequeNumber string
	Uncashed     bool
	// Amount and Fee are the installment's, or in a list for one member
	// their part of them (see plan.Scale).
	Amount, Fee Amount
	// LastDueOn is when the plan's last installment falls due.
	LastDueOn time.Time
}

// ObligationSum is what is left to pay in one currency: in all, and of
// it, what falls due this month (Belgrade time), overdue cheques
// included.
type ObligationSum struct {
	Currency  string
	Remaining Amount
	ThisMonth Amount
	// SubscriptionsMonthly is what the active subscriptions cost a month;
	// their charges this month are in ThisMonth, not in Remaining, which
	// they have no end of.
	SubscriptionsMonthly Amount
}

// Split is a bill divided among household members. Each member's part
// counts as their spending; the owner's is what the others' parts leave
// of the total, so it changes when a member leaves.
type Split struct {
	// Mode is split.ModeEqual, ModePercent, ModeAmounts or ModeItems
	// (by item lines, see Item.Split).
	Mode  string
	Parts []SplitPart
}

// Kinds of ShopLogo.
const (
	// LogoShop is a price list shop's logo; ID is its catalog
	// organization.
	LogoShop = "shop"
	// LogoSubscription is a subscription's icon; ID is the subscription.
	LogoSubscription = "subscription"
)

// ShopLogo is the picture shown for an expense's shop: where it is and
// the version stored.
type ShopLogo struct {
	Kind    string
	ID      string
	Version string
}

// ShopLogoVersion is a price list shop logo's version as clients see it.
func ShopLogoVersion(n int) string { return strconv.Itoa(n) }

// SubscriptionIconVersion is a subscription icon's version as clients see
// it: when it was fetched.
func SubscriptionIconVersion(fetched time.Time) string {
	return strconv.FormatInt(fetched.UnixMilli(), 36)
}

// Bookmark marks an expense for one member to find again.
type Bookmark struct {
	CreatedAt time.Time
}

// ItemSplit is who had an item line of a bill split by items: Parts'
// UserID and Weight (1 for one member, 1 each shared equally, or pieces
// in thousandths that add up to the household's quantity of the line).
type ItemSplit struct {
	ItemID pgtype.UUID
	Parts  []SplitPart
}

// SplitPart is one member's part of a split bill, or of an item line of
// one split by items.
type SplitPart struct {
	UserID pgtype.UUID
	// Weight is what was chosen: 1 for an equal split, basis points for
	// percentages, minor units for amounts. For a bill split by items, a
	// member's is their part of it (as Amount, when it was set); for a
	// line, see ItemSplit.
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
	// OutsideQuantity is how much of the line people outside the
	// household had (see Expense.Outside), and OutsideTotal its part of
	// Total. The line keeps its category; only Total - OutsideTotal of
	// it is the household's spending.
	OutsideQuantity Quantity
	OutsideTotal    Amount
	// Split is who had the line of a bill split by items, in split order
	// (the owner first); empty otherwise. The owner's Amount is what the
	// others' leave of the household's part.
	Split []SplitPart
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
	// ViewerID is the member asking: Bookmarked keeps only their
	// bookmarked expenses.
	ViewerID   pgtype.UUID
	Bookmarked bool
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
	// Days are the sums per day (in Belgrade) of the rows' expenses, to
	// convert each at its day's list.
	Days []DaySum
	// In are the sums converted to other currencies, each row at the NBS
	// list of its expense's day; a currency is left out when a day had no
	// rate for it.
	In []ConvertedSum
}

// DaySum is a CurrencySum's part on one Day.
type DaySum struct {
	Day              time.Time
	Total            Amount
	Matched, Portion *Amount
}

// ConvertedSum is a CurrencySum converted to Currency.
type ConvertedSum struct {
	Currency         string
	Total            Amount
	Matched, Portion *Amount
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

// Purchase is one purchase of a product, for its price history: the
// product's lines on one of the household's receipts, added up, with the
// receipt's time, shop and currency. ItemID is the first of the lines.
type Purchase struct {
	ItemID, ExpenseID, OwnerID pgtype.UUID
	IssuedAt                   time.Time
	Currency                   string
	Merchant                   Merchant
	Quantity                   Quantity
	Total                      Amount
	// UnitPrice is Total over Quantity: per piece, or per kilogram or
	// litre of weighed goods.
	UnitPrice Amount
	// Previous is the unit price of the purchase before it in the same
	// currency; nil for the first.
	Previous *Amount
}

// PriceHistory is what a household paid for a product over time.
type PriceHistory struct {
	Item ListedItem
	// ByBarcode is whether purchases were matched by the item's barcode
	// (any shop) as well as its printed name.
	ByBarcode bool
	// Purchases are the newest first, at most MaxPurchases.
	Purchases []Purchase
}

// MaxPurchases is how many purchases a price history goes back.
const MaxPurchases = 200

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
	// ViewerID is the member asking: Bookmarked keeps only the items of
	// their bookmarked expenses, and Merchant matches their bookmarks'
	// notes.
	ViewerID   pgtype.UUID
	Bookmarked bool
	// Outside keeps, as ItemsCounted, the lines with a part that counts
	// as the household's spending, or as ItemsOutside those people
	// outside the household had some of (see Expense.Outside); "" all.
	Outside string
}

// Values of ItemFilter.Outside.
const (
	ItemsCounted = "counted"
	ItemsOutside = "outside"
)

// SearchResults is what a few typed letters find in a household: the
// merchants and item names they appear in, most used first, and the
// categories and groups named with them; with an amount, only receipts
// and items of that amount count. Letters match without regard to
// case or Serbian diacritics (c finds č and ć, dj finds đ).
type SearchResults struct {
	Merchants  []SearchName
	Items      []SearchName
	Categories []SearchCategory
	Groups     []SearchGroup
	// Expenses are the receipts an amount found, newest first; only for
	// a search with one.
	Expenses []SearchExpense
	// Price is how the amount was read and in which currency, for a
	// search with one.
	Price *SearchPrice
}

// SearchPrice is a search's amount as read: bounds in minor units of
// Currency (the one asked for, or dinars without a rate for it), and the
// same bounds in para, inclusive, for the expense and item lists'
// min_total and max_total.
type SearchPrice struct {
	Currency                   string
	Min, Max                   *int64
	MinExclusive, MaxExclusive bool
	Exact                      bool
	MinTotal, MaxTotal         *int64
}

// SearchName is a merchant or an item name as printed, with how many
// expenses (merchants) or items carry it and when it was last bought.
type SearchName struct {
	Name   string
	Count  int
	LastAt time.Time
	// Logo is a merchant's shop logo, when it has one.
	Logo *ShopLogo
}

// SearchCategory is a category with the group it is counted in.
type SearchCategory struct {
	ID        pgtype.UUID
	Name      string
	GroupID   pgtype.UUID
	GroupName string
}

// SearchGroup is a category group.
type SearchGroup struct {
	ID   pgtype.UUID
	Name string
}

// Price is the amount part of a search, in major units of the currency
// the amounts are shown in: a lower and an upper bound, either open
// (nil), each inclusive unless Exclusive. Exact is "=": any amount that
// rounds to Min in that currency.
type Price struct {
	Min, Max                   *big.Rat
	MinExclusive, MaxExclusive bool
	Exact                      bool
}

// AmountRange bounds amounts in one currency, in its minor units,
// inclusive; nil is open.
type AmountRange struct {
	Currency string
	Min, Max *int64
}

// ConvertedRange bounds amounts in Currency by their dinar value, each at
// the NBS list in effect on its receipt's day. Lo and Hi are in dinars,
// exact; open when nil, inclusive unless LoOpen or HiOpen.
type ConvertedRange struct {
	Currency       string
	Lo, Hi         *big.Rat
	LoOpen, HiOpen bool
}

// SearchFilter is what to search a household for: names containing
// Text (any name when empty), and with Priced, only receipts and items
// whose amount is in one of Amounts or Converted (none: nothing
// matches).
type SearchFilter struct {
	Text      string
	Priced    bool
	Amounts   []AmountRange
	Converted []ConvertedRange
}

// SearchExpense is a receipt found by its amount.
type SearchExpense struct {
	ID       pgtype.UUID
	Merchant string
	IssuedAt time.Time
	Total    int64
	Currency string
}

// SearchQuery is a search as typed: words, an amount, and the currency
// the amount is in (the one amounts are shown in; dinars when empty).
type SearchQuery struct {
	Text     string
	Price    *Price
	Currency string
}
