package auth

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// EmailToken is a mailed one-time link's token (email_tokens): only its
// SHA-256 is stored.
type EmailToken struct {
	ID      pgtype.UUID
	UserID  pgtype.UUID
	Purpose models.EmailTokenPurpose
	// Hash is the SHA-256 of the token in the link.
	Hash []byte
	// Email is the address the link was sent to: the new one for an
	// address change.
	Email     string
	ExpiresAt time.Time
}

// EmailTokens reads and writes the email_tokens table.
type EmailTokens struct {
	db repositories.DBTX
}

// NewEmailTokens creates the repository.
func NewEmailTokens(db repositories.DBTX) *EmailTokens {
	return &EmailTokens{db: db}
}

// Issue stores a new token and, in the same transaction, revokes (marks
// used) the user's unused tokens of the same purpose, so only the newest
// link works. It returns the new row's ID.
func (r *EmailTokens) Issue(ctx context.Context, t EmailToken) (pgtype.UUID, error) {
	var id pgtype.UUID

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE email_tokens SET used_at = now()
			WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`,
			t.UserID, t.Purpose); err != nil {
			return err
		}

		return tx.QueryRow(ctx, `
			INSERT INTO email_tokens (user_id, purpose, token_hash, email, expires_at)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			t.UserID, t.Purpose, t.Hash, t.Email, t.ExpiresAt).Scan(&id)
	})

	return id, err
}

const tokenColumns = `id, user_id, purpose, token_hash, email, expires_at`

func scanToken(row pgx.Row) (EmailToken, error) {
	var t EmailToken
	if err := row.Scan(&t.ID, &t.UserID, &t.Purpose, &t.Hash, &t.Email, &t.ExpiresAt); err != nil {
		return EmailToken{}, repositories.NotFound(err)
	}

	return t, nil
}

// Find returns the unused, unexpired token of a purpose with the hash,
// without using it up, or repositories.ErrNotFound.
func (r *EmailTokens) Find(ctx context.Context, hash []byte, purpose models.EmailTokenPurpose) (EmailToken, error) {
	return scanToken(r.db.QueryRow(ctx, `
		SELECT `+tokenColumns+` FROM email_tokens
		WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()`,
		hash, purpose))
}

// Use marks the unused, unexpired token of a purpose with the hash used
// and returns it, or repositories.ErrNotFound. It is atomic: of two
// requests with the same link, one wins.
func (r *EmailTokens) Use(ctx context.Context, hash []byte, purpose models.EmailTokenPurpose) (EmailToken, error) {
	return scanToken(r.db.QueryRow(ctx, `
		UPDATE email_tokens SET used_at = now()
		WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()
		RETURNING `+tokenColumns,
		hash, purpose))
}
