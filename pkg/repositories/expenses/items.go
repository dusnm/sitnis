package expenses

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// itemRows are the item lines, and for each expense without items one
// line standing for its whole total (missing): the expense's ID, owner
// and group, no name, quantity or category, and what people outside the
// household had of it as its outside_total.
const itemRows = `(
	SELECT i.id, i.expense_id, i.owner_id, i.household_id, i.category_id, i.name, i.quantity, i.total,
		i.outside_quantity, i.outside_total, i.gtin, i.category_source, NULL::uuid AS group_id, false AS missing
	FROM expense_items i
	UNION ALL
	SELECT x.id, x.id, x.owner_id, x.household_id, NULL, '', 0, x.total,
		0, x.outside, NULL, NULL, x.category_group_id, true
	FROM expenses x
	WHERE NOT EXISTS (SELECT 1 FROM expense_items y WHERE y.expense_id = x.id)
)`

// listedColumns selects a listed item: the item, its category's name and
// what its expense says; then whether it stands for a whole expense, and
// that expense's group.
const listedColumns = `i.id, i.expense_id, i.owner_id, i.household_id, i.category_id, i.name, i.quantity, i.total,
	i.outside_quantity, i.outside_total, COALESCE(i.gtin, ''), COALESCE(i.category_source, ''), COALESCE(c.name, ''),
	e.issued_at, e.currency, COALESCE(e.invoice_number, ''),
	e.merchant, COALESCE(e.tax_id, ''), COALESCE(e.location, ''),
	i.missing, i.group_id, COALESCE(g.name, ''), e.added_by`

const listedFrom = `FROM ` + itemRows + ` i
	JOIN expenses e ON e.id = i.expense_id AND e.household_id = i.household_id
	LEFT JOIN categories c ON c.id = i.category_id AND c.household_id = i.household_id
	LEFT JOIN category_groups g ON g.id = i.group_id AND g.household_id = i.household_id`

// itemOrders are the ORDER BY clauses of the sorts; item ID breaks ties
// so pages are stable.
var itemOrders = map[models.ItemSort]string{
	models.ItemsNewest:    "e.issued_at DESC, i.id DESC",
	models.ItemsOldest:    "e.issued_at ASC, i.id ASC",
	models.ItemsTotalDesc: "i.total DESC, i.id DESC",
	models.ItemsTotalAsc:  "i.total ASC, i.id ASC",
}

// scanListed scans listedColumns and then the item's portion (NULL when
// the list isn't filtered by member).
func scanListed(row pgx.Row) (models.ListedItem, error) {
	var it models.ListedItem
	var portion pgtype.Int8
	err := row.Scan(&it.ID, &it.ExpenseID, &it.OwnerID, &it.HouseholdID, &it.CategoryID, &it.Name, &it.Quantity, &it.Total,
		&it.OutsideQuantity, &it.OutsideTotal, &it.GTIN, &it.CategorySource, &it.CategoryName,
		&it.IssuedAt, &it.Currency, &it.InvoiceNumber,
		&it.Merchant.Name, &it.Merchant.TaxID, &it.Merchant.Location,
		&it.Missing, &it.GroupID, &it.GroupName, &it.AddedBy, &portion)
	if portion.Valid {
		a := models.Amount(portion.Int64)
		it.Portion = &a
	}

	return it, err
}

// itemLine is the SQL for the household's part of item line i: what
// people outside it didn't have.
const itemLine = `(i.total - i.outside_total)`

// itemPortion is the SQL for the part of item line i that is the member
// in parameter user's: of a bill e split by items, theirs of the line;
// else of the household's part of it, in proportion to their part of the
// household's part of the bill.
func itemPortion(user string) string {
	p, own := repositories.Portion("e", user), repositories.Own("e")
	return `CASE WHEN e.split_mode = 'items' THEN ` + repositories.LinePortion("i", "e", user) + `
		WHEN ` + own + ` = 0 OR (` + p + `) = ` + own + ` THEN ` + itemLine + `
		ELSE round(` + itemLine + `::numeric * (` + p + `) / ` + own + `)::bigint END`
}

// conditions builds a WHERE clause from fixed fragments; values only ever
// go in as numbered parameters.
type conditions struct {
	parts []string
	args  []any
}

// add appends a condition whose "?" marks are replaced, in order, by the
// parameters for vals.
func (c *conditions) add(cond string, vals ...any) {
	for _, v := range vals {
		c.args = append(c.args, v)
		cond = strings.Replace(cond, "?", fmt.Sprintf("$%d", len(c.args)), 1)
	}

	c.parts = append(c.parts, cond)
}

func (c *conditions) where() string {
	return "WHERE " + strings.Join(c.parts, " AND ")
}

// likePattern matches s anywhere, with LIKE's wildcards in s taken
// literally (ESCAPE '\').
func likePattern(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
	return "%" + s + "%"
}

