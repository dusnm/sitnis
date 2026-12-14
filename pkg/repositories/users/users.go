// Package users stores accounts.
package users

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/households"
)

// ErrEmailTaken means another user has the email (case-insensitively).
var ErrEmailTaken = errors.New("email already registered")

// Repository reads and writes the users table. Users own every other row,
// so these methods take the user's own ID rather than an owner ID.
// Credentials are in the auth repository.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

const columns = `id, email, display_name, photo_key, currency, secondary_currency, report_scope,
	email_verified_at, email_reports, email_security, email_household, app_reports, app_expenses, app_cheques`

func scan(row pgx.Row) (models.User, error) {
	var u models.User
	var photo, secondary pgtype.Text
	var verified pgtype.Timestamptz

	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &photo, &u.Currency, &secondary, &u.ReportScope,
		&verified, &u.EmailPrefs.Reports, &u.EmailPrefs.Security, &u.EmailPrefs.Household,
		&u.AppPrefs.Reports, &u.AppPrefs.Expenses, &u.AppPrefs.Cheques); err != nil {
		return models.User{}, repositories.NotFound(err)
	}

	if verified.Valid {
		u.EmailVerifiedAt = verified.Time
	}

	u.PhotoKey = photo.String
	u.SecondaryCurrency = secondary.String

	return u, nil
}

// Insert stores a new user, or returns ErrEmailTaken.
func (r *Repository) Insert(ctx context.Context, u models.User) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO users (id, email, display_name) VALUES ($1, $2, $3)`,
		u.ID, u.Email, u.DisplayName)
	if repositories.IsUniqueViolation(err, "users_email_key") {
		return ErrEmailTaken
	}

	return err
}

// GetByID returns a user, or repositories.ErrNotFound.
func (r *Repository) GetByID(ctx context.Context, id pgtype.UUID) (models.User, error) {
	return scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM users WHERE id = $1`, id))
}

// GetByEmail returns a user by (case-insensitive) email, or
// repositories.ErrNotFound.
func (r *Repository) GetByEmail(ctx context.Context, email string) (models.User, error) {
	return scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM users WHERE lower(email) = lower($1)`, email))
}

// SetDisplayName changes the user's display name. A personal household
// still named after the old name ("Domaćinstvo <name>") follows; a name
// someone chose is kept.
func (r *Repository) SetDisplayName(ctx context.Context, id pgtype.UUID, name string) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var old string
		if err := tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&old); err != nil {
			return repositories.NotFound(err)
		}

		if _, err := tx.Exec(ctx, `UPDATE users SET display_name = $2 WHERE id = $1`, id, name); err != nil {
			return err
		}

		_, err := tx.Exec(ctx, `
			UPDATE households h SET name = $3
			FROM household_members m
			WHERE m.user_id = $1 AND h.id = m.household_id AND h.name = $2
			  AND (SELECT count(*) FROM household_members o WHERE o.household_id = h.id) = 1`,
			id, households.PersonalName(old), households.PersonalName(name))

		return err
	})
}

// SetCurrency sets the currency the user sees amounts in. A secondary
// currency that is the same one is cleared.
func (r *Repository) SetCurrency(ctx context.Context, id pgtype.UUID, currency string) error {
	return exactlyOne(r.db.Exec(ctx, `
		UPDATE users SET currency = $2,
			secondary_currency = NULLIF(secondary_currency, $2::char(3))
		WHERE id = $1`, id, currency))
}

// SetSecondaryCurrency sets the currency the app can switch amounts to, or
// clears it (""). It must not be the user's currency (the CHECK refuses
// it; the service checks first).
func (r *Repository) SetSecondaryCurrency(ctx context.Context, id pgtype.UUID, currency string) error {
	return exactlyOne(r.db.Exec(ctx, `UPDATE users SET secondary_currency = NULLIF($2, '') WHERE id = $1`, id, currency))
}

// SetReportScope sets whose expenses the user's monthly report covers.
func (r *Repository) SetReportScope(ctx context.Context, id pgtype.UUID, scope models.ReportScope) error {
	return exactlyOne(r.db.Exec(ctx, `UPDATE users SET report_scope = $2 WHERE id = $1`, id, scope))
}

// SetPhotoKey stores the key of the user's photo, or clears it (""), and
// returns the previous key ("" if none).
func (r *Repository) SetPhotoKey(ctx context.Context, id pgtype.UUID, key string) (string, error) {
	var old pgtype.Text
	err := r.db.QueryRow(ctx, `
		UPDATE users u SET photo_key = NULLIF($2, '')
		FROM (SELECT photo_key FROM users WHERE id = $1 FOR UPDATE) prev
		WHERE u.id = $1
		RETURNING prev.photo_key`, id, key).Scan(&old)

	return old.String, repositories.NotFound(err)
}

// VisiblePhotoKey returns the photo key of a user the viewer may see: the
// viewer themself or a member of their household ("" without a photo).
// repositories.ErrNotFound otherwise.
func (r *Repository) VisiblePhotoKey(ctx context.Context, userID, viewerID pgtype.UUID) (string, error) {
	var key pgtype.Text
	err := r.db.QueryRow(ctx, `
		SELECT u.photo_key FROM users u
		JOIN household_members m ON m.user_id = u.id
		JOIN household_members v ON v.household_id = m.household_id
		WHERE u.id = $1 AND v.user_id = $2`, userID, viewerID).Scan(&key)

	return key.String, repositories.NotFound(err)
}

func exactlyOne(tag interface{ RowsAffected() int64 }, err error) error {
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}
