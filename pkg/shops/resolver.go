package shops

import (
	"context"
	"math"

	"sitnis/pkg/models"
)

// Candidate is a company a seller's name may be.
type Candidate struct {
	MB         string
	Activity   string
	Similarity float64
}

// Store finds companies by name key and caches sellers' matches;
// *repositories/companies.Repository implements it.
type Store interface {
	Candidates(ctx context.Context, key string) ([]Candidate, error)
	Cached(ctx context.Context, taxID string) (activity string, found bool, err error)
	Cache(ctx context.Context, taxID, mb, activity string) error
}

// Resolver finds the taxonomy code of a receipt seller's specialist
// activity.
type Resolver struct {
	store Store
}

// NewResolver creates a resolver.
func NewResolver(store Store) *Resolver {
	return &Resolver{store: store}
}

// CodeFor returns the taxonomy code for what the seller sells, or 0 when
// it isn't a specialist shop or can't be told. The seller's name is
// matched to a registered company once and cached by PIB: exactly by
// name key, or else by the most similar names, which must all mean the
// same category (two "Aqua Trade" companies in different trades give 0).
func (r *Resolver) CodeFor(ctx context.Context, shop models.Shop) (int, error) {
	if shop.TaxID == "" || shop.Name == "" {
		return 0, nil
	}

	if activity, found, err := r.store.Cached(ctx, shop.TaxID); err != nil || found {
		return CodeFor(activity), err
	}

	mb, activity, err := r.match(ctx, shop.Name)
	if err != nil {
		return 0, err
	}

	if err := r.store.Cache(ctx, shop.TaxID, mb, activity); err != nil {
		return 0, err
	}

	return CodeFor(activity), nil
}

// match picks the company a name is, or "" when it isn't clear.
func (r *Resolver) match(ctx context.Context, name string) (mb, activity string, err error) {
	key := NameKey(name)
	if key == "" {
		return "", "", nil
	}

	cands, err := r.store.Candidates(ctx, key)
	if err != nil || len(cands) == 0 {
		return "", "", err
	}

	best := cands[0].Similarity
	code := CodeFor(cands[0].Activity)
	for _, c := range cands[1:] {
		if math.Abs(c.Similarity-best) > 1e-6 {
			break
		}

		if CodeFor(c.Activity) != code {
			return "", "", nil // equally good matches in different trades
		}
	}

	return cands[0].MB, cands[0].Activity, nil
}
