// Package invites stores registration invites.
package invites

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

var (
	// ErrExhausted means the user has issued all their invites.
	ErrExhausted = errors.New("no invites left")
	// ErrUsed means the invite was already used, so it can't be revoked.
	ErrUsed = errors.New("invite already used")
	// ErrInvalid means a code is unknown, used or revoked.
	ErrInvalid = errors.New("invalid invite")
)

// counted are a creator's invites that count against their limit: all but
// those revoked before use.
const counted = `created_by = $1 AND NOT (revoked_at IS NOT NULL AND used_at IS NULL)`

// Repository reads and writes registration_invites.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Create stores an invite by createdBy, or a creator-less one (invalid
// createdBy, for `sitnis invite`) that no limit applies to.
// ErrExhausted when the creator has none left.
func (r *Repository) Create(ctx context.Context, createdBy pgtype.UUID, codeHash []byte) (models.Invite, error) {
	inv := models.Invite{ID: models.NewID(), CreatedBy: createdBy}

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if createdBy.Valid {
			// One creator at a time, so concurrent requests can't pass the
			// limit together.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, createdBy); err != nil {
				return err
			}

			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM registration_invites WHERE `+counted, createdBy).Scan(&n); err != nil {
				return err
			}

			if n >= models.InvitesPerUser {
				return ErrExhausted
			}
		}

		return tx.QueryRow(ctx, `
			INSERT INTO registration_invites (id, code_hash, created_by) VALUES ($1, $2, $3)
			RETURNING created_at`, inv.ID, codeHash, createdBy).Scan(&inv.CreatedAt)
	})

	return inv, err
}

// Left is how many invites the user may still issue.
func (r *Repository) Left(ctx context.Context, userID pgtype.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT count(*) FROM registration_invites WHERE `+counted, userID).Scan(&n)

	return max(0, models.InvitesPerUser-n), err
}

// List returns the user's invites, newest first, with who used them.
func (r *Repository) List(ctx context.Context, userID pgtype.UUID) ([]models.Invite, error) {
	rows, err := r.db.Query(ctx, `
		SELECT i.id, i.created_at, i.used_by, COALESCE(u.display_name, ''), i.used_at, i.revoked_at
		FROM registration_invites i LEFT JOIN users u ON u.id = i.used_by
		WHERE i.created_by = $1
		ORDER BY i.created_at DESC, i.id DESC`, userID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Invite, error) {
		inv := models.Invite{CreatedBy: userID}
		var used, revoked pgtype.Timestamptz
		err := row.Scan(&inv.ID, &inv.CreatedAt, &inv.UsedBy, &inv.UsedByName, &used, &revoked)
		inv.UsedAt, inv.RevokedAt = used.Time, revoked.Time

		return inv, err
	})
}

// Revoke revokes one of the user's unused invites, giving it back.
// Revoking a revoked one is a no-op; ErrUsed if it was used;
// repositories.ErrNotFound if it isn't theirs.
func (r *Repository) Revoke(ctx context.Context, userID, id pgtype.UUID) error {
	var used, revoked pgtype.Timestamptz
	err := r.db.QueryRow(ctx, `
		UPDATE registration_invites SET revoked_at = COALESCE(revoked_at, now())
		WHERE id = $1 AND created_by = $2 AND used_at IS NULL
		RETURNING used_at, revoked_at`, id, userID).Scan(&used, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM registration_invites WHERE id = $1 AND created_by = $2)`, id, userID).Scan(&exists); err != nil {
			return err
		}

		if exists {
			return ErrUsed
		}

		return repositories.ErrNotFound
	}

	return err
}

// Inviter returns the display name of whoever made a usable invite ("" for
// one made with `sitnis invite`), or ErrInvalid.
func (r *Repository) Inviter(ctx context.Context, codeHash []byte) (string, error) {
	var name pgtype.Text
	err := r.db.QueryRow(ctx, `
		SELECT u.display_name FROM registration_invites i LEFT JOIN users u ON u.id = i.created_by
		WHERE i.code_hash = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL`, codeHash).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalid
	}

	return name.String, err
}

// Use marks a usable invite used by userID, inside the transaction that
// creates the user; ErrInvalid if it is unknown, used or revoked.
func Use(ctx context.Context, tx pgx.Tx, codeHash []byte, userID pgtype.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE registration_invites SET used_by = $2, used_at = now()
		WHERE code_hash = $1 AND used_at IS NULL AND revoked_at IS NULL`, codeHash, userID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() != 1 {
		return ErrInvalid
	}

	return nil
}
