package repositories

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// minSplitParts is split.MinParts: a bill split among fewer people isn't.
const minSplitParts = 2

// SQL for split bills (expense_splits), shared by the queries that say
// how much of an expense is one member's. A member's part of a bill is
// their row's amount; the owner's is the household's part (Own) less
// everyone else's, so a member who leaves hands theirs back.

// Own is the SQL for the household's part of expense x (x is the alias
// of an expenses row): its total less what people outside the household
// had (x.outside). It is what counts as spending.
func Own(x string) string {
	return `(` + x + `.total - ` + x + `.outside)`
}

// Portion is the SQL for user's part of expense x, where x is the alias
// of an expenses row and user a uuid parameter (e.g. "$4"). It is Own(x)
// for the owner of a bill that isn't split, and 0 for a member who
// has no part of it.
func Portion(x, user string) string {
	return `CASE WHEN ` + x + `.owner_id = ` + user + `
		THEN ` + Own(x) + ` - COALESCE((SELECT sum(s.amount) FROM expense_splits s
			WHERE s.expense_id = ` + x + `.id AND s.user_id <> ` + x + `.owner_id), 0)
		ELSE COALESCE((SELECT s.amount FROM expense_splits s
			WHERE s.expense_id = ` + x + `.id AND s.user_id = ` + user + `), 0) END`
}

// LinePortion is the SQL for user's part of item line i of expense x
// split by items (x.split_mode 'items', see expense_item_splits): their
// part of the line's household part, the owner's what the others' leave.
// Parameters as Portion's.
func LinePortion(i, x, user string) string {
	return `CASE WHEN ` + x + `.owner_id = ` + user + `
		THEN (` + i + `.total - ` + i + `.outside_total) - COALESCE((SELECT sum(s.amount) FROM expense_item_splits s
			WHERE s.item_id = ` + i + `.id AND s.user_id <> ` + x + `.owner_id), 0)
		ELSE COALESCE((SELECT s.amount FROM expense_item_splits s
			WHERE s.item_id = ` + i + `.id AND s.user_id = ` + user + `), 0) END`
}

// Involves is the SQL condition that user has a part of expense x: they
// own it or it is split with them. Parameters as Portion's.
func Involves(x, user string) string {
	return `(` + x + `.owner_id = ` + user + ` OR EXISTS (SELECT 1 FROM expense_splits s
		WHERE s.expense_id = ` + x + `.id AND s.user_id = ` + user + `))`
}

// PruneSplits ends the splits of the household's bills that are left
// with fewer than two members, after members left or were removed.
func PruneSplits(ctx context.Context, tx pgx.Tx, householdID pgtype.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT e.id FROM expenses e
		WHERE e.household_id = $1 AND e.split_mode IS NOT NULL
			AND (SELECT count(*) FROM expense_splits s WHERE s.expense_id = e.id) < $2`,
		householdID, minSplitParts)
	if err != nil {
		return err
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil || len(ids) == 0 {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM expense_item_splits WHERE expense_id = ANY($1)`, ids); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM expense_splits WHERE expense_id = ANY($1)`, ids); err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `UPDATE expenses SET split_mode = NULL WHERE id = ANY($1)`, ids)

	return err
}
