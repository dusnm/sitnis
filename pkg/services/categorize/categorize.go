// Package categorize sets expense items' categories automatically from
// the retail chains' published price lists: an item's barcode, failing
// that its normalized name, and failing that the names most similar to it
// ("nivea men deo ultimate" ~ "nivea men deo sprej b w ultimate") give a
// taxonomy code, which lands in the owner's category with that code.
//
// Only items nobody categorized, or that were categorized automatically
// before, are touched: a user's choice (models.CategoryByUser) always
// stands.
package categorize

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// Products looks up government categories by barcode and normalized
// name, exactly or by the most similar names;
// *repositories/products.Repository implements it.
type Products interface {
	Codes(ctx context.Context, gtins, nameKeys []string) (byGTIN, byName map[string]int, err error)
	SimilarCodes(ctx context.Context, nameKeys []string) (map[string]int, error)
}

// Categories maps an owner's government category codes to their
// categories; *repositories/categories.Repository implements it.
type Categories interface {
	ByCode(ctx context.Context, householdID pgtype.UUID) (map[int]pgtype.UUID, error)
}

// Items lists and updates stored items for Sweep;
// *repositories/expenses.Repository implements it.
type Items interface {
	ItemsToCategorize(ctx context.Context, afterID pgtype.UUID, limit int) ([]models.ShopItem, error)
	SetAutoCategories(ctx context.Context, items []models.Item) error
}

// Shops tells a seller's specialist trade as a taxonomy code (0: none);
// *shops.Resolver implements it.
type Shops interface {
	CodeFor(ctx context.Context, shop models.Shop) (int, error)
}

// sweepPage is how many items Sweep reads at a time.
const sweepPage = 1000

// Classifier categorizes items.
type Classifier struct {
	products   Products
	categories Categories
	items      Items
	shops      Shops
}

// New creates a classifier. items is only needed for Sweep; shops may
// be nil (no shop step).
func New(products Products, categories Categories, items Items, shops Shops) *Classifier {
	return &Classifier{products: products, categories: categories, items: items, shops: shops}
}

// Apply returns the owner's items with categories set automatically where
// it can: from the price lists by barcode first, then by exact name, then
// by similar names; failing those, from the shop's registered activity
// when it is a specialist shop (CategoryByShop). shop is the expense's
// seller, zero for an expense entered by hand. Items the user categorized
// are returned unchanged, as are items nothing knows, or whose category
// the owner has no category for. The input slice isn't modified.
func (c *Classifier) Apply(ctx context.Context, householdID pgtype.UUID, items []models.Item, shop models.Shop) ([]models.Item, error) {
	out := make([]models.Item, len(items))
	copy(out, items)

	codes, err := c.productCodes(ctx, out)
	if err != nil {
		return nil, err
	}

	sources := make([]models.CategorySource, len(out))
	for i := range codes {
		if codes[i] != 0 {
			sources[i] = models.CategoryByPriceList
		}
	}

	// The shop's trade, for what no price list knows.
	if c.shops != nil && shop.TaxID != "" {
		need := false
		for i, it := range out {
			need = need || (it.Automatic() && codes[i] == 0)
		}

		if need {
			code, err := c.shops.CodeFor(ctx, shop)
			if err != nil {
				return nil, err
			}

			for i, it := range out {
				if code != 0 && it.Automatic() && codes[i] == 0 {
					codes[i], sources[i] = code, models.CategoryByShop
				}
			}
		}
	}

	var categories map[int]pgtype.UUID
	for i := range out {
		if codes[i] == 0 {
			continue
		}

		if categories == nil {
			if categories, err = c.categories.ByCode(ctx, householdID); err != nil {
				return nil, err
			}
		}

		if id, ok := categories[codes[i]]; ok {
			out[i].CategoryID, out[i].CategorySource = id, sources[i]
		}
	}

	return out, nil
}

// productCodes finds each automatic item's taxonomy code in the price
// lists (0 where none): barcode, exact name, then similar names.
func (c *Classifier) productCodes(ctx context.Context, items []models.Item) ([]int, error) {
	codes := make([]int, len(items))

	var gtins, names []string
	keys := make([]string, len(items))
	for i, it := range items {
		if !it.Automatic() {
			continue
		}

		if it.GTIN != "" {
			gtins = append(gtins, it.GTIN)
		}

		if keys[i] = it.NormalizedName().Key; keys[i] != "" {
			names = append(names, keys[i])
		}
	}

	if len(gtins) == 0 && len(names) == 0 {
		return codes, nil
	}

	byGTIN, byName, err := c.products.Codes(ctx, gtins, names)
	if err != nil {
		return nil, err
	}

	var unmatched []string
	seen := map[string]bool{}
	for i, it := range items {
		if !it.Automatic() {
			continue
		}

		if code, ok := byGTIN[it.GTIN]; ok && it.GTIN != "" {
			codes[i] = code
		} else if code, ok := byName[keys[i]]; ok {
			codes[i] = code
		} else if keys[i] != "" && !seen[keys[i]] {
			seen[keys[i]] = true
			unmatched = append(unmatched, keys[i])
		}
	}

	if len(unmatched) > 0 {
		similar, err := c.products.SimilarCodes(ctx, unmatched)
		if err != nil {
			return nil, err
		}

		for i, it := range items {
			if it.Automatic() && codes[i] == 0 {
				codes[i] = similar[keys[i]]
			}
		}
	}

	return codes, nil
}

// Sweep categorizes stored items that automatic categorization may set,
// for every user, e.g. after new price lists or a new business register
// were imported. It returns how many items it changed.
func (c *Classifier) Sweep(ctx context.Context) (int, error) {
	changed := 0

	type group struct {
		household pgtype.UUID
		shop      models.Shop
	}

	var after pgtype.UUID
	for {
		page, err := c.items.ItemsToCategorize(ctx, after, sweepPage)
		if err != nil {
			return changed, err
		}

		if len(page) == 0 {
			return changed, nil
		}

		after = page[len(page)-1].ID

		groups := map[group][]models.Item{}
		for _, it := range page {
			g := group{it.HouseholdID, it.Shop}
			groups[g] = append(groups[g], it.Item)
		}

		var updates []models.Item
		for g, items := range groups {
			done, err := c.Apply(ctx, g.household, items, g.shop)
			if err != nil {
				return changed, err
			}

			for i, it := range done {
				if it.CategoryID != items[i].CategoryID || it.CategorySource != items[i].CategorySource {
					updates = append(updates, it)
				}
			}
		}

		if err := c.items.SetAutoCategories(ctx, updates); err != nil {
			return changed, err
		}

		changed += len(updates)

		if len(page) < sweepPage {
			return changed, nil
		}
	}
}