// categorized adds the category filter on item rows i (itemRows): in any
// of the categories, in any of the groups (by an item's category or a
// whole expense's group), or without a category or group; any of them.
func categorized(c *conditions, categoryIDs, groupIDs []pgtype.UUID, uncategorized bool) {
	or := &conditions{args: c.args}
	if len(categoryIDs) > 0 {
		or.add("i.category_id = ANY(?)", categoryIDs)
	}

	if len(groupIDs) > 0 {
		or.add(`(i.group_id = ANY(?) OR i.category_id IN (
			SELECT g.id FROM categories g WHERE g.household_id = i.household_id AND g.group_id = ANY(?)))`, groupIDs, groupIDs)
	}

	if uncategorized {
		or.add("(i.category_id IS NULL AND i.group_id IS NULL)")
	}

	if len(or.parts) > 0 {
		c.args = or.args
		c.parts = append(c.parts, "("+strings.Join(or.parts, " OR ")+")")
	}
}

func itemConditions(householdID pgtype.UUID, f models.ItemFilter) *conditions {
	c := &conditions{}
	c.add("i.household_id = ?", householdID)
	categorized(c, f.CategoryIDs, f.GroupIDs, f.Uncategorized)

	if len(f.Sources) > 0 {
		sources := make([]string, len(f.Sources))
		for i, s := range f.Sources {
			sources[i] = string(s)
		}

		c.add("i.category_source = ANY(?)", sources)
	}

	if f.MinTotal != nil {
		c.add("i.total >= ?", int64(*f.MinTotal))
	}

	if f.MaxTotal != nil {
		c.add("i.total <= ?", int64(*f.MaxTotal))
	}

	if !f.From.IsZero() {
		c.add("e.issued_at >= ?", f.From)
	}

	if !f.To.IsZero() {
		c.add("e.issued_at < ?", f.To)
	}

	if f.Query != "" {
		c.match("i.name", f.Query)
	}

	if f.Merchant != "" {
		c.match("e.merchant", f.Merchant)
	}

	if f.Bookmarked {
		bookmarked(c, f.ViewerID)
	}

	switch f.Outside {
	case models.ItemsCounted:
		c.add("i.total <> i.outside_total")
	case models.ItemsOutside:
		c.add("i.outside_total <> 0")
	}

	if f.TaxID != "" {
		c.add("e.tax_id = ?", f.TaxID)
	}

	if f.Currency != "" {
		c.add("e.currency = ?", f.Currency)
	}

	if f.ExpenseID.Valid {
		c.add("i.expense_id = ?", f.ExpenseID)
	}

	if f.OwnerID.Valid {
		c.add(repositories.Involves("e", "?::uuid"), f.OwnerID, f.OwnerID)
	}

	return c
}

// ListItems returns one page of the household's items matching f, sorted
// by f.Sort (newest by default), and how many match in all. limit 0
// means no limit.
func (r *Repository) ListItems(ctx context.Context, householdID pgtype.UUID, f models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error) {
	order, ok := itemOrders[f.Sort]
	if !ok {
		order = itemOrders[models.ItemsNewest]
	}

	c := itemConditions(householdID, f)

	// Filtered by member, each line and the sums carry their part.
	portion := "NULL::bigint"
	if f.OwnerID.Valid {
		c.args = append(c.args, f.OwnerID)
		portion = itemPortion(fmt.Sprintf("$%d::uuid", len(c.args)))
	}

	// The sums are spending: the household's part of each line.
	totals, err := sums(ctx, r.db, `SELECT e.currency, `+issuedDay+`, count(*), sum(`+itemLine+`)::bigint, NULL::bigint,
		sum(`+portion+`)::bigint `+listedFrom+` `+c.where()+` GROUP BY 1, 2`, c.args)
	if err != nil {
		return nil, models.Totals{}, err
	}

	if totals.Count == 0 || offset >= totals.Count {
		return []models.ListedItem{}, totals, nil
	}

	var lim pgtype.Int8
	if limit > 0 {
		lim = pgtype.Int8{Int64: int64(limit), Valid: true}
	}

	args := append(c.args, lim, offset)
	rows, err := r.db.Query(ctx, `SELECT `+listedColumns+`, `+portion+` `+listedFrom+` `+c.where()+
		fmt.Sprintf(` ORDER BY %s LIMIT $%d OFFSET $%d`, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, models.Totals{}, err
	}

	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.ListedItem, error) {
		return scanListed(row)
	})

	return items, totals, err
}

// GetItem returns one of the household's items, or
// repositories.ErrNotFound.
func (r *Repository) GetItem(ctx context.Context, householdID, id pgtype.UUID) (models.ListedItem, error) {
	it, err := scanListed(r.db.QueryRow(ctx, `SELECT `+listedColumns+`, NULL::bigint `+listedFrom+`
		WHERE i.id = $1 AND i.household_id = $2 AND NOT i.missing`, id, householdID))
	if err != nil {
		return models.ListedItem{}, repositories.NotFound(err)
	}

	return it, nil
}
