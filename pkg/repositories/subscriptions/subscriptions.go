// Package subscriptions stores subscriptions (recurring payments) and
// charges them: each charge becomes an expense of the subscription's
// owner, with one item in the household's Pretplate category.
//
// Access is by household, as for expenses: every method that reads or
// changes a subscription takes the acting user's household.
package subscriptions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/subscription"
	"sitnis/pkg/taxonomy"
)

// LockKey is the advisory lock a run of the charge job holds
// ("sitnissu").
const LockKey int64 = 0x7369746e69737375

// ErrNotMember means a subscription's owner isn't a member of its
// household.
var ErrNotMember = errors.New("owner is not a member of the household")

// ErrCancelled means the subscription is cancelled, and the change needs
// an active one; ErrActive the other way around.
var (
	ErrCancelled = errors.New("subscription is cancelled")
	ErrActive    = errors.New("subscription is not cancelled")
)

// ownerMember is the deferred foreign key that keeps the owner a member.
const ownerMember = "subscriptions_owner_id_household_id_fkey"

// Repository reads and writes the subscriptions table, and the expenses
// their charges become.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

const columns = `s.id, s.household_id, s.owner_id, s.added_by, s.name, s.amount, s.currency, s.period, COALESCE(s.months, 0),
	s.anchor_on, s.next_due_on, s.cancelled_at, COALESCE(s.website, ''), COALESCE(s.icon_key, ''), COALESCE(s.icon_status, ''),
	s.icon_fetched_at, s.created_at`

func scan(row pgx.Row) (models.Subscription, error) {
	var s models.Subscription
	var anchor, next pgtype.Date
	var cancelled, fetched pgtype.Timestamptz
	err := row.Scan(&s.ID, &s.HouseholdID, &s.OwnerID, &s.AddedBy, &s.Name, &s.Amount, &s.Currency, &s.Period, &s.Months,
		&anchor, &next, &cancelled, &s.Website, &s.IconKey, &s.IconStatus, &fetched, &s.CreatedAt)
	s.AnchorOn, s.NextDueOn = anchor.Time, next.Time
	if cancelled.Valid {
		t := cancelled.Time
		s.CancelledAt = &t
	}

	if fetched.Valid {
		s.IconFetchedAt = fetched.Time
	}

	return s, err
}

// List returns the household's subscriptions, those of owner when it is
// valid: the active ones by their next charge, then the cancelled ones,
// the latest cancelled first.
func (r *Repository) List(ctx context.Context, householdID, owner pgtype.UUID) ([]models.Subscription, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+columns+` FROM subscriptions s
		WHERE s.household_id = $1 AND ($2::uuid IS NULL OR s.owner_id = $2)
		ORDER BY s.cancelled_at IS NOT NULL, s.cancelled_at DESC, s.next_due_on, lower(s.name), s.id`, householdID, owner)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Subscription, error) { return scan(row) })
}

// Get returns one of the household's subscriptions, or
// repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, householdID, id pgtype.UUID) (models.Subscription, error) {
	s, err := scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM subscriptions s WHERE s.id = $1 AND s.household_id = $2`, id, householdID))

	return s, repositories.NotFound(err)
}

// checkMember returns ErrNotMember unless userID is a member of the
// household; the deferred foreign key would only refuse it at commit.
func checkMember(ctx context.Context, db repositories.DBTX, householdID, userID pgtype.UUID) error {
	var ok bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM household_members WHERE household_id = $1 AND user_id = $2)`,
		householdID, userID).Scan(&ok); err != nil {
		return err
	}

	if !ok {
		return ErrNotMember
	}

	return nil
}

