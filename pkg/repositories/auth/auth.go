// Package auth stores user credentials: Argon2id password hashes with
// their salt and parameters, and encrypted TOTP keys.
package auth

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Repository reads and writes the auth table (one row per user). Create a
// user and their credentials in one transaction (repositories.InTx).
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Insert stores a new user's credentials.
func (r *Repository) Insert(ctx context.Context, a models.Auth) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO auth (user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		a.UserID, a.PasswordHash, a.PasswordSalt, a.Argon2.Time, a.Argon2.Memory, a.Argon2.Threads)

	return err
}

// Get returns a user's credentials, or repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, userID pgtype.UUID) (models.Auth, error) {
	var a models.Auth
	var alg pgtype.Text

	err := r.db.QueryRow(ctx, `
		SELECT user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads,
		       totp_key, totp_algorithm, totp_last_step
		FROM auth WHERE user_id = $1`, userID).
		Scan(&a.UserID, &a.PasswordHash, &a.PasswordSalt, &a.Argon2.Time, &a.Argon2.Memory, &a.Argon2.Threads,
			&a.TOTPKey, &alg, &a.TOTPLastStep)
	if err != nil {
		return models.Auth{}, repositories.NotFound(err)
	}

	a.TOTPAlgorithm = alg.String

	return a, nil
}

// SetPassword replaces the password hash, salt and parameters, e.g. on a
// password change or a rehash with new parameters.
func (r *Repository) SetPassword(ctx context.Context, userID pgtype.UUID, hash, salt []byte, p models.Argon2Params) error {
	return exactlyOne(r.db.Exec(ctx, `
		UPDATE auth SET password_hash = $2, password_salt = $3, argon2_time = $4, argon2_memory = $5, argon2_threads = $6
		WHERE user_id = $1`,
		userID, hash, salt, p.Time, p.Memory, p.Threads))
}

// SetTOTP stores the sealed TOTP key and its algorithm and forgets the
// last used step. A nil key turns TOTP off.
func (r *Repository) SetTOTP(ctx context.Context, userID pgtype.UUID, sealedKey []byte, algorithm string) error {
	var alg pgtype.Text
	if sealedKey != nil {
		alg = pgtype.Text{String: algorithm, Valid: true}
	}

	return exactlyOne(r.db.Exec(ctx, `
		UPDATE auth SET totp_key = $2, totp_algorithm = $3, totp_last_step = NULL
		WHERE user_id = $1`,
		userID, sealedKey, alg))
}

// UseTOTPStep records step as used. It reports false when step (or a later
// one) was already used: the code is a replay and must be rejected.
func (r *Repository) UseTOTPStep(ctx context.Context, userID pgtype.UUID, step int64) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE auth SET totp_last_step = $2
		WHERE user_id = $1 AND (totp_last_step IS NULL OR totp_last_step < $2)`,
		userID, step)
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() == 1, nil
}

func exactlyOne(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}
