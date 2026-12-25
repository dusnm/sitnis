package expenses

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// SetBookmark bookmarks one of the household's expenses for the member
// and returns the bookmark; one already bookmarked keeps its date. An
// unknown expense is repositories.ErrNotFound.
func (r *Repository) SetBookmark(ctx context.Context, householdID, userID, id pgtype.UUID) (models.Bookmark, error) {
	var b models.Bookmark
	err := r.db.QueryRow(ctx, `
		INSERT INTO expense_bookmarks (expense_id, household_id, user_id)
		SELECT e.id, e.household_id, $3 FROM expenses e WHERE e.id = $1 AND e.household_id = $2
		ON CONFLICT (expense_id, user_id) DO UPDATE SET created_at = expense_bookmarks.created_at
		RETURNING created_at`, id, householdID, userID).Scan(&b.CreatedAt)

	return b, repositories.NotFound(err)
}

// DeleteBookmark removes the member's bookmark from one of the
// household's expenses; one that isn't bookmarked is left as it is. An
// unknown expense is repositories.ErrNotFound.
func (r *Repository) DeleteBookmark(ctx context.Context, householdID, userID, id pgtype.UUID) error {
	var found bool
	err := r.db.QueryRow(ctx, `
		WITH gone AS (
			DELETE FROM expense_bookmarks WHERE expense_id = $1 AND household_id = $2 AND user_id = $3
		)
		SELECT EXISTS (SELECT 1 FROM expenses WHERE id = $1 AND household_id = $2)`,
		id, householdID, userID).Scan(&found)
	if err != nil {
		return err
	}

	if !found {
		return repositories.ErrNotFound
	}

	return nil
}

// Bookmarks fills in the member's bookmarks on the given expenses.
func (r *Repository) Bookmarks(ctx context.Context, userID pgtype.UUID, list []models.Expense) error {
	if len(list) == 0 || !userID.Valid {
		return nil
	}

	ids := make([]pgtype.UUID, len(list))
	for i, e := range list {
		ids[i] = e.ID
	}

	rows, err := r.db.Query(ctx, `
		SELECT expense_id, created_at FROM expense_bookmarks
		WHERE user_id = $1 AND expense_id = ANY($2)`, userID, ids)
	if err != nil {
		return err
	}

	type mark struct {
		ExpenseID pgtype.UUID
		models.Bookmark
	}

	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mark, error) {
		var m mark
		err := row.Scan(&m.ExpenseID, &m.CreatedAt)

		return m, err
	})
	if err != nil {
		return err
	}

	byID := make(map[pgtype.UUID]models.Bookmark, len(all))
	for _, m := range all {
		byID[m.ExpenseID] = m.Bookmark
	}

	for i := range list {
		if b, ok := byID[list[i].ID]; ok {
			list[i].Bookmark = &b
		}
	}

	return nil
}

// bookmarked keeps the viewer's bookmarked expenses e (none without a
// viewer).
func bookmarked(c *conditions, viewer pgtype.UUID) {
	if !viewer.Valid {
		c.add("false")
		return
	}

	c.add("EXISTS (SELECT 1 FROM expense_bookmarks b WHERE b.expense_id = e.id AND b.user_id = ?)", viewer)
}
