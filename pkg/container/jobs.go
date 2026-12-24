package container

import (
	"context"
	"time"

	"sitnis/pkg/jobs"
	adminsvc "sitnis/pkg/services/admin"
	"sitnis/pkg/services/monthlyreports"
	"sitnis/pkg/services/pricerefresh"
)

// The background jobs whose runs are recorded, by their names on the
// admin page.
const (
	JobRates         = adminsvc.JobRates
	JobPrices        = adminsvc.JobPrices
	JobReports       = adminsvc.JobReports
	JobCheques       = adminsvc.JobCheques
	JobSubscriptions = adminsvc.JobSubscriptions
	JobSessionPurge  = adminsvc.JobSessionPurge
)

// Jobs records how the background jobs last went, and starts the ones an
// administrator may run by hand (exchange rates, price lists).
func (c *Container) Jobs() *jobs.Registry {
	c.jobsOnce.Do(func() {
		r := jobs.New()
		c.OnClose(r)

		r.Runnable(JobRates, func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()

			_, err := c.RatesService().RefreshToday(ctx)

			return err
		})

		r.Runnable(JobPrices, func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, pricerefresh.DefaultSchedule().RunTimeout)
			defer cancel()

			_, err := c.priceRun().Run(ctx)

			return err
		})

		c.jobs = r
	})

	return c.jobs
}

// priceRun is one price list refresh that bumps the cache afterwards.
func (c *Container) priceRun() pricerefresh.Runner {
	return bumpingPriceRefresh{Runner: c.PriceRefresher(), bump: c.CacheGenerations()}
}

// trackedReports records each monthly reports run.
type trackedReports struct {
	monthlyreports.Generator
	jobs *jobs.Registry
}

func (t trackedReports) Generate(ctx context.Context, opt monthlyreports.Options) (monthlyreports.Summary, error) {
	done := t.jobs.Begin(JobReports)
	s, err := t.Generator.Generate(ctx, opt)
	done(err)

	return s, err
}
