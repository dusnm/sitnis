// Package sessions stores login sessions.
package sessions

import (
	"context"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Repository reads and writes the sessions table.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

const columns = `id, user_id, token_hash, user_agent, ip, expires_at, verified, device_id`

func scan(row pgx.Row) (models.Session, error) {
	var s models.Session
	var ip *netip.Addr

	if err := row.Scan(&s.ID, &s.UserID, &s.TokenHash, &s.UserAgent, &ip, &s.ExpiresAt, &s.Verified, &s.DeviceID); err != nil {
		return models.Session{}, repositories.NotFound(err)
	}

	if ip != nil {
		s.IP = *ip
	}

	return s, nil
}

func ipArg(ip netip.Addr) *netip.Addr {
	if !ip.IsValid() {
		return nil
	}

	return &ip
}

// Insert stores a new session.
func (r *Repository) Insert(ctx context.Context, s models.Session) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, user_agent, ip, expires_at, verified, device_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		s.ID, s.UserID, s.TokenHash, s.UserAgent, ipArg(s.IP), s.ExpiresAt, s.Verified, s.DeviceID)

	return err
}

// Get returns a session, or repositories.ErrNotFound. Expired sessions are
// returned too; callers check ExpiresAt.
func (r *Repository) Get(ctx context.Context, id pgtype.UUID) (models.Session, error) {
	return scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM sessions WHERE id = $1`, id))
}

// GetWithEmail returns a session, like Get, and whether its user's email
// address is verified (users.email_verified_at), in one query: request
// authentication needs both.
func (r *Repository) GetWithEmail(ctx context.Context, id pgtype.UUID) (models.Session, bool, error) {
	var s models.Session
	var ip *netip.Addr
	var verified bool

	err := r.db.QueryRow(ctx, `
		SELECT s.id, s.user_id, s.token_hash, s.user_agent, s.ip, s.expires_at, s.verified, s.device_id,
		       u.email_verified_at IS NOT NULL
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.id = $1`, id).
		Scan(&s.ID, &s.UserID, &s.TokenHash, &s.UserAgent, &ip, &s.ExpiresAt, &s.Verified, &s.DeviceID, &verified)
	if err != nil {
		return models.Session{}, false, repositories.NotFound(err)
	}

	if ip != nil {
		s.IP = *ip
	}

	return s, verified, nil
}

// KnownDevice reports whether the user signed in on device before: another
// of their sessions (other than except) has it, or they keep interface
// settings for it (user_settings outlives sessions, which logout and the
// purge delete). Both lookups use the tables' user_id indexes.
func (r *Repository) KnownDevice(ctx context.Context, userID, device, except pgtype.UUID) (bool, error) {
	var known bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sessions WHERE user_id = $1 AND device_id = $2 AND id <> $3)
		    OR EXISTS (SELECT 1 FROM user_settings WHERE user_id = $1 AND device_id = $2)`,
		userID, device, except).Scan(&known)

	return known, err
}

// Rotate replaces a verified session's token hash, moves its expiry and
// records the client address, but only if oldHash is still current and
// the session has not expired. It reports whether the session was
// rotated.
func (r *Repository) Rotate(ctx context.Context, id pgtype.UUID, oldHash, newHash []byte, expiresAt time.Time, ip netip.Addr) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE sessions SET token_hash = $3, expires_at = $4, ip = COALESCE($5, ip)
		WHERE id = $1 AND token_hash = $2 AND expires_at > now() AND verified`,
		id, oldHash, newHash, expiresAt, ipArg(ip))
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() == 1, nil
}

// Verify marks a session that waited for its TOTP step as verified, with
// a new token hash, expiry and client address, but only if it is still
// unverified, oldHash is current and it has not expired. It reports
// whether the session was verified.
func (r *Repository) Verify(ctx context.Context, id pgtype.UUID, oldHash, newHash []byte, expiresAt time.Time, ip netip.Addr) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE sessions SET verified = true, token_hash = $3, expires_at = $4, ip = COALESCE($5, ip)
		WHERE id = $1 AND token_hash = $2 AND expires_at > now() AND NOT verified`,
		id, oldHash, newHash, expiresAt, ipArg(ip))
	if err != nil {
		return false, err
	}

	return tag.RowsAffected() == 1, nil
}

// List returns a user's verified sessions that have not expired, newest
// first. Sessions still waiting for TOTP are not listed.
func (r *Repository) List(ctx context.Context, userID pgtype.UUID) ([]models.Session, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+columns+` FROM sessions
		WHERE user_id = $1 AND expires_at > now() AND verified
		ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Session
	for rows.Next() {
		s, err := scan(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, s)
	}

	return out, rows.Err()
}

// Delete removes one of a user's sessions, or returns
// repositories.ErrNotFound.
func (r *Repository) Delete(ctx context.Context, userID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// DeleteOthers removes all of a user's sessions except keep, and returns
// how many were removed. An invalid keep removes them all.
func (r *Repository) DeleteOthers(ctx context.Context, userID, keep pgtype.UUID) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id IS DISTINCT FROM $2`, userID, keep)
	if err != nil {
		return 0, err
	}

	return tag.RowsAffected(), nil
}

// DeleteExpired removes expired sessions and returns how many.
func (r *Repository) DeleteExpired(ctx context.Context) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, err
	}

	return tag.RowsAffected(), nil
}
