// Package accounts creates new accounts: the user, their credentials and
// their personal household with its default categories, in one
// transaction.
package accounts

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	authrepo "sitnis/pkg/repositories/auth"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/repositories/invites"
	"sitnis/pkg/repositories/users"
)

// Repository creates accounts.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Create stores the user, their credentials and their personal household
// (with the default categories), and uses up the registration invite with
// inviteHash, or nothing. It returns users.ErrEmailTaken when the email is
// in use and invites.ErrInvalid when the invite is unknown, used or
// revoked.
func (r *Repository) Create(ctx context.Context, u models.User, a models.Auth, inviteHash []byte) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if err := users.New(tx).Insert(ctx, u); err != nil {
			return err
		}

		if err := invites.Use(ctx, tx, inviteHash, u.ID); err != nil {
			return err
		}

		if err := authrepo.New(tx).Insert(ctx, a); err != nil {
			return err
		}

		_, err := households.CreatePersonal(ctx, tx, u.ID, u.DisplayName)

		return err
	})
}

// Upsert creates or resets an account with a fixed ID (development seeds):
// the user's email (marked verified) and display name, all credentials (any TOTP replay
// state is cleared), and a personal household if the user has none. It
// returns users.ErrEmailTaken when another user has the email.
func (r *Repository) Upsert(ctx context.Context, u models.User, a models.Auth) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, display_name, email_verified_at) VALUES ($1, $2, $3, now())
			ON CONFLICT (id) DO UPDATE SET email = excluded.email, display_name = excluded.display_name,
				email_verified_at = coalesce(users.email_verified_at, now())`,
			u.ID, u.Email, u.DisplayName)
		if repositories.IsUniqueViolation(err, "users_email_key") {
			return users.ErrEmailTaken
		}

		if err != nil {
			return err
		}

		var alg pgtype.Text
		if a.TOTPKey != nil {
			alg = pgtype.Text{String: a.TOTPAlgorithm, Valid: true}
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO auth (user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads, totp_key, totp_algorithm)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (user_id) DO UPDATE SET
				password_hash = excluded.password_hash, password_salt = excluded.password_salt,
				argon2_time = excluded.argon2_time, argon2_memory = excluded.argon2_memory,
				argon2_threads = excluded.argon2_threads, totp_key = excluded.totp_key,
				totp_algorithm = excluded.totp_algorithm, totp_last_step = NULL`,
			u.ID, a.PasswordHash, a.PasswordSalt, a.Argon2.Time, a.Argon2.Memory, a.Argon2.Threads, a.TOTPKey, alg)
		if err != nil {
			return err
		}

		var member bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM household_members WHERE user_id = $1)`, u.ID).Scan(&member); err != nil {
			return err
		}

		if member {
			return nil
		}

		_, err = households.CreatePersonal(ctx, tx, u.ID, u.DisplayName)

		return err
	})
}
