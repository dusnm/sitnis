package users

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/repositories"
)

// SetEmail changes a user's address to one they proved they read (an
// address-change link), so it is marked verified too. It returns
// ErrEmailTaken when another user has the address, or
// repositories.ErrNotFound.
func (r *Repository) SetEmail(ctx context.Context, id pgtype.UUID, email string) error {
	tag, err := r.db.Exec(ctx, `UPDATE users SET email = $2, email_verified_at = now() WHERE id = $1`, id, email)
	if repositories.IsUniqueViolation(err, "users_email_key") {
		return ErrEmailTaken
	}

	return exactlyOne(tag, err)
}

// MarkVerified marks a user's address verified, if it is still email
// (case-insensitively): a link sent to an address the user has since
// changed verifies nothing. An address verified earlier keeps its time.
// It returns repositories.ErrNotFound when the user is gone or the
// address differs.
func (r *Repository) MarkVerified(ctx context.Context, id pgtype.UUID, email string) error {
	return exactlyOne(r.db.Exec(ctx, `
		UPDATE users SET email_verified_at = coalesce(email_verified_at, now())
		WHERE id = $1 AND lower(email) = lower($2)`, id, email))
}
