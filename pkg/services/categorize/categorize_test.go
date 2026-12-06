package categorize

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

type fakeProducts struct {
	byGTIN, byName, similar map[string]int
	err                     error
	calls                   int
	asked                   []string
}

func (f *fakeProducts) SimilarCodes(_ context.Context, names []string) (map[string]int, error) {
	f.asked = append(f.asked, names...)

	out := map[string]int{}
	for _, k := range names {
		if c, ok := f.similar[k]; ok {
			out[k] = c
		}
	}

	return out, nil
}

func (f *fakeProducts) Codes(_ context.Context, gtins, names []string) (map[string]int, map[string]int, error) {
	f.calls++
	if f.err != nil {
		return nil, nil, f.err
	}

	g, n := map[string]int{}, map[string]int{}
	for _, k := range gtins {
		if c, ok := f.byGTIN[k]; ok {
			g[k] = c
		}
	}

	for _, k := range names {
		if c, ok := f.byName[k]; ok {
			n[k] = c
		}
	}

	return g, n, nil
}

type fakeCategories map[int]pgtype.UUID

func (f fakeCategories) ByCode(context.Context, pgtype.UUID) (map[int]pgtype.UUID, error) {
	return f, nil
}

var (
	owner = models.NewID()
	dairy = models.NewID()
	drink = models.NewID()
	beer  = models.NewID()
	other = models.NewID()
)

func classifier(p *fakeProducts) *Classifier {
	return New(p, nil, fakeCategories{1: dairy, 2: drink, 24: beer}, nil, nil)
}

func TestApply(t *testing.T) {
	p := &fakeProducts{
		byGTIN: map[string]int{"08600498000012": 24},
		byName: map[string]int{"jogurt moja kravica": 1, "pivo jelen": 2, "hrana za pse": 25},
	}

	items := []models.Item{
		// Barcode beats name: the name says 2, the barcode 24.
		{Name: "PIVO JELEN 0,5L", GTIN: "08600498000012"},
		// No barcode: by name, size and case aside.
		{Name: "JOGURT MOJA KRAVICA 1L"},
		// An unknown barcode falls back to the name.
		{Name: "Pivo Jelen", GTIN: "08600000000000"},
		// The user's choice stands, cleared or not.
		{Name: "JOGURT MOJA KRAVICA", CategorySource: models.CategoryByUser},
		{Name: "JOGURT MOJA KRAVICA", CategoryID: other, CategorySource: models.CategoryByUser},
		// Set automatically before: may be updated.
		{Name: "JOGURT MOJA KRAVICA", CategoryID: other, CategorySource: models.CategoryByPriceList},
		// Code 25, but the owner deleted that category.
		{Name: "HRANA ZA PSE 10KG"},
		// Unknown product, and a name that normalizes to nothing.
		{Name: "KAFA TO GO"},
		{Name: "500G"},
	}

	got, err := classifier(p).Apply(t.Context(), owner, items, models.Shop{})
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		id     pgtype.UUID
		source models.CategorySource
	}{
		{beer, models.CategoryByPriceList},
		{dairy, models.CategoryByPriceList},
		{drink, models.CategoryByPriceList},
		{pgtype.UUID{}, models.CategoryByUser},
		{other, models.CategoryByUser},
		{dairy, models.CategoryByPriceList},
		{pgtype.UUID{}, ""},
		{pgtype.UUID{}, ""},
		{pgtype.UUID{}, ""},
	}

	for i, w := range want {
		if got[i].CategoryID != w.id || got[i].CategorySource != w.source {
			t.Errorf("item %d (%q): category %v %q, want %v %q", i, items[i].Name, got[i].CategoryID, got[i].CategorySource, w.id, w.source)
		}
	}

	// The input is left as it was.
	if items[1].CategoryID.Valid || items[1].CategorySource != "" {
		t.Fatalf("input changed: %+v", items[1])
	}
}

func TestApplyNothingToLookUp(t *testing.T) {
	p := &fakeProducts{}
	items := []models.Item{{Name: "X", CategorySource: models.CategoryByUser}, {Name: "1L"}}

	got, err := classifier(p).Apply(t.Context(), owner, items, models.Shop{})
	if err != nil || len(got) != 2 || p.calls != 0 {
		t.Fatalf("got %+v, %v, %d lookups", got, err, p.calls)
	}
}

func TestApplyError(t *testing.T) {
	boom := errors.New("down")
	if _, err := classifier(&fakeProducts{err: boom}).Apply(t.Context(), owner, []models.Item{{Name: "JOGURT"}}, models.Shop{}); !errors.Is(err, boom) {
		t.Fatalf("error %v", err)
	}
}

// fakeItems pages through stored items and records updates.
type fakeItems struct {
	stored  []models.ShopItem
	updated []models.Item
	pages   int
}

func (f *fakeItems) ItemsToCategorize(_ context.Context, household, after pgtype.UUID, limit int) ([]models.ShopItem, error) {
	f.pages++

	var list []models.ShopItem
	for _, it := range f.stored {
		if !household.Valid || it.HouseholdID == household {
			list = append(list, it)
		}
	}

	start := 0
	if after.Valid {
		for i, it := range list {
			if it.ID == after {
				start = i + 1
			}
		}
	}

	end := min(start+limit, len(list))

	return list[start:end], nil
}

func (f *fakeItems) SetAutoCategories(_ context.Context, items []models.Item) error {
	f.updated = append(f.updated, items...)
	return nil
}

