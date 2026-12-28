package expenses

import (
	"bytes"
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/split"
)

// ErrSplitNotAllowed means the bill can't be split: a refund, or a bill
// of nothing.
var ErrSplitNotAllowed = errors.New("expense can't be split")

// ErrSplitInvalid means the parts don't fit the mode (see split.Check), or
// a member is named twice.
var ErrSplitInvalid = errors.New("invalid split")

// splitOrder sorts parts the way their amounts are spread: the owner
// first, then by user ID, as SQL orders them in recomputeSplit.
func splitOrder(owner pgtype.UUID, parts []models.SplitPart) {
	slices.SortStableFunc(parts, func(a, b models.SplitPart) int {
		switch {
		case a.UserID == b.UserID:
			return 0
		case a.UserID == owner:
			return -1
		case b.UserID == owner:
			return 1
		}

		return bytes.Compare(a.UserID.Bytes[:], b.UserID.Bytes[:])
	})
}

// SetSplit splits the household's part of one of its expenses (what
// people outside it didn't have, see SetOutside) among parts (their
// UserID and Weight) by mode, replacing any earlier split, and returns
// the members who had a part before. By split.ModeItems, parts are who
// takes part (weights unused) and items who had which lines (see
// setItemSplit). Members outside the household are ErrNotMember, weights
// that don't fit ErrSplitInvalid, a bill that isn't positive
// ErrSplitNotAllowed, an unknown expense repositories.ErrNotFound.
func (r *Repository) SetSplit(ctx context.Context, householdID, id pgtype.UUID, mode string, parts []models.SplitPart, items []models.ItemSplit) ([]pgtype.UUID, error) {
	var before []pgtype.UUID
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var owner pgtype.UUID
		var total int64
		err := tx.QueryRow(ctx, `
			SELECT owner_id, total - outside FROM expenses WHERE id = $1 AND household_id = $2 FOR UPDATE`,
			id, householdID).Scan(&owner, &total)
		if err != nil {
			return repositories.NotFound(err)
		}

		if total <= 0 {
			return ErrSplitNotAllowed
		}

		parts = slices.Clone(parts)
		splitOrder(owner, parts)
		weights := make([]int64, len(parts))
		for i, p := range parts {
			if i > 0 && parts[i-1].UserID == p.UserID {
				return ErrSplitInvalid
			}
			weights[i] = p.Weight
		}

		if mode == split.ModeEqual || mode == split.ModeItems {
			for i := range weights {
				weights[i] = 1
			}
		}

		if mode == split.ModeItems {
			if len(parts) < split.MinParts || len(parts) > split.MaxParts {
				return ErrSplitInvalid
			}
		} else if err := split.Check(mode, total, weights); err != nil {
			return ErrSplitInvalid
		}

		for _, p := range parts {
			if err := checkMember(ctx, tx, householdID, p.UserID); err != nil {
				return err
			}
		}

		rows, err := tx.Query(ctx, `
			DELETE FROM expense_splits WHERE expense_id = $1 RETURNING user_id`, id)
		if err != nil {
			return err
		}

		if before, err = pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID]); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM expense_item_splits WHERE expense_id = $1`, id); err != nil {
			return err
		}

		amounts := split.Amounts(total, weights)
		for i, p := range parts {
			if _, err := tx.Exec(ctx, `
				INSERT INTO expense_splits (expense_id, household_id, user_id, weight, amount)
				VALUES ($1, $2, $3, $4, $5)`, id, householdID, p.UserID, weights[i], amounts[i]); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `UPDATE expenses SET split_mode = $3 WHERE id = $1 AND household_id = $2`, id, householdID, mode); err != nil {
			return err
		}

		if mode == split.ModeItems {
			return setItemSplit(ctx, tx, householdID, id, owner, parts, items)
		}

		return nil
	})

	return before, err
}

// DeleteSplit ends the split of one of the household's expenses: all of
// it is its owner's again. An unknown expense is repositories.ErrNotFound.
func (r *Repository) DeleteSplit(ctx context.Context, householdID, id pgtype.UUID) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE expenses SET split_mode = NULL WHERE id = $1 AND household_id = $2`, id, householdID)
		if err != nil {
			return err
		}

		if tag.RowsAffected() == 0 {
			return repositories.ErrNotFound
		}

		if _, err := tx.Exec(ctx, `DELETE FROM expense_item_splits WHERE expense_id = $1`, id); err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `DELETE FROM expense_splits WHERE expense_id = $1`, id)

		return err
	})
}

