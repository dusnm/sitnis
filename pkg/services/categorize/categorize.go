// Package categorize sets expense items' categories automatically: from
// the household's own earlier choices for the product, and from the
// retail chains' published price lists. An item's barcode, failing that
// its normalized name, and failing that the names most similar to it
// ("nivea men deo ultimate" ~ "nivea men deo sprej b w ultimate") give a
// category: the household's learned one, or a taxonomy code, which lands
// in the household's category with that code.
//
// Only items nobody categorized, or that were categorized automatically
// before, are touched: a user's choice (models.CategoryByUser) always
// stands. A member's choices on receipt items are what it learns from
// (Learn).
package categorize

import (
	"context"
	"log/slog"
	"time"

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

// Choices keeps members' choices and tells the categories learned from
// them, by barcode and normalized name, exactly or by the most similar
// names; *repositories/choices.Repository implements it.
type Choices interface {
	Record(ctx context.Context, itemID pgtype.UUID, nameKey string) error
	Forget(ctx context.Context, itemID pgtype.UUID) error
	Learned(ctx context.Context, householdID pgtype.UUID, gtins, nameKeys []string) (byGTIN, byName map[string]pgtype.UUID, err error)
	LearnedSimilar(ctx context.Context, householdID pgtype.UUID, nameKeys []string) (map[string]pgtype.UUID, error)
}

// Categories maps an owner's government category codes to their
// categories; *repositories/categories.Repository implements it.
type Categories interface {
	ByCode(ctx context.Context, householdID pgtype.UUID) (map[int]pgtype.UUID, error)
}

// Items lists and updates stored items for Sweep;
// *repositories/expenses.Repository implements it.
type Items interface {
	ItemsToCategorize(ctx context.Context, householdID, afterID pgtype.UUID, limit int) ([]models.ShopItem, error)
	SetAutoCategories(ctx context.Context, items []models.Item) error
}

// Shops tells a seller's specialist trade as a taxonomy code (0: none);
// *shops.Resolver implements it.
type Shops interface {
	CodeFor(ctx context.Context, shop models.Shop) (int, error)
}

// sweepPage is how many items Sweep reads at a time.
const sweepPage = 1000

// relearnTimeout bounds the household sweep after a choice.
const relearnTimeout = 2 * time.Minute

// Classifier categorizes items.
type Classifier struct {
	products   Products
	choices    Choices
	categories Categories
	items      Items
	shops      Shops
	// background runs the household sweep after a choice; tests make it
	// synchronous.
	background func(func())
	// Logger reports failures of that sweep; slog.Default() when nil.
	Logger *slog.Logger
}

// New creates a classifier. choices may be nil (nothing learned); items
// is only needed for Sweep and Learn; shops may be nil (no shop step).
func New(products Products, choices Choices, categories Categories, items Items, shops Shops) *Classifier {
	return &Classifier{
		products: products, choices: choices, categories: categories, items: items, shops: shops,
		background: func(f func()) { go f() },
	}
}

// match is where an item's category comes from: a learned category, or
// a taxonomy code with its source.
type match struct {
	category pgtype.UUID
	code     int
	source   models.CategorySource
}

func (m match) found() bool { return m.category.Valid || m.code != 0 }

// Apply returns the household's items with categories set automatically
// where it can, in this order: what the household learned for the
// barcode or the exact name (CategoryByLearning), the price lists by
// barcode or exact name, what it learned for similar names, the price
// lists by similar names (CategoryByPriceList); failing those, the
// shop's registered activity when it is a specialist shop
// (CategoryByShop). shop is the expense's seller, zero for an expense
// entered by hand. Items the user categorized are returned unchanged, as
// are items nothing knows (a learned category nothing backs any more is
// cleared), or whose category the household has no category for. The
// input slice isn't modified.
func (c *Classifier) Apply(ctx context.Context, householdID pgtype.UUID, items []models.Item, shop models.Shop) ([]models.Item, error) {
	out := make([]models.Item, len(items))
	copy(out, items)

	matches, err := c.matches(ctx, householdID, out)
	if err != nil {
		return nil, err
	}

	// The shop's trade, for what nothing else knows.
	if c.shops != nil && shop.TaxID != "" {
		need := false
		for i, it := range out {
			need = need || (it.Automatic() && !matches[i].found())
		}

		if need {
			code, err := c.shops.CodeFor(ctx, shop)
			if err != nil {
				return nil, err
			}

			for i, it := range out {
				if code != 0 && it.Automatic() && !matches[i].found() {
					matches[i] = match{code: code, source: models.CategoryByShop}
				}
			}
		}
	}

	var categories map[int]pgtype.UUID
	for i, m := range matches {
		switch {
		case m.category.Valid:
			out[i].CategoryID, out[i].CategorySource = m.category, m.source
		case m.code != 0:
			if categories == nil {
				if categories, err = c.categories.ByCode(ctx, householdID); err != nil {
					return nil, err
				}
			}

			if id, ok := categories[m.code]; ok {
				out[i].CategoryID, out[i].CategorySource = id, m.source
			}
		case out[i].CategorySource == models.CategoryByLearning:
			// Learned once, but the choices changed and nothing else knows it.
			out[i].CategoryID, out[i].CategorySource = pgtype.UUID{}, ""
		}
	}

	return out, nil
}

// matches finds each automatic item's category or code (none where
// nothing knows it), short of the shop step.
func (c *Classifier) matches(ctx context.Context, householdID pgtype.UUID, items []models.Item) ([]match, error) {
	out := make([]match, len(items))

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
		return out, nil
	}

	open := func(i int) bool { return items[i].Automatic() && !out[i].found() }

	// What the household learned, by barcode, then exact name.
	if c.choices != nil {
		byGTIN, byName, err := c.choices.Learned(ctx, householdID, gtins, names)
		if err != nil {
			return nil, err
		}

		for i, it := range items {
			if !open(i) {
				continue
			}

			if id, ok := byGTIN[it.GTIN]; ok && it.GTIN != "" {
				out[i] = match{category: id, source: models.CategoryByLearning}
			} else if id, ok := byName[keys[i]]; ok && keys[i] != "" {
				out[i] = match{category: id, source: models.CategoryByLearning}
			}
		}
	}

	// The price lists, by barcode, then exact name.
	byGTIN, byName, err := c.products.Codes(ctx, gtins, names)
	if err != nil {
		return nil, err
	}

	for i, it := range items {
		if !open(i) {
			continue
		}

		if code, ok := byGTIN[it.GTIN]; ok && it.GTIN != "" {
			out[i] = match{code: code, source: models.CategoryByPriceList}
		} else if code, ok := byName[keys[i]]; ok {
			out[i] = match{code: code, source: models.CategoryByPriceList}
		}
	}

	unmatched := func() []string {
		var list []string
		seen := map[string]bool{}
		for i := range items {
			if open(i) && keys[i] != "" && !seen[keys[i]] {
				seen[keys[i]] = true
				list = append(list, keys[i])
			}
		}

		return list
	}

	// What the household learned for similar names.
	if rest := unmatched(); c.choices != nil && len(rest) > 0 {
		similar, err := c.choices.LearnedSimilar(ctx, householdID, rest)
		if err != nil {
			return nil, err
		}

		for i := range items {
			if id, ok := similar[keys[i]]; ok && open(i) {
				out[i] = match{category: id, source: models.CategoryByLearning}
			}
		}
	}

	// The price lists, by similar names.
	if rest := unmatched(); len(rest) > 0 {
		similar, err := c.products.SimilarCodes(ctx, rest)
		if err != nil {
			return nil, err
		}

		for i := range items {
			if code := similar[keys[i]]; code != 0 && open(i) {
				out[i] = match{code: code, source: models.CategoryByPriceList}
			}
		}
	}

	return out, nil
}

