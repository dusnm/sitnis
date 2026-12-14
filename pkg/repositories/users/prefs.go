package users

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// SetEmailPrefs sets which notification emails the user wants.
func (r *Repository) SetEmailPrefs(ctx context.Context, id pgtype.UUID, p models.EmailPrefs) error {
	return exactlyOne(r.db.Exec(ctx, `
		UPDATE users SET email_reports = $2, email_security = $3, email_household = $4
		WHERE id = $1`, id, p.Reports, p.Security, p.Household))
}

// SetAppPrefs sets which notifications reach the user's inbox.
func (r *Repository) SetAppPrefs(ctx context.Context, id pgtype.UUID, p models.AppPrefs) error {
	return exactlyOne(r.db.Exec(ctx, `
		UPDATE users SET app_reports = $2, app_expenses = $3, app_cheques = $4 WHERE id = $1`,
		id, p.Reports, p.Expenses, p.Cheques))
}

// UnsubscribeByToken turns every notification email off for the user
// whose unsubscribe token (from a mailed link) this is, and returns their
// address; repositories.ErrNotFound for an unknown token.
func (r *Repository) UnsubscribeByToken(ctx context.Context, token string) (string, error) {
	return r.setAllByToken(ctx, token, false)
}

// ResubscribeByToken turns every notification email back on, as
// UnsubscribeByToken turns them off.
func (r *Repository) ResubscribeByToken(ctx context.Context, token string) (string, error) {
	return r.setAllByToken(ctx, token, true)
}

// EmailByToken returns the address of the user whose unsubscribe token
// this is, changing nothing; repositories.ErrNotFound for an unknown
// token.
func (r *Repository) EmailByToken(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", repositories.ErrNotFound
	}

	var email string
	err := r.db.QueryRow(ctx, `SELECT email FROM users WHERE email_unsubscribe_token = $1`, token).Scan(&email)

	return email, repositories.NotFound(err)
}

func (r *Repository) setAllByToken(ctx context.Context, token string, on bool) (string, error) {
	if token == "" {
		return "", repositories.ErrNotFound
	}

	var email string
	err := r.db.QueryRow(ctx, `
		UPDATE users SET email_reports = $2, email_security = $2, email_household = $2
		WHERE email_unsubscribe_token = $1
		RETURNING email`, token, on).Scan(&email)

	return email, repositories.NotFound(err)
}
