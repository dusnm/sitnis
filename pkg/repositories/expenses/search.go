package expenses

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// fold is the SQL that compares column without regard to Serbian
// diacritics: Đ and đ as Dj and dj, the others as their plain letters.
// What is left is ASCII, whose case ILIKE ignores in any collation.
func fold(column string) string {
	return `replace(replace(translate(` + column + `, 'ČĆŽŠčćžš', 'CCZScczs'), 'Đ', 'Dj'), 'đ', 'dj')`
}

// foldPattern is the ILIKE pattern of what was typed, folded as fold
// does, so "cokolada" finds ČOKOLADA and "djak" Đak.
func foldPattern(q string) string {
	q = strings.NewReplacer("Č", "C", "Ć", "C", "Ž", "Z", "Š", "S", "č", "c", "ć", "c", "ž", "z", "š", "s", "Đ", "Dj", "đ", "dj").Replace(q)
	return likePattern(q)
}

// amountIn is the condition that column (an amount in minor units of
// e.currency) is in one of f's ranges: TRUE without an amount, FALSE when
// no range could be worked out.
func amountIn(c *conditions, column string, f models.SearchFilter) {
	if !f.Priced {
		return
	}

	var or []string
	for _, r := range f.Amounts {
		one := &conditions{args: c.args}
		one.add("e.currency = ?", r.Currency)
		if r.Min != nil {
			one.add(column+" >= ?", *r.Min)
		}
		if r.Max != nil {
			one.add(column+" <= ?", *r.Max)
		}
		c.args = one.args
		or = append(or, "("+strings.Join(one.parts, " AND ")+")")
	}

	if len(or) == 0 {
		c.add("FALSE")
		return
	}

	c.add("(" + strings.Join(or, " OR ") + ")")
}

// Search finds up to limit of each kind of the household's names that
// contain f.Text: merchants and item names by how often they were bought
// (then the latest first), categories and groups by name. With an
// amount, merchants count their receipts of that amount and items their
// lines of it, and the receipts themselves come too (with f.Text, those
// whose merchant or an item has it); categories and groups need words.
func (r *Repository) Search(ctx context.Context, householdID pgtype.UUID, f models.SearchFilter, limit int) (models.SearchResults, error) {
	pattern := foldPattern(f.Text)
	res := models.SearchResults{Categories: []models.SearchCategory{}, Groups: []models.SearchGroup{}, Expenses: []models.SearchExpense{}}
	var err error

	scanName := func(row pgx.CollectableRow) (models.SearchName, error) {
		var n models.SearchName
		err := row.Scan(&n.Name, &n.Count, &n.LastAt)
		return n, err
	}

	// Merchants.
	c := &conditions{}
	c.add("e.household_id = ?", householdID)
	if f.Text != "" {
		c.add(fold("e.merchant")+` ILIKE ? ESCAPE '\'`, pattern)
	}
	amountIn(c, "e.total", f)
	res.Merchants, err = collect(ctx, r, scanName, `
		SELECT e.merchant, count(*), max(e.issued_at)
		FROM expenses e `+c.where()+`
		GROUP BY e.merchant
		ORDER BY count(*) DESC, max(e.issued_at) DESC, e.merchant
		LIMIT `+fmt.Sprint(limit), c.args...)
	if err != nil {
		return models.SearchResults{}, err
	}

	// Item names.
	c = &conditions{}
	c.add("i.household_id = ?", householdID)
	if f.Text != "" {
		c.add(fold("i.name")+` ILIKE ? ESCAPE '\'`, pattern)
	}
	amountIn(c, "i.total", f)
	res.Items, err = collect(ctx, r, scanName, `
		SELECT i.name, count(*), max(e.issued_at)
		FROM expense_items i
		JOIN expenses e ON e.id = i.expense_id `+c.where()+`
		GROUP BY i.name
		ORDER BY count(*) DESC, max(e.issued_at) DESC, i.name
		LIMIT `+fmt.Sprint(limit), c.args...)
	if err != nil {
		return models.SearchResults{}, err
	}

	if f.Priced {
		c = &conditions{}
		c.add("e.household_id = ?", householdID)
		if f.Text != "" {
			c.add(`(`+fold("e.merchant")+` ILIKE ? ESCAPE '\' OR EXISTS (
				SELECT 1 FROM expense_items i WHERE i.expense_id = e.id AND `+fold("i.name")+` ILIKE ? ESCAPE '\'))`, pattern, pattern)
		}
		amountIn(c, "e.total", f)
		res.Expenses, err = collect(ctx, r, func(row pgx.CollectableRow) (models.SearchExpense, error) {
			var e models.SearchExpense
			err := row.Scan(&e.ID, &e.Merchant, &e.IssuedAt, &e.Total, &e.Currency)
			return e, err
		}, `
			SELECT e.id, e.merchant, e.issued_at, e.total, e.currency
			FROM expenses e `+c.where()+`
			ORDER BY e.issued_at DESC, e.id DESC
			LIMIT `+fmt.Sprint(limit), c.args...)
		if err != nil {
			return models.SearchResults{}, err
		}
	}

	if f.Text == "" {
		return res, nil
	}

	res.Categories, err = collect(ctx, r, func(row pgx.CollectableRow) (models.SearchCategory, error) {
		var c models.SearchCategory
		err := row.Scan(&c.ID, &c.Name, &c.GroupID, &c.GroupName)
		return c, err
	}, `
		SELECT c.id, c.name, g.id, g.name
		FROM categories c
		JOIN category_groups g ON g.id = c.group_id
		WHERE c.household_id = $1 AND `+fold("c.name")+` ILIKE $2 ESCAPE '\'
		ORDER BY c.name
		LIMIT $3`, householdID, pattern, limit)
	if err != nil {
		return models.SearchResults{}, err
	}

	res.Groups, err = collect(ctx, r, func(row pgx.CollectableRow) (models.SearchGroup, error) {
		var g models.SearchGroup
		err := row.Scan(&g.ID, &g.Name)
		return g, err
	}, `
		SELECT g.id, g.name
		FROM category_groups g
		WHERE g.household_id = $1 AND `+fold("g.name")+` ILIKE $2 ESCAPE '\'
		ORDER BY g.name
		LIMIT $3`, householdID, pattern, limit)
	if err != nil {
		return models.SearchResults{}, err
	}

	return res, nil
}

// Currencies are the currencies of the household's expenses.
func (r *Repository) Currencies(ctx context.Context, householdID pgtype.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT currency FROM expenses WHERE household_id = $1 ORDER BY currency`, householdID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// collect runs sql and scans every row with scan.
func collect[T any](ctx context.Context, r *Repository, scan pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, scan)
}
