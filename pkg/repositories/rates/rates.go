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

// Save stores a list, replacing a stored one for the same date.
func (r *Repository) Save(ctx context.Context, list models.RateList) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var id pgtype.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO exchange_rate_lists (id, list_date, nbs_no) VALUES ($1, $2, $3)
			ON CONFLICT (list_date) DO UPDATE SET nbs_no = EXCLUDED.nbs_no, fetched_at = now()
			RETURNING id`, models.NewID(), list.Date, list.No).Scan(&id)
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

		return err
	})
}

// Latest returns the newest list dated on or before day, or
// repositories.ErrNotFound.
func (r *Repository) Latest(ctx context.Context, day time.Time) (models.RateList, error) {
	var id pgtype.UUID
	list := models.RateList{Rates: map[string]models.Rate{}}
	err := r.db.QueryRow(ctx, `
		SELECT id, list_date, nbs_no FROM exchange_rate_lists
		WHERE list_date <= $1 ORDER BY list_date DESC LIMIT 1`, day.Format(time.DateOnly)).Scan(&id, &list.Date, &list.No)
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

// LastFetched is when a list was last saved (fetched_at, set on every
// save), or repositories.ErrNotFound when none was.
func (r *Repository) LastFetched(ctx context.Context) (time.Time, error) {
	var at pgtype.Timestamptz
	if err := r.db.QueryRow(ctx, `SELECT max(fetched_at) FROM exchange_rate_lists`).Scan(&at); err != nil {
		return time.Time{}, err
	}

	if !at.Valid {
		return time.Time{}, repositories.ErrNotFound
	}

	return at.Time, nil
}
