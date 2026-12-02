// Package pricedownloads records what the daily price list refresh
// fetched, and keeps two servers from refreshing at once.
package pricedownloads

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/repositories"
)

// lockKey is the advisory lock a refresh holds ("sitnis prices").
const lockKey int64 = 0x7369746e69737072

// Download is what was last fetched for one source.
type Download struct {
	Source       string
	URL          string
	ETag         string
	LastModified string
	SHA256       string
	CheckedAt    time.Time
	// ImportedAt is zero until the source was imported by a refresh.
	ImportedAt time.Time
	// LastError is the last attempt's error, "" when it succeeded.
	LastError string
}

// Run counts one refresh's work.
type Run struct {
	Checked, Imported, Failed, Categorized int
}

// Repository reads and writes price_list_downloads and
// price_list_refreshes.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Get returns a source's last download, or repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, source string) (Download, error) {
	d := Download{Source: source}

	var imported pgtype.Timestamptz
	err := r.db.QueryRow(ctx, `
		SELECT url, COALESCE(etag, ''), COALESCE(last_modified, ''), COALESCE(sha256, ''),
			checked_at, imported_at, COALESCE(last_error, '')
		FROM price_list_downloads WHERE source = $1`, source).
		Scan(&d.URL, &d.ETag, &d.LastModified, &d.SHA256, &d.CheckedAt, &imported, &d.LastError)
	if err != nil {
		return Download{}, repositories.NotFound(err)
	}

	d.ImportedAt = imported.Time

	return d, nil
}

// Save stores a source's download.
func (r *Repository) Save(ctx context.Context, d Download) error {
	var imported pgtype.Timestamptz
	if !d.ImportedAt.IsZero() {
		imported = pgtype.Timestamptz{Time: d.ImportedAt, Valid: true}
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO price_list_downloads (source, url, etag, last_modified, sha256, checked_at, imported_at, last_error)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), $6, $7, NULLIF($8, ''))
		ON CONFLICT (source) DO UPDATE SET
			url = EXCLUDED.url, etag = EXCLUDED.etag, last_modified = EXCLUDED.last_modified,
			sha256 = EXCLUDED.sha256, checked_at = EXCLUDED.checked_at,
			imported_at = EXCLUDED.imported_at, last_error = EXCLUDED.last_error`,
		d.Source, d.URL, d.ETag, d.LastModified, d.SHA256, d.CheckedAt, imported, d.LastError)

	return err
}

// StartRun records that a refresh started.
func (r *Repository) StartRun(ctx context.Context, started time.Time) error {
	_, err := r.db.Exec(ctx, `INSERT INTO price_list_refreshes (started_at) VALUES ($1) ON CONFLICT DO NOTHING`, started)
	return err
}

// FinishRun records that a refresh finished, and what it did.
func (r *Repository) FinishRun(ctx context.Context, started, finished time.Time, run Run) error {
	_, err := r.db.Exec(ctx, `
		UPDATE price_list_refreshes
		SET finished_at = $2, checked = $3, imported = $4, failed = $5, categorized = $6
		WHERE started_at = $1`, started, finished, run.Checked, run.Imported, run.Failed, run.Categorized)

	return err
}

// LastFinished returns when the last refresh finished; zero if none has.
func (r *Repository) LastFinished(ctx context.Context) (time.Time, error) {
	var t pgtype.Timestamptz
	err := r.db.QueryRow(ctx, `SELECT max(finished_at) FROM price_list_refreshes`).Scan(&t)

	return t.Time, err
}

// Locker holds the refresh's advisory lock on a connection of its own.
type Locker struct {
	pool *pgxpool.Pool
}

// NewLocker creates a locker.
func NewLocker(pool *pgxpool.Pool) *Locker {
	return &Locker{pool: pool}
}

// TryLock takes the refresh lock if no other server holds it. Call
// release when done (it is a no-op when ok is false).
func (l *Locker) TryLock(ctx context.Context) (release func(), ok bool, err error) {
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return func() {}, false, err
	}

	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&ok); err != nil || !ok {
		conn.Release()
		return func() {}, false, err
	}

	return func() {
		// Unlock on a fresh context: the run's may be cancelled.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, lockKey); err != nil {
			// The lock lives as long as the connection: drop it.
			_ = conn.Conn().Close(ctx)
		}

		conn.Release()
	}, true, nil
}
