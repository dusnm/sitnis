package expenses

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/split"
)

// A bill split by items (split.ModeItems) keeps who had each line of the
// household's part in expense_item_splits, and each member's part of the
// bill, the sum of their lines, in expense_splits like any split. The
// owner's part of a line is what the others' leave, as of the bill.

// setItemSplit stores a split by items of expense id: lines named in
// items go to their parts, the household's other lines to every member
// of parts equally. A line's parts are one member, members sharing it
// equally (equal weights), or pieces in thousandths that add up to the
// household's quantity of it. Lines that aren't the household's at all
// (people outside it had them) take no part. Anything else, or a member
// whose lines come to less than nothing, is ErrSplitInvalid.
func setItemSplit(ctx context.Context, tx pgx.Tx, householdID, id, owner pgtype.UUID, parts []models.SplitPart, items []models.ItemSplit) error {
	members := make(map[pgtype.UUID]bool, len(parts))
	for _, p := range parts {
		members[p.UserID] = true
	}

	// The household's lines: what it had of each.
	type line struct {
		quantity models.Quantity
		amount   models.Amount
	}
	lines := map[pgtype.UUID]line{}
	var order []pgtype.UUID
	rows, err := tx.Query(ctx, `
		SELECT id, quantity - outside_quantity, total - outside_total FROM expense_items
		WHERE expense_id = $1 AND (total - outside_total) <> 0 ORDER BY id`, id)
	if err != nil {
		return err
	}

	for rows.Next() {
		var itemID pgtype.UUID
		var l line
		if err := rows.Scan(&itemID, &l.quantity, &l.amount); err != nil {
			rows.Close()
			return err
		}
		lines[itemID] = l
		order = append(order, itemID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	if len(lines) == 0 {
		return ErrSplitInvalid
	}

	weights := make(map[pgtype.UUID][]models.SplitPart, len(lines))
	for _, it := range items {
		l, ok := lines[it.ItemID]
		if !ok || len(it.Parts) == 0 || weights[it.ItemID] != nil {
			return ErrSplitInvalid
		}

		ps := slices.Clone(it.Parts)
		splitOrder(owner, ps)
		var sum int64
		equal := true
		for i, p := range ps {
			if !members[p.UserID] || p.Weight <= 0 || (i > 0 && ps[i-1].UserID == p.UserID) {
				return ErrSplitInvalid
			}
			sum += p.Weight
			equal = equal && p.Weight == ps[0].Weight
		}

		switch {
		case equal:
			// One member, or members sharing it equally.
			for i := range ps {
				ps[i].Weight = 1
			}
		case sum == int64(l.quantity):
			// By pieces: whole ones.
			for _, p := range ps {
				if p.Weight%1000 != 0 {
					return ErrSplitInvalid
				}
			}
		default:
			return ErrSplitInvalid
		}

		weights[it.ItemID] = ps
	}

	everyone := slices.Clone(parts)
	splitOrder(owner, everyone)
	for i := range everyone {
		everyone[i].Weight = 1
	}

	if _, err := tx.Exec(ctx, `DELETE FROM expense_item_splits WHERE expense_id = $1`, id); err != nil {
		return err
	}

	for _, itemID := range order {
		ps := weights[itemID]
		if ps == nil {
			ps = everyone
		}

		if err := insertLineSplit(ctx, tx, householdID, id, itemID, ps); err != nil {
			return err
		}
	}

	ok, err := spreadItems(ctx, tx, id, owner, parts)
	if err != nil {
		return err
	}

	if !ok {
		return ErrSplitInvalid
	}

	return nil
}

// insertLineSplit stores who had item line itemID of expense id, by
// weight; amounts are spread by spreadItems.
func insertLineSplit(ctx context.Context, tx pgx.Tx, householdID, id, itemID pgtype.UUID, parts []models.SplitPart) error {
	for _, p := range parts {
		if _, err := tx.Exec(ctx, `
			INSERT INTO expense_item_splits (item_id, expense_id, household_id, user_id, weight, amount)
			VALUES ($1, $2, $3, $4, $5, 0)`, itemID, id, householdID, p.UserID, p.Weight); err != nil {
			return err
		}
	}

	return nil
}

// spreadItems spreads each line of expense id's household part over who
// had it, by weight, and sets each member's part of the bill to the sum
// of theirs: members (UserID only) are the split's, in any order. Lines
// that aren't the household's lose their parts; lines nobody has yet (new
// on a fetched receipt) are shared by every member equally. It reports
// false, changing nothing it can't undo, when a member's lines come to
// less than nothing: the caller refuses the split or ends it.
func spreadItems(ctx context.Context, tx pgx.Tx, id, owner pgtype.UUID, members []models.SplitPart) (bool, error) {
	if _, err := tx.Exec(ctx, `
		DELETE FROM expense_item_splits s USING expense_items i
		WHERE s.item_id = i.id AND s.expense_id = $1 AND i.total = i.outside_total`, id); err != nil {
		return false, err
	}

	var householdID pgtype.UUID
	if err := tx.QueryRow(ctx, `SELECT household_id FROM expenses WHERE id = $1`, id).Scan(&householdID); err != nil {
		return false, err
	}

	everyone := slices.Clone(members)
	splitOrder(owner, everyone)
	for i := range everyone {
		everyone[i].Weight = 1
	}

	rows, err := tx.Query(ctx, `
		SELECT i.id FROM expense_items i
		WHERE i.expense_id = $1 AND i.total <> i.outside_total
			AND NOT EXISTS (SELECT 1 FROM expense_item_splits s WHERE s.item_id = i.id)`, id)
	if err != nil {
		return false, err
	}

	bare, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil {
		return false, err
	}

	for _, itemID := range bare {
		if err := insertLineSplit(ctx, tx, householdID, id, itemID, everyone); err != nil {
			return false, err
		}
	}

	// Each line's parts in split order (the owner first, then by user).
	rows, err = tx.Query(ctx, `
		SELECT s.item_id, s.user_id, s.weight, i.total - i.outside_total
		FROM expense_item_splits s JOIN expense_items i ON i.id = s.item_id
		WHERE s.expense_id = $1
		ORDER BY s.item_id, s.user_id = $2 DESC, s.user_id`, id, owner)
	if err != nil {
		return false, err
	}

	type row struct {
		item, user pgtype.UUID
		weight     int64
		line       int64
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.item, &x.user, &x.weight, &x.line)

		return x, err
	})
	if err != nil {
		return false, err
	}

	if len(all) == 0 {
		// No line of it is the household's to divide.
		return false, nil
	}

	sums := map[pgtype.UUID]int64{}
	for start := 0; start < len(all); {
		end := start
		for end < len(all) && all[end].item == all[start].item {
			end++
		}

		ws := make([]int64, end-start)
		for k := range ws {
			ws[k] = all[start+k].weight
		}

		for k, a := range split.Line(all[start].line, ws) {
			x := all[start+k]
			sums[x.user] += a
			if _, err := tx.Exec(ctx, `UPDATE expense_item_splits SET amount = $3 WHERE item_id = $1 AND user_id = $2`,
				x.item, x.user, a); err != nil {
				return false, err
			}
		}

		start = end
	}

	for _, m := range everyone {
		if sums[m.UserID] < 0 {
			return false, nil
		}
	}

	// The members' parts: weight is the part (at least 1, as the table
	// wants), so a part is its lines' sum whatever spreads it.
	for _, m := range everyone {
		a := sums[m.UserID]
		if _, err := tx.Exec(ctx, `
			UPDATE expense_splits SET amount = $3::bigint, weight = greatest($3::bigint, 1)
			WHERE expense_id = $1 AND user_id = $2`, id, m.UserID, a); err != nil {
			return false, err
		}
	}

	return true, nil
}

