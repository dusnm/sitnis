package subscriptions

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// ErrLocked means another server is charging the subscriptions.
var ErrLocked = errors.New("subscriptions are being charged elsewhere")

// Locker keeps two servers from charging at once;
// *repositories.AdvisoryLock implements it.
type Locker interface {
	TryLock(ctx context.Context) (release func(), ok bool, err error)
}

// Summary is what a run of the charger did.
type Summary struct {
	// Day is the date charged up to (midnight UTC).
	Day time.Time
	// Due is how many subscriptions had a charge due, Charges how many
	// expenses were made of them.
	Due, Charges int
}

// Charger makes the due charges of every household's subscriptions into
// expenses; the Scheduler runs it daily.
type Charger struct {
	store  Store
	locker Locker
	loc    *time.Location
	logger *slog.Logger
	now    func() time.Time
}

// NewCharger creates the charger; loc is the time zone days are counted
// in.
func NewCharger(store Store, locker Locker, loc *time.Location, logger *slog.Logger) *Charger {
	return &Charger{store: store, locker: locker, loc: loc, logger: logger.With("component", "subscription-charges"), now: time.Now}
}

// Run charges every active subscription with charges due today or
// earlier (a server that was down catches up). Each date is charged
// once, so it can be run again, by hand too. ErrLocked when another
// server is running it.
func (c *Charger) Run(ctx context.Context) (Summary, error) {
	sum := Summary{Day: Today(c.now(), c.loc)}
	release, ok, err := c.locker.TryLock(ctx)
	if err != nil {
		return sum, err
	}

	if !ok {
		return sum, ErrLocked
	}
	defer release()

	ids, err := c.store.DueIDs(ctx, sum.Day)
	if err != nil {
		return sum, err
	}

	sum.Due = len(ids)
	for _, id := range ids {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}

		made, err := c.store.Charge(ctx, id, sum.Day, c.loc)
		if err != nil {
			c.logger.Warn("charging a subscription", slog.String("subscription", id.String()), slog.Any("error", err))
			continue
		}

		sum.Charges += made
	}

	if sum.Due > 0 {
		c.logger.Info("subscriptions charged", slog.String("day", sum.Day.Format(time.DateOnly)),
			slog.Int("due", sum.Due), slog.Int("charges", sum.Charges))
	}

	return sum, nil
}
