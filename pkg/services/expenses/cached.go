package expenses

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/cache"
	"sitnis/pkg/models"
)

// Obligations is a cached result of Service.Obligations.
type Obligations struct {
	List []models.Obligation
	Sums []models.ObligationSum
}

// Cached is Service with the household's obligations kept in a cache
// (see pkg/cache) until the next write to the household or the next day.
// Everything else goes to Service unchanged.
type Cached struct {
	*Service
	obligations *cache.Cache[Obligations]
	loc         *time.Location
	now         func() time.Time
}

// NewCached wraps s; loc is where the day changes (Belgrade). A nil c
// computes every time.
func NewCached(s *Service, c *cache.Cache[Obligations], loc *time.Location) *Cached {
	return &Cached{Service: s, obligations: c, loc: loc, now: time.Now}
}

// Obligations implements the same as Service.Obligations, from the cache
// when it can. The list is shared between callers (read it, never change
// it); the sums are a copy, as callers add subscriptions to them.
func (c *Cached) Obligations(ctx context.Context, sc models.Scope, owner pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error) {
	key := cache.Key(c.now().In(c.loc).Format(time.DateOnly), owner.String())
	o, err := c.obligations.Get(ctx, sc.HouseholdID, key, func(ctx context.Context) (Obligations, error) {
		list, sums, err := c.Service.Obligations(ctx, sc, owner)
		return Obligations{List: list, Sums: sums}, err
	})
	if err != nil {
		return nil, nil, err
	}

	return o.List, slices.Clone(o.Sums), nil
}
