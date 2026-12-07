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
	// ErrGroupNameTaken means the household already has a group with the
	// name, ignoring case.
	ErrGroupNameTaken = errors.New("a category group with this name already exists")
	// ErrGroupDefault means the group is Ostalo, which can't be deleted.
	ErrGroupDefault = errors.New("the Ostalo group can't be deleted")
)

const uniqueGroupName = "category_groups_household_id_name_key"

// insertDefaultGroups gives the household the default groups it lacks
// and returns all its default groups by code.
func (r *Repository) insertDefaultGroups(ctx context.Context, householdID pgtype.UUID) (map[int]pgtype.UUID, error) {
	for _, g := range taxonomy.Groups {
		if _, err := r.db.Exec(ctx, `
			INSERT INTO category_groups (household_id, name, code) VALUES ($1, $2, $3)
			ON CONFLICT (household_id, code) DO NOTHING`, householdID, g.Name, g.Code); err != nil {
			return nil, err
		}
	}

	rows, err := r.db.Query(ctx, `SELECT code, id FROM category_groups WHERE household_id = $1 AND code IS NOT NULL`, householdID)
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

// Groups returns the household's groups: the defaults in code order with
// Ostalo last, the household's own by name between them.
func (r *Repository) Groups(ctx context.Context, householdID pgtype.UUID) ([]models.CategoryGroup, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, household_id, name, COALESCE(code, 0) FROM category_groups
		WHERE household_id = $1
		ORDER BY CASE WHEN code = $2 THEN 2 WHEN code IS NULL THEN 1 ELSE 0 END, code, name`, householdID, taxonomy.Other)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.CategoryGroup, error) {
		var g models.CategoryGroup
		var code int16
		err := row.Scan(&g.ID, &g.HouseholdID, &g.Name, &code)
		g.Code = int(code)

		return g, err
	})
}

// groupNameTaken reports whether another of the household's groups (not
// except) has name, ignoring case.
func (r *Repository) groupNameTaken(ctx context.Context, householdID, except pgtype.UUID, name string) (bool, error) {
	var taken bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM category_groups
			WHERE household_id = $1 AND lower(name) = lower($2) AND ($3::uuid IS NULL OR id <> $3))`,
		householdID, name, except).Scan(&taken)

	return taken, err
}

// CreateGroup adds one of the household's own groups.
func (r *Repository) CreateGroup(ctx context.Context, householdID pgtype.UUID, name string) (models.CategoryGroup, error) {
	if taken, err := r.groupNameTaken(ctx, householdID, pgtype.UUID{}, name); err != nil || taken {
		return models.CategoryGroup{}, groupTakenOr(err)
	}

	g := models.CategoryGroup{ID: models.NewID(), HouseholdID: householdID, Name: name}
	_, err := r.db.Exec(ctx, `INSERT INTO category_groups (id, household_id, name) VALUES ($1, $2, $3)`, g.ID, householdID, name)
	if repositories.IsUniqueViolation(err, uniqueGroupName) {
		return models.CategoryGroup{}, ErrGroupNameTaken
	}

	return g, err
}

// RenameGroup renames one of the household's groups, defaults included
// (their code stays).
func (r *Repository) RenameGroup(ctx context.Context, householdID, id pgtype.UUID, name string) error {
	if taken, err := r.groupNameTaken(ctx, householdID, id, name); err != nil || taken {
		return groupTakenOr(err)
	}

	tag, err := r.db.Exec(ctx, `UPDATE category_groups SET name = $3 WHERE id = $1 AND household_id = $2`, id, householdID, name)
	switch {
	case repositories.IsUniqueViolation(err, uniqueGroupName):
		return ErrGroupNameTaken
	case err != nil:
		return err
	case tag.RowsAffected() == 0:
		return repositories.ErrNotFound
	}

	return nil
}

// DeleteGroup removes one of the household's groups, moving its
// categories and receipts without items to Ostalo; Ostalo itself is
// ErrGroupDefault.
func (r *Repository) DeleteGroup(ctx context.Context, householdID, id pgtype.UUID) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var code pgtype.Int2
		err := tx.QueryRow(ctx, `SELECT code FROM category_groups WHERE id = $1 AND household_id = $2 FOR UPDATE`, id, householdID).Scan(&code)
		if err != nil {
			return repositories.NotFound(err)
		}

		if code.Valid && int(code.Int16) == taxonomy.Other {
			return ErrGroupDefault
		}

		if _, err := tx.Exec(ctx, `
			UPDATE categories SET group_id = (
				SELECT id FROM category_groups WHERE household_id = $2 AND code = $3)
			WHERE group_id = $1 AND household_id = $2`, id, householdID, taxonomy.Other); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE expenses SET category_group_id = (
				SELECT id FROM category_groups WHERE household_id = $2 AND code = $3)
			WHERE category_group_id = $1 AND household_id = $2`, id, householdID, taxonomy.Other); err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `DELETE FROM category_groups WHERE id = $1 AND household_id = $2`, id, householdID)

		return err
	})
}

func groupTakenOr(err error) error {
	if err != nil {
		return err
	}

	return ErrGroupNameTaken
}