// lineSplits reads who had each item line of the expenses that are split
// by items, by item ID, in split order. The owner's amount is what the
// others' leave of the line's household part (amount), as the queries
// count it: when a member left, their lines are the owner's again.
func lineSplits(ctx context.Context, db repositories.DBTX, householdID pgtype.UUID, expenseIDs []pgtype.UUID) (map[pgtype.UUID][]models.SplitPart, error) {
	rows, err := db.Query(ctx, `
		SELECT s.item_id, s.user_id, s.weight, s.amount, s.user_id = e.owner_id,
			i.total - i.outside_total
		FROM expense_item_splits s
		JOIN expenses e ON e.id = s.expense_id
		JOIN expense_items i ON i.id = s.item_id
		WHERE s.household_id = $1 AND s.expense_id = ANY($2) AND e.split_mode = 'items'
		ORDER BY s.item_id, s.user_id = e.owner_id DESC, s.user_id`, householdID, expenseIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[pgtype.UUID][]models.SplitPart{}
	lines := map[pgtype.UUID]int64{}
	owners := map[pgtype.UUID]int{}
	for rows.Next() {
		var item pgtype.UUID
		var p models.SplitPart
		var isOwner bool
		var line int64
		if err := rows.Scan(&item, &p.UserID, &p.Weight, &p.Amount, &isOwner, &line); err != nil {
			return nil, err
		}

		if isOwner {
			owners[item] = len(out[item])
		}
		lines[item] = line
		out[item] = append(out[item], p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for item, ps := range out {
		k, ok := owners[item]
		if !ok {
			continue
		}

		rest := lines[item]
		for j, p := range ps {
			if j != k {
				rest -= int64(p.Amount)
			}
		}
		ps[k].Amount = models.Amount(rest)
	}

	return out, nil
}