func notMember(err error) error {
	if repositories.IsForeignKeyViolation(err, ownerMember) {
		return ErrNotMember
	}

	return err
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func months(s models.Subscription) *int {
	if s.Period != subscription.Months {
		return nil
	}

	return &s.Months
}

// iconStatus is the icon status a subscription starts with: pending when
// it has a website, else none.
func iconStatus(website string) *string {
	if website == "" {
		return nil
	}

	return nullable(models.IconPending)
}

// Insert stores a new subscription in its household (s.HouseholdID), with
// its icon pending when it has a website. s.ID must be set. An owner
// outside the household is ErrNotMember.
func (r *Repository) Insert(ctx context.Context, s models.Subscription) error {
	if err := checkMember(ctx, r.db, s.HouseholdID, s.OwnerID); err != nil {
		return err
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO subscriptions (id, household_id, owner_id, added_by, name, amount, currency, period, months, anchor_on, next_due_on,
			website, icon_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		s.ID, s.HouseholdID, s.OwnerID, s.AddedBy, s.Name, s.Amount, s.Currency, s.Period, months(s), date(s.AnchorOn), date(s.NextDueOn),
		nullable(s.Website), iconStatus(s.Website))

	return notMember(err)
}

// date is a date column's value for t.
func date(t time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

// Update stores s's owner, name, amount, currency, period, anchor, next
// charge and website. A changed website drops the icon and makes a new
// one pending (none without a website); the old icon's key is returned,
// to delete its file. An unknown subscription is
// repositories.ErrNotFound, an owner outside the household ErrNotMember.
func (r *Repository) Update(ctx context.Context, s models.Subscription) (oldIcon string, err error) {
	err = repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var website, key string
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(website, ''), COALESCE(icon_key, '') FROM subscriptions WHERE id = $1 AND household_id = $2 FOR UPDATE`,
			s.ID, s.HouseholdID).Scan(&website, &key); err != nil {
			return repositories.NotFound(err)
		}

		if err := checkMember(ctx, tx, s.HouseholdID, s.OwnerID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE subscriptions SET owner_id = $3, name = $4, amount = $5, currency = $6, period = $7, months = $8, anchor_on = $9,
				next_due_on = $10
			WHERE id = $1 AND household_id = $2`,
			s.ID, s.HouseholdID, s.OwnerID, s.Name, s.Amount, s.Currency, s.Period, months(s), date(s.AnchorOn), date(s.NextDueOn)); err != nil {
			return err
		}

		if website == s.Website {
			return nil
		}

		oldIcon = key
		_, err := tx.Exec(ctx, `
			UPDATE subscriptions SET website = $2, icon_status = $3, icon_key = NULL, icon_fetched_at = NULL WHERE id = $1`,
			s.ID, nullable(s.Website), iconStatus(s.Website))

		return err
	})

	return oldIcon, notMember(err)
}

// Cancel stops charging one of the household's subscriptions. An unknown
// one is repositories.ErrNotFound, one already cancelled ErrCancelled.
func (r *Repository) Cancel(ctx context.Context, householdID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE subscriptions SET cancelled_at = now() WHERE id = $1 AND household_id = $2 AND cancelled_at IS NULL`, id, householdID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return r.missing(ctx, householdID, id, ErrCancelled)
	}

	return nil
}

// Resume charges a cancelled subscription again, from next on. An unknown
// one is repositories.ErrNotFound, one that isn't cancelled ErrActive.
func (r *Repository) Resume(ctx context.Context, householdID, id pgtype.UUID, next time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE subscriptions SET cancelled_at = NULL, anchor_on = $3, next_due_on = $3
		WHERE id = $1 AND household_id = $2 AND cancelled_at IS NOT NULL`, id, householdID, date(next))
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return r.missing(ctx, householdID, id, ErrActive)
	}

	return nil
}

// missing tells why a conditional update changed nothing: the
// subscription isn't the household's (repositories.ErrNotFound), or it
// was in the wrong state (wrong).
func (r *Repository) missing(ctx context.Context, householdID, id pgtype.UUID, wrong error) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subscriptions WHERE id = $1 AND household_id = $2)`,
		id, householdID).Scan(&exists); err != nil {
		return err
	}

	if !exists {
		return repositories.ErrNotFound
	}

	return wrong
}

// Delete removes one of the household's subscriptions; the expenses its
// charges became stay, no longer linked to it. It returns the key of its
// icon, to delete the file. An unknown one is repositories.ErrNotFound.
func (r *Repository) Delete(ctx context.Context, householdID, id pgtype.UUID) (icon string, err error) {
	err = r.db.QueryRow(ctx, `
		DELETE FROM subscriptions WHERE id = $1 AND household_id = $2 RETURNING COALESCE(icon_key, '')`, id, householdID).Scan(&icon)

	return icon, repositories.NotFound(err)
}

// DueIDs returns the active subscriptions, of every household, with a
// charge due on or before today.
func (r *Repository) DueIDs(ctx context.Context, today time.Time) ([]pgtype.UUID, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id FROM subscriptions WHERE cancelled_at IS NULL AND next_due_on <= $1 ORDER BY next_due_on, id`, date(today))
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
}

