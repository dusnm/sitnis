package app

import (
	"context"
	"time"

	"sitnis/pkg/container"
)

// dbCheck pings the database. The pool is resolved when the check runs,
// so building the router (e.g. for `routes`) needs no database.
//
// The annotations below document GET /healthz, which sienna registers
// with this check.
//
//	@Summary		Health check
//	@Description	200 when the server and database are up; 503 naming the failing checks.
//	@Tags			health
//	@Produce		json
//	@Success		200	{object}	apidoc.Envelope{data=apidoc.Health}
//	@Failure		503	{object}	apidoc.Problem	"A check failed (errors lists which)"
//	@Router			/healthz [get]
func dbCheck(c *container.Container) func(context.Context) error {
	return func(ctx context.Context) error {
		pool, err := c.DB()
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		return pool.Ping(ctx)
	}
}
