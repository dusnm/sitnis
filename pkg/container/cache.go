package container

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/cache"
	"sitnis/pkg/models"
	categorysvc "sitnis/pkg/services/categories"
	"sitnis/pkg/services/expenses"
	"sitnis/pkg/services/pricerefresh"
	"sitnis/pkg/services/receipts"
	"sitnis/pkg/services/reports"
	"sitnis/pkg/services/subscriptions"
)

// The in-process cache of heavy reads (see pkg/cache). Writes through the
// API bump the household (app.BumpCache); the background jobs that write
// bump it here, by wrapping what they run.

type cacheGetters struct {
	gens       lazy[*cache.Generations]
	reports    lazy[*reports.Cached]
	categories lazy[*categorysvc.Cached]
	expenses   lazy[*expenses.Cached]
}

// CacheGenerations numbers the writes to each household, which the
// cached reads are keyed by.
func (c *Container) CacheGenerations() *cache.Generations {
	return c.caches.gens.get(cache.NewGenerations)
}

// CachedReportsService is ReportsService with reports cached, for the
// API (Statistika, Početna, the budget). Monthly reports use
// ReportsService.
func (c *Container) CachedReportsService() *reports.Cached {
	return c.caches.reports.get(func() *reports.Cached {
		return reports.NewCached(c.ReportsService(),
			cache.New[reports.Report]("report", c.CacheGenerations(), c.Config.Cache, c.Logger()))
	})
}

// CachedCategoriesService is CategoriesService with the lists cached.
func (c *Container) CachedCategoriesService() *categorysvc.Cached {
	return c.caches.categories.get(func() *categorysvc.Cached {
		gens, cfg, logger := c.CacheGenerations(), c.Config.Cache, c.Logger()

		return categorysvc.NewCached(c.CategoriesService(),
			cache.New[[]models.Category]("categories", gens, cfg, logger),
			cache.New[[]models.CategoryGroup]("category-groups", gens, cfg, logger))
	})
}

// CachedExpensesService is ExpensesService with the obligations cached.
func (c *Container) CachedExpensesService() *expenses.Cached {
	return c.caches.expenses.get(func() *expenses.Cached {
		return expenses.NewCached(c.ExpensesService(),
			cache.New[expenses.Obligations]("obligations", c.CacheGenerations(), c.Config.Cache, c.Logger()),
			belgrade())
	})
}

func belgrade() *time.Location {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}

	return loc
}

// bumpingFetcher bumps a household after its receipt's items were
// fetched, or tried: a failure may have stored some.
type bumpingFetcher struct {
	receipts.ItemFetcher
	bump cache.Bumper
}

func (f bumpingFetcher) FetchItems(ctx context.Context, householdID, expenseID pgtype.UUID) error {
	defer f.bump.Bump(householdID)

	return f.ItemFetcher.FetchItems(ctx, householdID, expenseID)
}

// bumpingCharger bumps every household after a run of the subscription
// charges, which add expenses to any of them.
type bumpingCharger struct {
	subscriptions.Runner
	bump cache.Bumper
}

func (r bumpingCharger) Run(ctx context.Context) (subscriptions.Summary, error) {
	defer r.bump.BumpAll()

	return r.Runner.Run(ctx)
}

// bumpingPriceRefresh bumps every household after a price list refresh,
// which categorizes items again.
type bumpingPriceRefresh struct {
	pricerefresh.Runner
	bump cache.Bumper
}

func (r bumpingPriceRefresh) Run(ctx context.Context) (pricerefresh.Summary, error) {
	defer r.bump.BumpAll()

	return r.Runner.Run(ctx)
}
