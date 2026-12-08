// Package dataexports stores the copies of their personal data users ask
// for (GDPR / ZZPL access and portability), and reads that data for the
// worker that compiles them (see data.go).
package dataexports

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// ErrTooSoon means the user asked for an export less than the interval
// after their previous one.
var ErrTooSoon = errors.New("data export requested too soon")

// Repository reads and writes data_exports, and reads the data an export
// holds.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

const columns = `id, user_id, status, storage_key, size, requested_at, ready_at, expires_at, error`

func scan(row pgx.Row) (models.DataExport, error) {
	var e models.DataExport
	var key, msg pgtype.Text
	var size pgtype.Int8
	var ready, expires pgtype.Timestamptz
	err := row.Scan(&e.ID, &e.UserID, &e.Status, &key, &size, &e.RequestedAt, &ready, &expires, &msg)
	e.StorageKey, e.Size, e.ReadyAt, e.ExpiresAt, e.Error = key.String, size.Int64, ready.Time, expires.Time, msg.String

	return e, err
}

func collect(rows pgx.Rows, err error) ([]models.DataExport, error) {
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.DataExport, error) { return scan(row) })
}

// Request asks for an export of the user's data: it returns the pending
// one if there is one (created false), or a new pending one. A request
// less than interval after the user's previous one that didn't fail is
// ErrTooSoon.
func (r *Repository) Request(ctx context.Context, userID pgtype.UUID, interval time.Duration) (e models.DataExport, created bool, err error) {
	err = repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		// Requests by one user wait for each other here.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}

		var err error
		e, err = scan(tx.QueryRow(ctx, `
			SELECT `+columns+` FROM data_exports WHERE user_id = $1 AND status = 'pending'`, userID))
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		var recent bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM data_exports
				WHERE user_id = $1 AND status <> 'failed' AND requested_at > now() - make_interval(secs => $2))`,
			userID, interval.Seconds()).Scan(&recent); err != nil {
			return err
		}
		if recent {
			return ErrTooSoon
		}

		e, err = scan(tx.QueryRow(ctx, `
			INSERT INTO data_exports (user_id) VALUES ($1) RETURNING `+columns, userID))
		created = err == nil

		return err
	})

	return e, created, err
}

// List returns the user's exports, newest first.
func (r *Repository) List(ctx context.Context, userID pgtype.UUID) ([]models.DataExport, error) {
	return collect(r.db.Query(ctx, `
		SELECT `+columns+` FROM data_exports WHERE user_id = $1 ORDER BY requested_at DESC, id DESC`, userID))
}

// Get returns one of the user's exports, or repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, userID, id pgtype.UUID) (models.DataExport, error) {
	e, err := scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM data_exports WHERE id = $1 AND user_id = $2`, id, userID))
	return e, repositories.NotFound(err)
}

// Built is what building an export made: its file in storage.
type Built struct {
	StorageKey string
	Size       int64
}

// Claim takes the oldest pending export no one else is building and
// builds it with build, holding its row locked meanwhile, so two servers
// never build the same one. When build succeeds the export is ready (it
// expires ttl later); when it fails, it is failed with the error. Claim
// returns the export as it ends up, and false when none was pending. An
// error from build is recorded, not returned; one returned means the
// outcome wasn't recorded (the export stays pending, to be tried again).
func (r *Repository) Claim(ctx context.Context, ttl time.Duration, build func(ctx context.Context, e models.DataExport) (Built, error)) (models.DataExport, bool, error) {
	var e models.DataExport
	var found bool
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var err error
		e, err = scan(tx.QueryRow(ctx, `
			SELECT `+columns+` FROM data_exports WHERE status = 'pending'
			ORDER BY requested_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		found = true

		b, berr := build(ctx, e)
		if berr != nil {
			e, err = scan(tx.QueryRow(ctx, `
				UPDATE data_exports SET status = 'failed', error = $2 WHERE id = $1 RETURNING `+columns, e.ID, berr.Error()))
			return err
		}

		e, err = scan(tx.QueryRow(ctx, `
			UPDATE data_exports SET status = 'ready', storage_key = $2, size = $3, ready_at = now(),
				expires_at = now() + make_interval(secs => $4), error = NULL
			WHERE id = $1 RETURNING `+columns, e.ID, b.StorageKey, b.Size, ttl.Seconds()))

		return err
	})

	return e, found, err
}

// Purge deletes the exports that expired before now (with their
// notifications), and failed ones requested more than ttl ago, and
// returns the storage keys of their files so those can be deleted too.
func (r *Repository) Purge(ctx context.Context, ttl time.Duration) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		DELETE FROM data_exports
		WHERE (status = 'ready' AND expires_at <= now())
		   OR (status = 'failed' AND requested_at <= now() - make_interval(secs => $1))
		RETURNING COALESCE(storage_key, '')`, ttl.Seconds())
	if err != nil {
		return nil, err
	}

	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}

	out := keys[:0]
	for _, k := range keys {
		if k != "" {
			out = append(out, k)
		}
	}

	return out, nil
}
