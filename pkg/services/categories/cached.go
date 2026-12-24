package categories

import (
	"context"

	"sitnis/pkg/cache"
	"sitnis/pkg/models"
)

// Cached is Service with the household's categories and groups kept in
// caches (see pkg/cache) until the next write to the household. The
// writes go to Service unchanged; the API's writes bump the household.
//
// Lists it returns are shared between callers: read them, never change
// them.
type Cached struct {
	*Service
	categories *cache.Cache[[]models.Category]
	groups     *cache.Cache[[]models.CategoryGroup]
}

// NewCached wraps s; nil caches compute every time.
func NewCached(s *Service, categories *cache.Cache[[]models.Category], groups *cache.Cache[[]models.CategoryGroup]) *Cached {
	return &Cached{Service: s, categories: categories, groups: groups}
}

// List implements the same as Service.List, from the cache when it can.
func (c *Cached) List(ctx context.Context, sc models.Scope) ([]models.Category, error) {
	return c.categories.Get(ctx, sc.HouseholdID, "", func(ctx context.Context) ([]models.Category, error) {
		return c.Service.List(ctx, sc)
	})
}

// Groups implements the same as Service.Groups, from the cache when it
// can.
func (c *Cached) Groups(ctx context.Context, sc models.Scope) ([]models.CategoryGroup, error) {
	return c.groups.Get(ctx, sc.HouseholdID, "", func(ctx context.Context) ([]models.CategoryGroup, error) {
		return c.Service.Groups(ctx, sc)
	})
}
