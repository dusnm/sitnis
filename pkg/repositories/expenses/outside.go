package expenses

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/split"
)

// ErrOutsideNotAllowed means people outside the household can't have a
// part of the bill: a refund, a bill of nothing, or one paid in
// installments.
var ErrOutsideNotAllowed = errors.New("expense can't have an outside share")

// ErrOutsideInvalid means the outside share doesn't fit the bill: an item
// that isn't the bill's or is named twice, more of a line than it has, an
// amount for a bill with items (or lines for one without), or a share
// that isn't less than the whole bill.
var ErrOutsideInvalid = errors.New("invalid outside share")

// SetOutside records what people outside the household had of one of
// its bills and paid back, which then isn't the household's spending: of
// a bill with items, how much of each line (lines not named were all the
// household's); of one without, the amount. A share of nothing clears
// it. The bill's split among members is spread over what is left. Errors
// are ErrOutsideNotAllowed, ErrOutsideInvalid and
// repositories.ErrNotFound.
func (r *Repository) SetOutside(ctx context.Context, householdID, id pgtype.UUID, amount models.Amount, lines []models.OutsideLine) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var owner pgtype.UUID
		var total models.Amount
		var planned bool
		err := tx.QueryRow(ctx, `
			SELECT owner_id, total, EXISTS (SELECT 1 FROM expense_plans p WHERE p.expense_id = e.id)
			FROM expenses e WHERE e.id = $1 AND e.household_id = $2 FOR UPDATE`,
			id, householdID).Scan(&owner, &total, &planned)
		if err != nil {
			return repositories.NotFound(err)
		}

		if total <= 0 || planned {
			return ErrOutsideNotAllowed
		}

		rows, err := tx.Query(ctx, `SELECT id, quantity, total FROM expense_items WHERE expense_id = $1`, id)
		if err != nil {
			return err
		}

		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Item, error) {
			var it models.Item
			err := row.Scan(&it.ID, &it.Quantity, &it.Total)

			return it, err
		})
		if err != nil {
			return err
		}

		if len(items) == 0 {
			if len(lines) > 0 || amount < 0 || amount >= total {
				return ErrOutsideInvalid
			}

			_, err := tx.Exec(ctx, `UPDATE expenses SET outside = $2 WHERE id = $1`, id, amount)
			if err != nil {
				return err
			}

			return recomputeSplit(ctx, tx, id, owner, total-amount)
		}

		if amount != 0 {
			return ErrOutsideInvalid
		}

		byID := make(map[pgtype.UUID]models.Item, len(items))
		for _, it := range items {
			byID[it.ID] = it
		}

		set := make(map[pgtype.UUID]models.Quantity, len(lines))
		var sum models.Amount
		for _, l := range lines {
			it, ok := byID[l.ItemID]
			if _, twice := set[l.ItemID]; !ok || twice || l.Quantity < 0 || l.Quantity > it.Quantity {
				return ErrOutsideInvalid
			}

			set[l.ItemID] = l.Quantity
			sum += models.Amount(split.OutsideLine(int64(it.Total), int64(it.Quantity), int64(l.Quantity)))
		}

		if sum < 0 || sum >= total {
			return ErrOutsideInvalid
		}

		if _, err := tx.Exec(ctx, `
			UPDATE expense_items SET outside_quantity = 0, outside_total = 0
			WHERE expense_id = $1 AND outside_quantity <> 0`, id); err != nil {
			return err
		}

		for itemID, q := range set {
			if q == 0 {
				continue
			}

			it := byID[itemID]
			if _, err := tx.Exec(ctx, `
				UPDATE expense_items SET outside_quantity = $2, outside_total = $3 WHERE id = $1`,
				itemID, q, split.OutsideLine(int64(it.Total), int64(it.Quantity), int64(q))); err != nil {
				return err
			}
		}

		return syncOutside(ctx, tx, id, owner)
	})
}

