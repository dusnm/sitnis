// Package subscriptions implements subscriptions (pretplate): recurring
// payments that become an expense of their owner every period, by the
// daily charge job (Charger, Scheduler), until they are cancelled. A
// subscription with a website gets the service's icon, fetched in the
// background (Icons).
package subscriptions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"
	_ "time/tzdata" // Europe/Belgrade without the system's zoneinfo

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/subscriptions"
	"sitnis/pkg/storage"
	"sitnis/pkg/subscription"
)

var (
	// ErrNotFound means the subscription doesn't exist or is another
	// household's.
	ErrNotFound = errors.New("subscription not found")
	// ErrInvalid means a subscription's fields don't fit: no name, an
	// amount that isn't positive, an unknown period.
	ErrInvalid = errors.New("invalid subscription")
	// ErrPastDate means the next charge is before today (in Belgrade):
	// charges already paid aren't made.
	ErrPastDate = errors.New("next charge is in the past")
	// ErrOwnerNotMember means the member it is for isn't in the
	// household.
	ErrOwnerNotMember = errors.New("owner is not a member of the household")
	// ErrCancelled means the subscription is cancelled; resume it first.
	ErrCancelled = errors.New("subscription is cancelled")
	// ErrNotCancelled means the subscription is still charged, so it
	// can't be resumed.
	ErrNotCancelled = errors.New("subscription is not cancelled")
	// ErrNoIcon means the subscription has no icon (yet).
	ErrNoIcon = errors.New("subscription has no icon")
)

// Store persists subscriptions; *repositories/subscriptions.Repository
// implements it.
type Store interface {
	List(ctx context.Context, householdID, owner pgtype.UUID) ([]models.Subscription, error)
	Get(ctx context.Context, householdID, id pgtype.UUID) (models.Subscription, error)
	Insert(ctx context.Context, s models.Subscription) error
	Update(ctx context.Context, s models.Subscription) (oldIcon string, err error)
	Cancel(ctx context.Context, householdID, id pgtype.UUID) error
	Resume(ctx context.Context, householdID, id pgtype.UUID, next time.Time) error
	Delete(ctx context.Context, householdID, id pgtype.UUID) (icon string, err error)
	DueIDs(ctx context.Context, today time.Time) ([]pgtype.UUID, error)
	Charge(ctx context.Context, id pgtype.UUID, today time.Time, loc *time.Location) (int, error)
	PendingIcon(ctx context.Context) (models.Subscription, bool, error)
	SetIcon(ctx context.Context, id pgtype.UUID, website, key string) (bool, error)
}

// Files reads and deletes stored icons; storage.Storage implements it.
type Files interface {
	Get(ctx context.Context, key string) (io.ReadCloser, storage.Info, error)
	Delete(ctx context.Context, key string) error
}

// Poker wakes the icon worker; *Icons implements it.
type Poker interface {
	Poke()
}

// Service manages a household's subscriptions. Every method acts for a
// member of a household (models.Scope); anything outside it is
// ErrNotFound.
type Service struct {
	store  Store
	files  Files
	loc    *time.Location
	logger *slog.Logger
	now    func() time.Time

	// Icons, when set, is woken when an icon is to be fetched.
	Icons Poker
}

// Belgrade is the time zone charges fall due in.
func Belgrade() *time.Location {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		return time.UTC
	}

	return loc
}

// New creates the service; loc is the time zone days are counted in.
func New(store Store, files Files, loc *time.Location, logger *slog.Logger) *Service {
	return &Service{store: store, files: files, loc: loc, logger: logger.With("component", "subscriptions"), now: time.Now}
}

// Today is the date now in loc, as midnight UTC.
func Today(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) today() time.Time { return Today(s.now(), s.loc) }

// errs maps the repository's errors to the service's.
func errs(err error) error {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, repo.ErrNotMember):
		return ErrOwnerNotMember
	case errors.Is(err, repo.ErrCancelled):
		return ErrCancelled
	case errors.Is(err, repo.ErrActive):
		return ErrNotCancelled
	}

	return err
}

// List returns the household's subscriptions, only owner's when it is
// valid: the active ones by next charge, then the cancelled ones.
func (s *Service) List(ctx context.Context, sc models.Scope, owner pgtype.UUID) ([]models.Subscription, error) {
	return s.store.List(ctx, sc.HouseholdID, owner)
}