// recomputeSplit spreads an expense's new total (the household's part of
// it) over its split by the stored weights, by items each line over who
// had it (see spreadItems), or ends the split when the total isn't
// positive, or a split by items would leave a member less than nothing.
func recomputeSplit(ctx context.Context, tx pgx.Tx, id pgtype.UUID, owner pgtype.UUID, total models.Amount) error {
	var mode pgtype.Text
	if err := tx.QueryRow(ctx, `SELECT split_mode FROM expenses WHERE id = $1`, id).Scan(&mode); err != nil {
		return err
	}

	if total > 0 && mode.String == split.ModeItems {
		rows, err := tx.Query(ctx, `SELECT user_id FROM expense_splits WHERE expense_id = $1`, id)
		if err != nil {
			return err
		}

		members, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (models.SplitPart, error) {
			var p models.SplitPart
			err := r.Scan(&p.UserID)

			return p, err
		})
		if err != nil {
			return err
		}

		ok, err := spreadItems(ctx, tx, id, owner, members)
		if err != nil || ok {
			return err
		}

		// Its lines no longer divide: all of it is the owner's again.
		total = 0
	}

	if total <= 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM expense_item_splits WHERE expense_id = $1`, id); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM expense_splits WHERE expense_id = $1`, id); err != nil {
			return err
		}

		_, err := tx.Exec(ctx, `UPDATE expenses SET split_mode = NULL WHERE id = $1`, id)

		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT user_id, weight FROM expense_splits WHERE expense_id = $1
		ORDER BY user_id = $2 DESC, user_id`, id, owner)
	if err != nil {
		return err
	}

	parts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.SplitPart, error) {
		var p models.SplitPart
		err := row.Scan(&p.UserID, &p.Weight)

		return p, err
	})
	if err != nil || len(parts) == 0 {
		return err
	}

	weights := make([]int64, len(parts))
	for i, p := range parts {
		weights[i] = p.Weight
	}

	for i, a := range split.Amounts(int64(total), weights) {
		if _, err := tx.Exec(ctx, `UPDATE expense_splits SET amount = $3 WHERE expense_id = $1 AND user_id = $2`,
			id, parts[i].UserID, a); err != nil {
			return err
		}
	}

	return nil
}

// splits fills in the parts of the given expenses that are split, the
// owner first. The owner's amount is what the others' parts leave of the
// household's part of the bill.
func (r *Repository) splits(ctx context.Context, householdID pgtype.UUID, list []models.Expense) error {
	var ids []pgtype.UUID
	for _, e := range list {
		if e.Split != nil {
			ids = append(ids, e.ID)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	rows, err := r.db.Query(ctx, `
		SELECT s.expense_id, s.user_id, s.weight, s.amount FROM expense_splits s
		JOIN expenses e ON e.id = s.expense_id
		WHERE s.household_id = $1 AND s.expense_id = ANY($2)
		ORDER BY s.expense_id, s.user_id = e.owner_id DESC, s.user_id`, householdID, ids)
	if err != nil {
		return err
	}

	type part struct {
		ExpenseID pgtype.UUID
		models.SplitPart
	}

	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (part, error) {
		var x part
		err := row.Scan(&x.ExpenseID, &x.UserID, &x.Weight, &x.Amount)

		return x, err
	})
	if err != nil {
		return err
	}

	by := make(map[pgtype.UUID][]models.SplitPart, len(ids))
	for _, x := range all {
		by[x.ExpenseID] = append(by[x.ExpenseID], x.SplitPart)
	}

	for i := range list {
		e := &list[i]
		if e.Split == nil {
			continue
		}

		e.Split.Parts = by[e.ID]
		others := models.Amount(0)
		for _, p := range e.Split.Parts {
			if p.UserID != e.OwnerID {
				others += p.Amount
			}
		}

		for j := range e.Split.Parts {
			if e.Split.Parts[j].UserID == e.OwnerID {
				e.Split.Parts[j].Amount = e.Own() - others
			}
		}
	}

	return nil
}
