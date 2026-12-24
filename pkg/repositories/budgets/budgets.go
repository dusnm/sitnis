// Package budgets stores households' budgets and their split by category
// group.
package budgets

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Repository reads and writes budgets and budget_groups.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Get returns the household's budget, with its shares as stored (of the
// groups that still exist); repositories.ErrNotFound when it has none.
func (r *Repository) Get(ctx context.Context, householdID pgtype.UUID) (models.Budget, error) {
	b := models.Budget{HouseholdID: householdID}
	var start int16
	err := r.db.QueryRow(ctx, `
		SELECT amount, currency, start_day, advanced, updated_at FROM budgets WHERE household_id = $1`, householdID).
		Scan(&b.Amount, &b.Currency, &start, &b.Advanced, &b.UpdatedAt)
	if err != nil {
		return models.Budget{}, repositories.NotFound(err)
	}

	b.StartDay = int(start)
	b.Shares, err = r.shares(ctx, householdID)

	return b, err
}

func (r *Repository) shares(ctx context.Context, householdID pgtype.UUID) ([]models.BudgetShare, error) {
	rows, err := r.db.Query(ctx, `
		SELECT group_id, share, locked FROM budget_groups WHERE household_id = $1 ORDER BY group_id`, householdID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.BudgetShare, error) {
		var s models.BudgetShare
		var share int32
		err := row.Scan(&s.GroupID, &share, &s.Locked)
		s.Share = int(share)

		return s, err
	})
}

// Put creates or replaces the household's budget. Its shares replace the
// stored ones when given; nil keeps them. A share of another household's
// group gives repositories.ErrNotFound.
func (r *Repository) Put(ctx context.Context, b models.Budget) (models.Budget, error) {
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO budgets (household_id, amount, currency, start_day, advanced) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (household_id) DO UPDATE
			SET amount = EXCLUDED.amount, currency = EXCLUDED.currency, start_day = EXCLUDED.start_day,
				advanced = EXCLUDED.advanced, updated_at = now()`,
			b.HouseholdID, b.Amount, b.Currency, int16(b.StartDay), b.Advanced); err != nil {
			return err
		}

		if b.Shares == nil {
			return nil
		}

		if _, err := tx.Exec(ctx, `DELETE FROM budget_groups WHERE household_id = $1`, b.HouseholdID); err != nil {
			return err
		}

		for _, s := range b.Shares {
			if _, err := tx.Exec(ctx, `
				INSERT INTO budget_groups (household_id, group_id, share, locked) VALUES ($1, $2, $3, $4)`,
				b.HouseholdID, s.GroupID, int32(s.Share), s.Locked); err != nil {
				if repositories.IsForeignKeyViolation(err, "budget_groups_group_id_household_id_fkey") {
					return repositories.ErrNotFound
				}

				return err
			}
		}

		return nil
	})
	if err != nil {
		return models.Budget{}, err
	}

	return r.Get(ctx, b.HouseholdID)
}

// Delete removes the household's budget and its split;
// repositories.ErrNotFound when it has none.
func (r *Repository) Delete(ctx context.Context, householdID pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM budgets WHERE household_id = $1`, householdID)
	switch {
	case err != nil:
		return err
	case tag.RowsAffected() == 0:
		return repositories.ErrNotFound
	}

	return nil
}
