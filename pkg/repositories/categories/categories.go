// Package categories stores spending categories. A household's members
// share its categories.
package categories

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/taxonomy"
)

var (
	// ErrNameTaken means the household already has a category with the
	// name, ignoring case.
	ErrNameTaken = errors.New("a category with this name already exists")
	// ErrDefault means the category is one of the defaults (it has a
	// taxonomy code), which can be renamed but not deleted.
	ErrDefault = errors.New("default categories can't be deleted")
	// ErrGroupNotFound means the household has no such group.
	ErrGroupNotFound = errors.New("category group not found")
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

// GroupExists reports whether id is one of the household's category
// groups.
func (r *Repository) GroupExists(ctx context.Context, householdID, id pgtype.UUID) (bool, error) {
	var found bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM category_groups WHERE id = $1 AND household_id = $2)`, id, householdID).Scan(&found)

	return found, err
}

// List returns the household's categories with how many items each
// has: the coded ones in code order, then the household's own by name.
func (r *Repository) List(ctx context.Context, householdID pgtype.UUID) ([]models.Category, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.id, c.household_id, c.name, COALESCE(c.code, 0), COALESCE(n.items, 0), c.group_id
		FROM categories c
		LEFT JOIN (
			SELECT category_id, count(*) AS items FROM expense_items
			WHERE household_id = $1 AND category_id IS NOT NULL
			GROUP BY category_id
		) n ON n.category_id = c.id
		WHERE c.household_id = $1
		ORDER BY c.code NULLS LAST, c.name`, householdID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Category, error) {
		var c models.Category
		var code int16
		var items int64
		err := row.Scan(&c.ID, &c.HouseholdID, &c.Name, &code, &items, &c.GroupID)
		c.Code, c.Items = int(code), int(items)

		return c, err
	})
}

// nameTaken reports whether another of the household's categories (not
// except) has name, ignoring case.
func (r *Repository) nameTaken(ctx context.Context, householdID, except pgtype.UUID, name string) (bool, error) {
	var taken bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM categories
			WHERE household_id = $1 AND lower(name) = lower($2) AND ($3::uuid IS NULL OR id <> $3))`,
		householdID, name, except).Scan(&taken)

	return taken, err
}

const uniqueName = "categories_household_id_name_key"

// group returns the household's group with id, or its Ostalo when id is
// invalid; ErrGroupNotFound when it has no such group.
func (r *Repository) group(ctx context.Context, householdID, id pgtype.UUID) (pgtype.UUID, error) {
	var found pgtype.UUID
	err := r.db.QueryRow(ctx, `
		SELECT id FROM category_groups
		WHERE household_id = $1 AND (($2::uuid IS NULL AND code = $3) OR id = $2)`,
		householdID, id, taxonomy.Other).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, ErrGroupNotFound
	}

	return found, err
}

// Create adds one of the household's own categories (no code) to a group
// (Ostalo when groupID is invalid).
func (r *Repository) Create(ctx context.Context, householdID pgtype.UUID, name string, groupID pgtype.UUID) (models.Category, error) {
	if taken, err := r.nameTaken(ctx, householdID, pgtype.UUID{}, name); err != nil || taken {
		return models.Category{}, takenOr(err)
	}

	group, err := r.group(ctx, householdID, groupID)
	if err != nil {
		return models.Category{}, err
	}

	c := models.Category{ID: models.NewID(), HouseholdID: householdID, Name: name, GroupID: group}
	_, err = r.db.Exec(ctx, `INSERT INTO categories (id, household_id, name, group_id) VALUES ($1, $2, $3, $4)`, c.ID, householdID, name, group)
	if repositories.IsUniqueViolation(err, uniqueName) {
		return models.Category{}, ErrNameTaken
	}

	return c, err
}

// Rename renames one of the household's categories, defaults included
// (their code stays).
func (r *Repository) Rename(ctx context.Context, householdID, id pgtype.UUID, name string) error {
	if taken, err := r.nameTaken(ctx, householdID, id, name); err != nil || taken {
		return takenOr(err)
	}

	tag, err := r.db.Exec(ctx, `UPDATE categories SET name = $3 WHERE id = $1 AND household_id = $2`, id, householdID, name)
	switch {
	case repositories.IsUniqueViolation(err, uniqueName):
		return ErrNameTaken
	case err != nil:
		return err
	case tag.RowsAffected() == 0:
		return repositories.ErrNotFound
	}

	return nil
}

// Move puts one of the household's categories in another of its groups.
func (r *Repository) Move(ctx context.Context, householdID, id, groupID pgtype.UUID) error {
	group, err := r.group(ctx, householdID, groupID)
	if err != nil {
		return err
	}

	tag, err := r.db.Exec(ctx, `UPDATE categories SET group_id = $3 WHERE id = $1 AND household_id = $2`, id, householdID, group)
	if err == nil && tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return err
}

// Delete removes one of the household's own categories; its items are
// left without a category. Defaults are ErrDefault.
func (r *Repository) Delete(ctx context.Context, householdID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM categories WHERE id = $1 AND household_id = $2 AND code IS NULL`, id, householdID)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}

	found, err := r.Exists(ctx, householdID, id)
	switch {
	case err != nil:
		return err
	case found:
		return ErrDefault
	}

	return repositories.ErrNotFound
}

func takenOr(err error) error {
	if err != nil {
		return err
	}

	return ErrNameTaken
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

// InsertDefaults gives a new household the default groups (those it
// lacks) and categories, each category in its default group.
func (r *Repository) InsertDefaults(ctx context.Context, householdID pgtype.UUID) error {
	groups, err := r.insertDefaultGroups(ctx, householdID)
	if err != nil {
		return err
	}

	for _, d := range Defaults {
		if _, err := r.db.Exec(ctx,
			`INSERT INTO categories (id, household_id, name, code, group_id) VALUES ($1, $2, $3, NULLIF($4, 0), $5)`,
			models.NewID(), householdID, d.Name, d.Code, groups[taxonomy.GroupOf(d.Code)]); err != nil {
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
