// Package categories stores spending categories. A household's members
// share its categories.
package categories

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/taxonomy"
)

// Repository reads and writes the categories table.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Exists reports whether the household has a category with id.
func (r *Repository) Exists(ctx context.Context, householdID, id pgtype.UUID) (bool, error) {
	var found bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE id = $1 AND household_id = $2)`, id, householdID).Scan(&found)

	return found, err
}

// List returns the household's categories: the coded ones in code order,
// then the household's own by name.
func (r *Repository) List(ctx context.Context, householdID pgtype.UUID) ([]models.Category, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, household_id, name, COALESCE(code, 0) FROM categories
		WHERE household_id = $1
		ORDER BY code NULLS LAST, name`, householdID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Category, error) {
		var c models.Category
		var code int16
		err := row.Scan(&c.ID, &c.HouseholdID, &c.Name, &code)
		c.Code = int(code)

		return c, err
	})
}

// Default is one of the categories a new household starts with.
type Default struct {
	Name string
	// Code is the government category it stands for; 0 for none.
	Code int
}

// Defaults are the categories a new household starts with: every
// category of the taxonomy (the 25 government ones and sitnis's own), so
// items can be categorized automatically from day one, and Ostalo for the
// rest. Members can rename them; the codes stay.
var Defaults = func() []Default {
	d := make([]Default, 0, len(taxonomy.All)+1)
	for _, c := range taxonomy.All {
		d = append(d, Default{Name: c.Name, Code: c.Code})
	}

	return append(d, Default{Name: "Ostalo"})
}()

// InsertDefaults gives a new household the default categories.
func (r *Repository) InsertDefaults(ctx context.Context, householdID pgtype.UUID) error {
	for _, d := range Defaults {
		if _, err := r.db.Exec(ctx,
			`INSERT INTO categories (id, household_id, name, code) VALUES ($1, $2, $3, NULLIF($4, 0))`,
			models.NewID(), householdID, d.Name, d.Code); err != nil {
			return err
		}
	}

	return nil
}

// ByCode maps each taxonomy code the household has a category for to that
// category.
func (r *Repository) ByCode(ctx context.Context, householdID pgtype.UUID) (map[int]pgtype.UUID, error) {
	rows, err := r.db.Query(ctx, `SELECT code, id FROM categories WHERE household_id = $1 AND code IS NOT NULL`, householdID)
	if err != nil {
		return nil, err
	}

	out := map[int]pgtype.UUID{}
	var code int16
	var id pgtype.UUID
	_, err = pgx.ForEachRow(rows, []any{&code, &id}, func() error {
		out[int(code)] = id
		return nil
	})

	return out, err
}