// ClearOutside makes all of one of the household's bills its own again.
// An unknown expense is repositories.ErrNotFound.
func (r *Repository) ClearOutside(ctx context.Context, householdID, id pgtype.UUID) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var owner pgtype.UUID
		var total models.Amount
		err := tx.QueryRow(ctx, `
			UPDATE expenses SET outside = 0 WHERE id = $1 AND household_id = $2
			RETURNING owner_id, total`, id, householdID).Scan(&owner, &total)
		if err != nil {
			return repositories.NotFound(err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE expense_items SET outside_quantity = 0, outside_total = 0
			WHERE expense_id = $1 AND outside_quantity <> 0`, id); err != nil {
			return err
		}

		return recomputeSplit(ctx, tx, id, owner, total)
	})
}

// syncOutside brings a bill's outside share in line with its items after
// they or its total changed: with items, the sum of the lines' (all of it
// the household's again when that isn't less than the bill, or the bill
// isn't positive); without, the amount it had. Then the bill's split is
// spread over the household's part.
func syncOutside(ctx context.Context, tx pgx.Tx, id, owner pgtype.UUID) error {
	var total, outside models.Amount
	var lines pgtype.Int8
	err := tx.QueryRow(ctx, `
		SELECT e.total, e.outside, (SELECT sum(i.outside_total) FROM expense_items i WHERE i.expense_id = e.id)
		FROM expenses e WHERE e.id = $1`, id).Scan(&total, &outside, &lines)
	if err != nil {
		return err
	}

	want := outside
	if lines.Valid {
		want = models.Amount(lines.Int64)
	}

	if want < 0 || want >= total {
		want = 0
		if _, err := tx.Exec(ctx, `
			UPDATE expense_items SET outside_quantity = 0, outside_total = 0
			WHERE expense_id = $1 AND outside_quantity <> 0`, id); err != nil {
			return err
		}
	}

	if want != outside {
		if _, err := tx.Exec(ctx, `UPDATE expenses SET outside = $2 WHERE id = $1`, id, want); err != nil {
			return err
		}
	}

	return recomputeSplit(ctx, tx, id, owner, total-want)
}

// outsideLines are the item lines of an expense that people outside the
// household had some of, or that members had in a split by items (Split's
// UserID and Weight), in ID order, for keepOutside.
func outsideLines(ctx context.Context, tx pgx.Tx, id pgtype.UUID) ([]models.Item, error) {
	rows, err := tx.Query(ctx, `
		SELECT i.id, i.household_id, i.name, i.quantity, i.total, i.outside_quantity, i.outside_total FROM expense_items i
		WHERE i.expense_id = $1
			AND (i.outside_quantity > 0 OR EXISTS (SELECT 1 FROM expense_item_splits s WHERE s.item_id = i.id))
		ORDER BY i.id`, id)
	if err != nil {
		return nil, err
	}

	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Item, error) {
		var it models.Item
		err := row.Scan(&it.ID, &it.HouseholdID, &it.Name, &it.Quantity, &it.Total, &it.OutsideQuantity, &it.OutsideTotal)

		return it, err
	})
	if err != nil || len(items) == 0 {
		return items, err
	}

	splits, err := lineSplits(ctx, tx, items[0].HouseholdID, []pgtype.UUID{id})
	if err != nil {
		return nil, err
	}

	for i := range items {
		items[i].Split = splits[items[i].ID]
	}

	return items, nil
}

// keepOutside gives the new item lines what people outside the household
// had of the old ones they repeat, and who had them of a split by items:
// the same name, quantity and total, each old line to the first new one
// not given one yet.
func keepOutside(items, kept []models.Item) {
	given := make([]bool, len(items))
	for _, k := range kept {
		for i := range items {
			it := &items[i]
			if !given[i] && it.Name == k.Name && it.Quantity == k.Quantity && it.Total == k.Total {
				it.OutsideQuantity, it.OutsideTotal = k.OutsideQuantity, k.OutsideTotal
				it.Split = k.Split
				given[i] = true

				break
			}
		}
	}
}
