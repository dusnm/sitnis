package reports

import (
	"context"
	"strconv"
	"time"

	"sitnis/pkg/cache"
	"sitnis/pkg/models"
)

// Cached is Service with its reports kept in a cache (see pkg/cache): a
// report is computed again after any write to the household, a new
// exchange rate list, or on a new day.
//
// Reports it returns are shared between callers: read them, never change
// them.
type Cached struct {
	*Service
	cache *cache.Cache[Report]
}

// NewCached wraps s; a nil c computes every report.
func NewCached(s *Service, c *cache.Cache[Report]) *Cached {
	return &Cached{Service: s, cache: c}
}

// Report implements the same as Service.Report, from the cache when it
// can.
func (c *Cached) Report(ctx context.Context, sc models.Scope, q Query) (Report, error) {
	return c.cache.Get(ctx, sc.HouseholdID, c.key(sc, q), func(ctx context.Context) (Report, error) {
		return c.Service.Report(ctx, sc, q)
	})
}

// key is everything a report depends on besides the household's data:
// the user (their currency when none is asked for), the query, and the
// day, which moves the periods and the rate amounts are shown at.
func (c *Cached) key(sc models.Scope, q Query) string {
	return cache.Key(
		sc.UserID.String(),
		c.now().In(c.loc).Format(time.DateOnly),
		strconv.Quote(string(q.Spec.Kind)),
		strconv.Itoa(q.Spec.N),
		strconv.Itoa(q.Spec.Offset),
		strconv.Quote(q.Spec.From),
		strconv.Quote(q.Spec.To),
		q.Owner.String(),
		strconv.Quote(q.Currency),
		strconv.Quote(string(q.Basis)),
	)
}