// Learn takes in a member's choice on a receipt item (its category set
// by them, or cleared), then recategorizes the household's automatic
// items in the background, as what it learned may have changed.
func (c *Classifier) Learn(ctx context.Context, householdID pgtype.UUID, item models.Item) error {
	if c.choices == nil {
		return nil
	}

	var err error
	if key := item.NormalizedName().Key; item.CategoryID.Valid && key != "" {
		err = c.choices.Record(ctx, item.ID, key)
	} else {
		err = c.choices.Forget(ctx, item.ID)
	}

	if err != nil {
		return err
	}

	log := c.Logger
	if log == nil {
		log = slog.Default()
	}

	c.background(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), relearnTimeout)
		defer cancel()

		if n, err := c.SweepHousehold(ctx, householdID); err != nil {
			log.ErrorContext(ctx, "recategorizing after a choice", "household", householdID.String(), "error", err)
		} else if n > 0 {
			log.InfoContext(ctx, "recategorized after a choice", "household", householdID.String(), "items", n)
		}
	})

	return nil
}

// Sweep categorizes stored items that automatic categorization may set,
// for every household, e.g. after new price lists or a new business
// register were imported. It returns how many items it changed.
func (c *Classifier) Sweep(ctx context.Context) (int, error) {
	return c.sweep(ctx, pgtype.UUID{})
}

// SweepHousehold is Sweep for one household's items.
func (c *Classifier) SweepHousehold(ctx context.Context, householdID pgtype.UUID) (int, error) {
	return c.sweep(ctx, householdID)
}

func (c *Classifier) sweep(ctx context.Context, householdID pgtype.UUID) (int, error) {
	changed := 0

	type group struct {
		household pgtype.UUID
		shop      models.Shop
	}

	var after pgtype.UUID
	for {
		page, err := c.items.ItemsToCategorize(ctx, householdID, after, sweepPage)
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
