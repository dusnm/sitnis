// Package companies stores the business register's companies and which
// company each receipt seller was matched to.
package companies

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/repositories"
	"sitnis/pkg/shops"
)

// minSimilarity is the least trigram similarity of a name match.
const minSimilarity = 0.6

// Repository reads and writes companies and shop_activities.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Replace replaces every company with the register's, keyed by
// shops.NameKey, and clears the seller matches made against the old ones,
// in one transaction. Companies whose name keys to nothing are left out.
func (r *Repository) Replace(ctx context.Context, list []shops.Company) (int, error) {
	rows := make([][]any, 0, len(list))
	for _, c := range list {
		key := shops.NameKey(c.Name)
		if key == "" {
			continue
		}

		rows = append(rows, []any{c.MB, c.Name, key, nullable(c.Municipality), nullable(c.Activity)})
	}

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `TRUNCATE companies, shop_activities`); err != nil {
			return err
		}

		_, err := tx.CopyFrom(ctx, pgx.Identifier{"companies"},
			[]string{"mb", "name", "name_key", "municipality", "activity"}, pgx.CopyFromRows(rows))

		return err
	})

	return len(rows), err
}

// Candidates returns the companies a seller's name key may be: those with
// exactly that key (similarity 1), or else the most similar names at or
// above minSimilarity, best first.
func (r *Repository) Candidates(ctx context.Context, key string) ([]shops.Candidate, error) {
	var out []shops.Candidate

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT mb, COALESCE(activity, ''), 1.0::float8 FROM companies WHERE name_key = $1 LIMIT 20`, key)
		if err != nil {
			return err
		}

		if out, err = collect(rows); err != nil || len(out) > 0 {
			return err
		}

		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL pg_trgm.similarity_threshold = %v`, minSimilarity)); err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `
			SELECT mb, COALESCE(activity, ''), similarity(name_key, $1)::float8 AS sim
			FROM companies WHERE name_key % $1
			ORDER BY sim DESC LIMIT 10`, key)
		if err != nil {
			return err
		}

		out, err = collect(rows)

		return err
	})

	return out, err
}

func collect(rows pgx.Rows) ([]shops.Candidate, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (shops.Candidate, error) {
		var c shops.Candidate
		err := row.Scan(&c.MB, &c.Activity, &c.Similarity)

		return c, err
	})
}

// Cached returns a seller's earlier match: the activity ("" when no
// company matched) and whether it was resolved at all.
func (r *Repository) Cached(ctx context.Context, taxID string) (activity string, found bool, err error) {
	var act pgtype.Text
	err = r.db.QueryRow(ctx, `SELECT activity FROM shop_activities WHERE tax_id = $1`, taxID).Scan(&act)
	if err != nil {
		if err := repositories.NotFound(err); err == repositories.ErrNotFound {
			return "", false, nil
		}

		return "", false, err
	}

	return act.String, true, nil
}

// Cache records a seller's match; mb "" records that none matched.
func (r *Repository) Cache(ctx context.Context, taxID, mb, activity string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO shop_activities (tax_id, mb, activity, resolved_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tax_id) DO UPDATE SET mb = EXCLUDED.mb, activity = EXCLUDED.activity, resolved_at = EXCLUDED.resolved_at`,
		taxID, nullable(mb), nullable(activity), time.Now())

	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}

	return s
}