// Get returns one of the household's subscriptions.
func (s *Service) Get(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Subscription, error) {
	sub, err := s.store.Get(ctx, sc.HouseholdID, id)

	return sub, errs(err)
}

// check validates what a member can set on a subscription.
func (s *Service) check(sub models.Subscription, next bool) error {
	p := subscription.Period{Kind: sub.Period, N: sub.Months}
	if sub.Name == "" || sub.Amount <= 0 || !models.ValidReportCurrency(sub.Currency) || !p.Valid() {
		return ErrInvalid
	}

	if next && sub.NextDueOn.Before(s.today()) {
		return ErrPastDate
	}

	return nil
}

// Create adds a subscription to the member's household: theirs, or with
// a valid sub.OwnerID another member's. Its first charge is
// sub.NextDueOn, today or later; one due today is charged at once. With a
// website, its icon is fetched in the background.
func (s *Service) Create(ctx context.Context, sc models.Scope, sub models.Subscription) (models.Subscription, error) {
	sub.ID, sub.HouseholdID, sub.AddedBy = models.NewID(), sc.HouseholdID, sc.UserID
	if !sub.OwnerID.Valid {
		sub.OwnerID = sc.UserID
	}

	if err := s.check(sub, true); err != nil {
		return models.Subscription{}, err
	}

	sub.AnchorOn = sub.NextDueOn
	if err := s.store.Insert(ctx, sub); err != nil {
		return models.Subscription{}, errs(err)
	}

	s.chargeNow(ctx, sub.ID)
	if sub.Website != "" {
		s.pokeIcons()
	}

	return s.Get(ctx, sc, sub.ID)
}

// Change is what Update changes; nil fields are kept.
type Change struct {
	OwnerID  *pgtype.UUID
	Name     *string
	Amount   *models.Amount
	Currency *string
	// Period with Months (for subscription.Months) changes how often it
	// is charged; it counts from NextDueOn, the current one if not given.
	Period *string
	Months *int
	// NextDueOn moves the next charge, today or later; the schedule then
	// counts from it.
	NextDueOn *time.Time
	// Website "" removes it.
	Website *string
}

// Update changes one of the household's active subscriptions. Its
// charges so far stay as they are; the next ones use the new amount.
// Changing the period or the next charge makes the schedule count from
// the next charge; a next charge today is charged at once. A changed
// website drops the icon and fetches the new one in the background.
func (s *Service) Update(ctx context.Context, sc models.Scope, id pgtype.UUID, c Change) (models.Subscription, error) {
	sub, err := s.Get(ctx, sc, id)
	if err != nil {
		return sub, err
	}

	if sub.Cancelled() {
		return sub, ErrCancelled
	}

	if c.OwnerID != nil {
		sub.OwnerID = *c.OwnerID
	}

	if c.Name != nil {
		sub.Name = *c.Name
	}

	if c.Amount != nil {
		sub.Amount = *c.Amount
	}

	if c.Currency != nil {
		sub.Currency = *c.Currency
	}

	reanchor := false
	if c.Period != nil {
		reanchor = *c.Period != sub.Period || (c.Months != nil && *c.Months != sub.Months)
		sub.Period, sub.Months = *c.Period, 0
		if c.Months != nil {
			sub.Months = *c.Months
		}
	}

	if c.NextDueOn != nil && !c.NextDueOn.Equal(sub.NextDueOn) {
		sub.NextDueOn, reanchor = *c.NextDueOn, true
	}

	if err := s.check(sub, c.NextDueOn != nil); err != nil {
		return sub, err
	}

	if reanchor {
		sub.AnchorOn = sub.NextDueOn
	}

	website := sub.Website
	if c.Website != nil {
		sub.Website = *c.Website
	}

	old, err := s.store.Update(ctx, sub)
	if err != nil {
		return sub, errs(err)
	}

	s.deleteFile(ctx, old)
	s.chargeNow(ctx, sub.ID)
	if sub.Website != "" && sub.Website != website {
		s.pokeIcons()
	}

	return s.Get(ctx, sc, id)
}

// Cancel stops charging one of the household's subscriptions; it stays
// listed, with the expenses it made.
func (s *Service) Cancel(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Subscription, error) {
	if err := s.store.Cancel(ctx, sc.HouseholdID, id); err != nil {
		return models.Subscription{}, errs(err)
	}

	return s.Get(ctx, sc, id)
}

