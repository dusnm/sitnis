// Package rates stores the NBS middle exchange rate lists.
package rates

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Repository reads and writes exchange_rate_lists and exchange_rates.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Save stores a list, replacing a stored one for the same date. A valid
// day is the one the NBS was asked for, which list is the answer for (an
// earlier list on a weekend or holiday): it is recorded, so Uncovered
// leaves it out. daily marks the day's own fetch, which sets fetched_at
// (see LastFetched); a past day's (a backfill) leaves it, or sets
// -infinity on a new list.
func (r *Repository) Save(ctx context.Context, list models.RateList, day time.Time, daily bool) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var id pgtype.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO exchange_rate_lists (id, list_date, nbs_no, fetched_at)
			VALUES ($1, $2, $3, CASE WHEN $4 THEN now() ELSE '-infinity' END)
			ON CONFLICT (list_date) DO UPDATE SET nbs_no = EXCLUDED.nbs_no,
				fetched_at = CASE WHEN $4 THEN now() ELSE exchange_rate_lists.fetched_at END
			RETURNING id`, models.NewID(), list.Date, list.No, daily).Scan(&id)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM exchange_rates WHERE list_id = $1`, id); err != nil {
			return err
		}

		rows := make([][]any, 0, len(list.Rates))
		for cur, rate := range list.Rates {
			rows = append(rows, []any{id, cur, rate.Unit, rate.Middle.FloatString(6)})
		}

		_, err = tx.CopyFrom(ctx, pgx.Identifier{"exchange_rates"}, []string{"list_id", "currency", "unit", "middle"}, pgx.CopyFromRows(rows))
		if err != nil || day.IsZero() {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO exchange_rate_days (day, list_date) VALUES ($1, $2)
			ON CONFLICT (day) DO UPDATE SET list_date = EXCLUDED.list_date`, day.Format(time.DateOnly), list.Date)

		return err
	})
}

// Uncovered lists, newest first and at most limit, the days before
// before that spending counts on (expenses' issue dates and
// installments' due dates, in Belgrade) whose list in effect isn't known:
// no list is dated that day and the NBS wasn't asked for it.
func (r *Repository) Uncovered(ctx context.Context, before time.Time, limit int) ([]time.Time, error) {
	rows, err := r.db.Query(ctx, `
		WITH needed AS (
			SELECT (issued_at AT TIME ZONE 'Europe/Belgrade')::date AS day FROM expenses
			UNION
			SELECT due_on FROM expense_installments
		)
		SELECT n.day FROM needed n
		WHERE n.day < $1
			AND NOT EXISTS (SELECT 1 FROM exchange_rate_lists l WHERE l.list_date = n.day)
			AND NOT EXISTS (SELECT 1 FROM exchange_rate_days d WHERE d.day = n.day)
		ORDER BY n.day DESC
		LIMIT $2`, before.Format(time.DateOnly), limit)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (time.Time, error) {
		var d pgtype.Date
		err := row.Scan(&d)
		return d.Time, err
	})
}

// Latest returns the newest list dated on or before day, or
// repositories.ErrNotFound.
func (r *Repository) Latest(ctx context.Context, day time.Time) (models.RateList, error) {
	return r.one(ctx, `
		SELECT id, list_date, nbs_no FROM exchange_rate_lists
		WHERE list_date <= $1 ORDER BY list_date DESC LIMIT 1`, day.Format(time.DateOnly))
}

// Earliest returns the oldest list stored, or repositories.ErrNotFound.
func (r *Repository) Earliest(ctx context.Context) (models.RateList, error) {
	return r.one(ctx, `SELECT id, list_date, nbs_no FROM exchange_rate_lists ORDER BY list_date LIMIT 1`)
}

// one reads the list sql selects (id, list_date, nbs_no) with its rates.
func (r *Repository) one(ctx context.Context, sql string, args ...any) (models.RateList, error) {
	var id pgtype.UUID
	list := models.RateList{Rates: map[string]models.Rate{}}
	err := r.db.QueryRow(ctx, sql, args...).Scan(&id, &list.Date, &list.No)
	if err != nil {
		return models.RateList{}, repositories.NotFound(err)
	}

	rows, err := r.db.Query(ctx, `SELECT currency, unit, middle::text FROM exchange_rates WHERE list_id = $1`, id)
	if err != nil {
		return models.RateList{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var cur, middle string
		var unit int
		if err := rows.Scan(&cur, &unit, &middle); err != nil {
			return models.RateList{}, err
		}

		m, ok := new(big.Rat).SetString(middle)
		if !ok {
			return models.RateList{}, fmt.Errorf("rates: stored rate %q for %s", middle, cur)
		}

		list.Rates[cur] = models.Rate{Unit: unit, Middle: m}
	}

	return list, rows.Err()
}

// LastFetched is when a day's own list was last fetched (fetched_at, set
// by a daily Save), the zero time when only past days' were, or
// repositories.ErrNotFound when no list is stored.
func (r *Repository) LastFetched(ctx context.Context) (time.Time, error) {
	var at pgtype.Timestamptz
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT max(fetched_at) FILTER (WHERE fetched_at > '-infinity'), count(*)::int
		FROM exchange_rate_lists`).Scan(&at, &n)
	if err != nil {
		return time.Time{}, err
	}

	if n == 0 {
		return time.Time{}, repositories.ErrNotFound
	}

	if !at.Valid {
		return time.Time{}, nil
	}

	return at.Time, nil
}
