package shops

import (
	"context"
	"errors"
	"testing"

	"sitnis/pkg/models"
)

type fakeStore struct {
	byKey  map[string][]Candidate
	cache  map[string]string // tax ID → activity
	asked  []string
	failed error
}

func (f *fakeStore) Candidates(_ context.Context, key string) ([]Candidate, error) {
	f.asked = append(f.asked, key)
	return f.byKey[key], f.failed
}

func (f *fakeStore) Cached(_ context.Context, taxID string) (string, bool, error) {
	a, ok := f.cache[taxID]
	return a, ok, nil
}

func (f *fakeStore) Cache(_ context.Context, taxID, _ string, activity string) error {
	f.cache[taxID] = activity
	return nil
}

func TestResolver(t *testing.T) {
	store := &fakeStore{cache: map[string]string{}, byKey: map[string][]Candidate{
		"cortix":     {{MB: "20700181", Activity: "4771", Similarity: 1}},
		"aqua trade": {{MB: "1", Activity: "4752", Similarity: 1}, {MB: "2", Activity: "4684", Similarity: 1}},
		"kafana":     {{MB: "3", Activity: "5630", Similarity: 0.7}, {MB: "4", Activity: "5611", Similarity: 0.7}},
		"maxi":       {{MB: "5", Activity: "4711", Similarity: 1}},
	}}
	r := NewResolver(store)
	ctx := t.Context()

	for name, c := range map[string]struct {
		shop models.Shop
		want int
	}{
		"clothing shop":               {models.Shop{TaxID: "106888660", Name: "CORTIX DOO BEOGRAD"}, 26},
		"same name, different trades": {models.Shop{TaxID: "101210813", Name: "AQUA TRADE"}, 0},
		"different codes, same trade": {models.Shop{TaxID: "3", Name: "KAFANA DOO"}, 33},
		"supermarket":                 {models.Shop{TaxID: "4", Name: "MAXI"}, 0},
		"unknown":                     {models.Shop{TaxID: "5", Name: "NEPOZNATA RADNJA"}, 0},
		"no tax ID":                   {models.Shop{Name: "CORTIX DOO"}, 0},
		"name of legal words only":    {models.Shop{TaxID: "6", Name: "DOO BEOGRAD"}, 0},
	} {
		got, err := r.CodeFor(ctx, c.shop)
		if err != nil || got != c.want {
			t.Errorf("%s: %d, %v; want %d", name, got, err, c.want)
		}
	}

	// Each seller is matched once; misses are cached too.
	asked := len(store.asked)
	for range 2 {
		_, _ = r.CodeFor(ctx, models.Shop{TaxID: "106888660", Name: "CORTIX DOO BEOGRAD"})
		_, _ = r.CodeFor(ctx, models.Shop{TaxID: "5", Name: "NEPOZNATA RADNJA"})
	}

	if len(store.asked) != asked {
		t.Fatalf("matched again: %v", store.asked[asked:])
	}

	boom := errors.New("down")
	store.failed = boom
	if _, err := r.CodeFor(ctx, models.Shop{TaxID: "7", Name: "NOVA RADNJA"}); !errors.Is(err, boom) {
		t.Fatalf("error %v", err)
	}

	if _, cached := store.cache["7"]; cached {
		t.Fatal("cached a failed lookup")
	}
}