func TestSweep(t *testing.T) {
	p := &fakeProducts{byName: map[string]int{"jogurt": 1}}
	items := &fakeItems{}
	other := models.NewID()

	// More than a page, two owners; every other item is a known product,
	// and one already has the right automatic category.
	for i := range sweepPage + 10 {
		it := models.Item{ID: models.NewID(), HouseholdID: owner, Name: "KAFA"}
		if i%2 == 0 {
			it.Name = "JOGURT"
		}

		if i == 3 {
			it.HouseholdID = other
		}

		items.stored = append(items.stored, models.ShopItem{Item: it})
	}

	items.stored[0].CategoryID, items.stored[0].CategorySource = dairy, models.CategoryByPriceList

	n, err := New(p, nil, fakeCategories{1: dairy}, items, nil).Sweep(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := (sweepPage+10)/2 - 1 // the JOGURT items, less the one already set
	if n != want || len(items.updated) != want || items.pages != 2 {
		t.Fatalf("changed %d, updated %d over %d pages; want %d", n, len(items.updated), items.pages, want)
	}

	for _, it := range items.updated {
		if it.CategoryID != dairy || it.CategorySource != models.CategoryByPriceList || it.Name != "JOGURT" {
			t.Fatalf("update %+v", it)
		}
	}
}

// Names with no exact match fall back to similar names, asked once per
// name and never for the user's items or exact matches.
func TestApplySimilar(t *testing.T) {
	p := &fakeProducts{
		byName:  map[string]int{"jogurt": 1},
		similar: map[string]int{"nivea men deo ultimate": 21, "grand kafa": 2},
	}

	items := []models.Item{
		{Name: "NIVEA MEN deo ultimate 150ml"},
		{Name: "NIVEA MEN DEO ULTIMATE"},
		{Name: "JOGURT 1L"},
		{Name: "GRAND KAFA 200G", CategorySource: models.CategoryByUser},
		{Name: "TUS RUCICA MINOTTI"},
	}

	got, err := New(p, nil, fakeCategories{1: dairy, 2: drink, 21: beer}, nil, nil).Apply(t.Context(), owner, items, models.Shop{})
	if err != nil {
		t.Fatal(err)
	}

	if got[0].CategoryID != beer || got[1].CategoryID != beer || got[2].CategoryID != dairy ||
		got[3].CategoryID.Valid || got[4].CategoryID.Valid || got[0].CategorySource != models.CategoryByPriceList {
		t.Fatalf("categories %+v", got)
	}

	if len(p.asked) != 2 || p.asked[0] != "nivea men deo ultimate" || p.asked[1] != "tus rucica minotti" {
		t.Fatalf("asked for similar names %q", p.asked)
	}
}

type fakeShops struct {
	codes map[string]int // by tax ID
	calls int
}

func (f *fakeShops) CodeFor(_ context.Context, shop models.Shop) (int, error) {
	f.calls++
	return f.codes[shop.TaxID], nil
}

// The shop's trade fills in only what no price list knows, never over the
// user, and a price list match replaces an earlier shop one.
func TestApplyShop(t *testing.T) {
	clothes := models.NewID()
	p := &fakeProducts{byName: map[string]int{"jogurt": 1}}
	shops := &fakeShops{codes: map[string]int{"106888660": 26}}
	c := New(p, nil, fakeCategories{1: dairy, 26: clothes}, nil, shops)

	items := []models.Item{
		{Name: "ZENSKI GRUDNJAK"},
		{Name: "JOGURT"},
		{Name: "ZENSKI DONJI VES", CategorySource: models.CategoryByUser},
		{Name: "500G"},
		{Name: "JOGURT", CategoryID: clothes, CategorySource: models.CategoryByShop},
	}

	got, err := c.Apply(t.Context(), owner, items, models.Shop{TaxID: "106888660", Name: "CORTIX DOO BEOGRAD"})
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		id     pgtype.UUID
		source models.CategorySource
	}{
		{clothes, models.CategoryByShop},
		{dairy, models.CategoryByPriceList},
		{pgtype.UUID{}, models.CategoryByUser},
		{clothes, models.CategoryByShop}, // nameless after normalizing, still the shop's
		{dairy, models.CategoryByPriceList},
	}

	for i, w := range want {
		if got[i].CategoryID != w.id || got[i].CategorySource != w.source {
			t.Errorf("item %d (%s): %v %q, want %v %q", i, items[i].Name, got[i].CategoryID, got[i].CategorySource, w.id, w.source)
		}
	}

	// No shop (a manual expense), or a shop outside the specialist
	// trades: no shop step.
	calls := shops.calls
	if got, _ := c.Apply(t.Context(), owner, items[:1], models.Shop{}); got[0].CategoryID.Valid || shops.calls != calls {
		t.Fatalf("manual expense: %+v", got[0])
	}

	if got, _ := c.Apply(t.Context(), owner, items[:1], models.Shop{TaxID: "1", Name: "MAXI"}); got[0].CategoryID.Valid {
		t.Fatalf("unmapped trade: %+v", got[0])
	}

	// Everything matched by product: the shop isn't even asked.
	calls = shops.calls
	if _, err := c.Apply(t.Context(), owner, items[1:2], models.Shop{TaxID: "106888660", Name: "CORTIX"}); err != nil || shops.calls != calls {
		t.Fatalf("asked the shop for matched items: %d calls, %v", shops.calls-calls, err)
	}
}