// Resume charges a cancelled subscription again from next, today or
// later; one due today is charged at once.
func (s *Service) Resume(ctx context.Context, sc models.Scope, id pgtype.UUID, next time.Time) (models.Subscription, error) {
	if next.Before(s.today()) {
		return models.Subscription{}, ErrPastDate
	}

	if err := s.store.Resume(ctx, sc.HouseholdID, id, next); err != nil {
		return models.Subscription{}, errs(err)
	}

	s.chargeNow(ctx, id)

	return s.Get(ctx, sc, id)
}

// Delete removes one of the household's subscriptions, active or
// cancelled, with its icon. The expenses it made stay.
func (s *Service) Delete(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	icon, err := s.store.Delete(ctx, sc.HouseholdID, id)
	if err != nil {
		return errs(err)
	}

	s.deleteFile(ctx, icon)

	return nil
}

// Icon opens the icon of one of the household's subscriptions, with its
// version (models.Subscription.IconFetchedAt); ErrNoIcon while it has
// none. The caller closes it.
func (s *Service) Icon(ctx context.Context, sc models.Scope, id pgtype.UUID) (io.ReadCloser, storage.Info, models.Subscription, error) {
	sub, err := s.Get(ctx, sc, id)
	if err != nil {
		return nil, storage.Info{}, sub, err
	}

	if sub.IconStatus != models.IconReady || sub.IconKey == "" || s.files == nil {
		return nil, storage.Info{}, sub, ErrNoIcon
	}

	body, info, err := s.files.Get(ctx, sub.IconKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, storage.Info{}, sub, ErrNoIcon
	}

	return body, info, sub, err
}

// Obligations returns the household's subscriptions (owner's when it is
// valid), and sums with their charges added (see AddToSums): what GET
// /api/v1/obligations shows next to the installments.
func (s *Service) Obligations(ctx context.Context, sc models.Scope, owner pgtype.UUID, sums []models.ObligationSum) (
	[]models.Subscription, []models.ObligationSum, error,
) {
	subs, err := s.List(ctx, sc, owner)
	if err != nil {
		return nil, nil, err
	}

	return subs, AddToSums(sums, subs, s.today()), nil
}

// chargeNow charges a subscription due today right away, rather than at
// the next daily run. A failure is logged: that run charges it then.
func (s *Service) chargeNow(ctx context.Context, id pgtype.UUID) {
	if _, err := s.store.Charge(ctx, id, s.today(), s.loc); err != nil {
		s.logger.Warn("charging a subscription", slog.String("subscription", id.String()), slog.Any("error", err))
	}
}

func (s *Service) deleteFile(ctx context.Context, key string) {
	if key == "" || s.files == nil {
		return
	}

	if err := s.files.Delete(context.WithoutCancel(ctx), key); err != nil {
		s.logger.Warn("deleting a subscription icon", slog.String("key", key), slog.Any("error", err))
	}
}

func (s *Service) pokeIcons() {
	if s.Icons != nil {
		s.Icons.Poke()
	}
}

// AddToSums adds subscriptions' charges to obligation sums (see
// GET /api/v1/obligations): to each currency's ThisMonth, the active
// subscriptions' charges from today to the end of the month, and to its
// SubscriptionsMonthly what they cost a month. Currencies only
// subscriptions have get a sum of their own. today is a date in Belgrade.
func AddToSums(sums []models.ObligationSum, subs []models.Subscription, today time.Time) []models.ObligationSum {
	at := map[string]int{}
	for i, s := range sums {
		at[s.Currency] = i
	}

	for _, sub := range subs {
		if sub.Cancelled() {
			continue
		}

		i, ok := at[sub.Currency]
		if !ok {
			i = len(sums)
			at[sub.Currency] = i
			sums = append(sums, models.ObligationSum{Currency: sub.Currency})
		}

		p := subscription.Period{Kind: sub.Period, N: sub.Months}
		sums[i].ThisMonth += sub.Amount * models.Amount(len(subscription.InMonth(p, sub.AnchorOn, sub.NextDueOn, today)))
		sums[i].SubscriptionsMonthly += models.Amount(subscription.MonthlyEquivalent(p, int64(sub.Amount)))
	}

	return sums
}
