package categorize

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// fakeChoices has fixed learned categories and records choices.
type fakeChoices struct {
	byGTIN, byName, similar map[string]pgtype.UUID
	recorded                map[pgtype.UUID]string
	forgotten               []pgtype.UUID
	asked                   []string
}

func (f *fakeChoices) Record(_ context.Context, id pgtype.UUID, key string) error {
	if f.recorded == nil {
		f.recorded = map[pgtype.UUID]string{}
	}
	f.recorded[id] = key
	return nil
}

func (f *fakeChoices) Forget(_ context.Context, id pgtype.UUID) error {
	f.forgotten = append(f.forgotten, id)
	return nil
}

func (f *fakeChoices) Learned(_ context.Context, _ pgtype.UUID, gtins, names []string) (map[string]pgtype.UUID, map[string]pgtype.UUID, error) {
	g, n := map[string]pgtype.UUID{}, map[string]pgtype.UUID{}
	for _, k := range gtins {
		if id, ok := f.byGTIN[k]; ok {
			g[k] = id
		}
	}
	for _, k := range names {
		if id, ok := f.byName[k]; ok {
			n[k] = id
		}
	}
	return g, n, nil
}

func (f *fakeChoices) LearnedSimilar(_ context.Context, _ pgtype.UUID, names []string) (map[string]pgtype.UUID, error) {
	f.asked = append(f.asked, names...)
	out := map[string]pgtype.UUID{}
	for _, k := range names {
		if id, ok := f.similar[k]; ok {
			out[k] = id
		}
	}
	return out, nil
}

// The household's choices beat the price lists for exact matches; the
// price lists' exact matches beat choices on similar names.
func TestApplyLearned(t *testing.T) {
	sweets, juice := models.NewID(), models.NewID()
	p := &fakeProducts{
		byGTIN:  map[string]int{"08600000000001": 1},
		byName:  map[string]int{"jogurt": 1, "sok jabuka": 2},
		similar: map[string]int{"kafa grand": 2},
	}
	ch := &fakeChoices{
		byGTIN:  map[string]pgtype.UUID{"08600000000001": sweets},
		byName:  map[string]pgtype.UUID{"jogurt": sweets},
		similar: map[string]pgtype.UUID{"sok jabuka": juice, "kafa grand": juice, "cokolada milka": sweets},
	}
	c := New(p, ch, fakeCategories{1: dairy, 2: drink}, nil, nil)

	items := []models.Item{
		{Name: "NEŠTO", GTIN: "08600000000001"},                 // learned barcode over the price list's
		{Name: "JOGURT 1L"},                                     // learned name over the price list's
		{Name: "SOK JABUKA"},                                    // price list exact over learned similar
		{Name: "KAFA GRAND"},                                    // learned similar over price list similar
		{Name: "COKOLADA MILKA"},                                // learned similar, nothing else
		{Name: "JOGURT", CategorySource: models.CategoryByUser}, // the user's own stands
		{Name: "NEPOZNATO", CategoryID: juice, CategorySource: models.CategoryByLearning},  // no longer backed
		{Name: "NEPOZNATO", CategoryID: drink, CategorySource: models.CategoryByPriceList}, // left as it was
	}

	got, err := c.Apply(t.Context(), owner, items, models.Shop{})
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		id     pgtype.UUID
		source models.CategorySource
	}{
		{sweets, models.CategoryByLearning},
		{sweets, models.CategoryByLearning},
		{drink, models.CategoryByPriceList},
		{juice, models.CategoryByLearning},
		{sweets, models.CategoryByLearning},
		{pgtype.UUID{}, models.CategoryByUser},
		{pgtype.UUID{}, ""},
		{drink, models.CategoryByPriceList},
	}
	for i, w := range want {
		if got[i].CategoryID != w.id || got[i].CategorySource != w.source {
			t.Errorf("item %d (%s): %v %q, want %v %q", i, items[i].Name, got[i].CategoryID, got[i].CategorySource, w.id, w.source)
		}
	}

	// Similar names are asked only for what has no exact match.
	for _, k := range ch.asked {
		if k == "jogurt" || k == "sok jabuka" {
			t.Fatalf("asked for similar names to %q", k)
		}
	}
}

// Learn records or forgets the choice, then sweeps the household.
func TestLearn(t *testing.T) {
	sweets := models.NewID()
	other := models.NewID()
	ch := &fakeChoices{byName: map[string]pgtype.UUID{"jogurt": sweets}}
	items := &fakeItems{stored: []models.ShopItem{
		{Item: models.Item{ID: models.NewID(), HouseholdID: owner, Name: "JOGURT", CategoryID: dairy, CategorySource: models.CategoryByPriceList}},
		{Item: models.Item{ID: models.NewID(), HouseholdID: owner, Name: "JOGURT", CategoryID: dairy, CategorySource: models.CategoryByUser}},
		{Item: models.Item{ID: models.NewID(), HouseholdID: other, Name: "JOGURT", CategoryID: dairy, CategorySource: models.CategoryByPriceList}},
	}}
	c := New(&fakeProducts{byName: map[string]int{"jogurt": 1}}, ch, fakeCategories{1: dairy}, items, nil)
	c.background = func(f func()) { f() }

	chosen := models.Item{ID: models.NewID(), Name: "Jogurt 1L", CategoryID: sweets}
	if err := c.Learn(t.Context(), owner, chosen); err != nil {
		t.Fatal(err)
	}
	if ch.recorded[chosen.ID] != "jogurt" {
		t.Fatalf("recorded %v", ch.recorded)
	}

	// Only the household's automatic item moved.
	if len(items.updated) != 1 || items.updated[0].ID != items.stored[0].ID || items.updated[0].CategoryID != sweets ||
		items.updated[0].CategorySource != models.CategoryByLearning {
		t.Fatalf("updated %+v", items.updated)
	}

	cleared := models.Item{ID: models.NewID(), Name: "Jogurt"}
	if err := c.Learn(t.Context(), owner, cleared); err != nil || len(ch.forgotten) != 1 || ch.forgotten[0] != cleared.ID {
		t.Fatalf("forgotten %v, %v", ch.forgotten, err)
	}
}
