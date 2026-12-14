// Package chequereminders tells users, the day before, that one of their
// post-dated cheques can be cashed: an inbox entry and a push, once per
// cheque, daily in the morning.
package chequereminders

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/plan"
)

// ErrLocked means another server is sending the reminders.
var ErrLocked = errors.New("cheque reminders are being sent elsewhere")

// Cheques finds the cheques to remind of;
// *repositories/notifications.Repository implements it.
type Cheques interface {
	ChequesDue(ctx context.Context, method string, day time.Time) ([]models.Obligation, error)
}

// Notifier tells a cheque's owner, once; *services/notifications.Service
// implements it.
type Notifier interface {
	ChequeDue(ctx context.Context, c models.Obligation) (bool, error)
}

// Locker keeps two servers from sending reminders at once;
// *repositories.AdvisoryLock implements it.
type Locker interface {
	TryLock(ctx context.Context) (release func(), ok bool, err error)
}

// Summary is what a run did.
type Summary struct {
	// Day is the day the cheques it looked at can be cashed (a date,
	// midnight UTC).
	Day time.Time
	// Due is how many cheques it found; Reminded how many of their owners
	// it told (the others turned the reminders off).
	Due, Reminded int
}

// Service sends the reminders.
type Service struct {
	cheques  Cheques
	notifier Notifier
	locker   Locker
	loc      *time.Location
	logger   *slog.Logger
	now      func() time.Time
}

// New creates the service; loc is the time zone days are counted in.
func New(cheques Cheques, notifier Notifier, locker Locker, loc *time.Location, logger *slog.Logger) *Service {
	return &Service{
		cheques: cheques, notifier: notifier, locker: locker, loc: loc,
		logger: logger.With("component", "cheque-reminders"), now: time.Now,
	}
}

// Tomorrow is the day after now's, in loc, as midnight UTC (a date).
func Tomorrow(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// Run reminds the owners of the cheques that can be cashed tomorrow and
// weren't reminded of yet. Running it again the same day tells nobody
// twice, so it can be run by hand. ErrLocked when another server is
// running it.
func (s *Service) Run(ctx context.Context) (Summary, error) {
	sum := Summary{Day: Tomorrow(s.now(), s.loc)}

	release, ok, err := s.locker.TryLock(ctx)
	if err != nil {
		return sum, err
	}
	if !ok {
		return sum, ErrLocked
	}
	defer release()

	due, err := s.cheques.ChequesDue(ctx, plan.MethodCheques, sum.Day)
	if err != nil {
		return sum, err
	}

	sum.Due = len(due)
	for _, c := range due {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}

		told, err := s.notifier.ChequeDue(ctx, c)
		if err != nil {
			s.logger.Warn("reminding of a cheque", slog.String("expense", c.ExpenseID.String()),
				slog.Int("n", c.N), slog.Any("error", err))
			continue
		}

		if told {
			sum.Reminded++
		}
	}

	if sum.Due > 0 {
		s.logger.Info("cheque reminders", slog.String("day", sum.Day.Format(time.DateOnly)),
			slog.Int("due", sum.Due), slog.Int("reminded", sum.Reminded))
	}

	return sum, nil
}