// Charge makes the charges of a subscription that are due on or before
// today into expenses of its owner, and moves its next charge past
// today. Each expense is issued at noon on its date in loc, with one
// item (subscription.Label) in the household's Pretplate category, or
// none when the household deleted it; nobody added it. A cancelled
// subscription, or one with nothing due, is left alone. It returns how
// many expenses it made. The row is locked while charging, and each date
// is charged once, so running it twice at once is safe.
func (r *Repository) Charge(ctx context.Context, id pgtype.UUID, today time.Time, loc *time.Location) (int, error) {
	made := 0
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		made = 0
		s, err := scan(tx.QueryRow(ctx, `
			SELECT `+columns+` FROM subscriptions s
			WHERE s.id = $1 AND s.cancelled_at IS NULL AND s.next_due_on <= $2 FOR UPDATE`, id, date(today)))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}

		if err != nil {
			return err
		}

		period := subscription.Period{Kind: s.Period, N: s.Months}
		due, next := subscription.Due(period, s.AnchorOn, s.NextDueOn, today)

		var category pgtype.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM categories WHERE household_id = $1 AND code = $2`,
			s.HouseholdID, taxonomy.Subscriptions).Scan(&category)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		for _, d := range due {
			expense := models.NewID()
			tag, err := tx.Exec(ctx, `
				INSERT INTO expenses (id, owner_id, household_id, issued_at, total, currency, merchant, subscription_id, subscription_due_on)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (subscription_id, subscription_due_on) DO NOTHING`,
				expense, s.OwnerID, s.HouseholdID, time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, loc),
				s.Amount, s.Currency, s.Name, s.ID, date(d))
			if err != nil {
				return err
			}

			if tag.RowsAffected() == 0 {
				continue
			}

			if _, err := tx.Exec(ctx, `
				INSERT INTO expense_items (id, expense_id, owner_id, household_id, category_id, name, quantity, total, category_source)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				models.NewID(), expense, s.OwnerID, s.HouseholdID, category, subscription.Label(period, d),
				models.Quantity(1000), s.Amount, string(models.CategoryByUser)); err != nil {
				return err
			}

			made++
		}

		_, err = tx.Exec(ctx, `UPDATE subscriptions SET next_due_on = $2 WHERE id = $1`, s.ID, date(next))

		return err
	})

	return made, err
}

// PendingIcon returns a subscription whose icon is still to be fetched,
// the longest waiting first; false when there is none.
func (r *Repository) PendingIcon(ctx context.Context) (models.Subscription, bool, error) {
	s, err := scan(r.db.QueryRow(ctx, `
		SELECT `+columns+` FROM subscriptions s WHERE s.icon_status = 'pending' ORDER BY s.id LIMIT 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return s, false, nil
	}

	return s, err == nil, err
}

// SetIcon records how fetching a subscription's icon from website went:
// stored under key, or failed when key is "". It changes nothing, and
// returns false, unless the subscription still has that website and its
// icon is still pending: the user changed or removed it meanwhile (the
// caller then deletes key's file).
func (r *Repository) SetIcon(ctx context.Context, id pgtype.UUID, website, key string) (bool, error) {
	status := models.IconReady
	if key == "" {
		status = models.IconFailed
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE subscriptions SET icon_status = $3, icon_key = $4, icon_fetched_at = now()
		WHERE id = $1 AND website = $2 AND icon_status = 'pending'`, id, website, status, nullable(key))
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() == 1, nil
}
