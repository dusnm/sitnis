// Package expenses stores expenses and their items.
//
// Access is by household: every method that reads or changes an expense
// takes the acting user's household and only sees that household's
// expenses, whoever added them. owner_id is the member whose expense it
// is, added_by who entered it: a member may add one for another.
package expenses

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// ErrDuplicateInvoice means the household (or the user) already has an
// expense with this invoice number: the receipt was imported before.
var ErrDuplicateInvoice = errors.New("invoice already imported")

// ErrIDTaken means an expense or item outside the household has this ID.
var ErrIDTaken = errors.New("ID already in use")

// ErrNotMember means an expense's owner isn't a member of its household.
var ErrNotMember = errors.New("owner is not a member of the household")

// ownerMember is the foreign key that keeps an expense's owner a member of
// its household. It is deferred, so a violation shows at commit.
const ownerMember = "expenses_owner_member_fkey"

// checkMember returns ErrNotMember unless userID is a member of the
// household. ownerMember would refuse it too, but only at commit, which a
// transaction nested in another doesn't reach.
func checkMember(ctx context.Context, tx pgx.Tx, householdID, userID pgtype.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM household_members WHERE household_id = $1 AND user_id = $2)`,
		householdID, userID).Scan(&ok); err != nil {
		return err
	}

	if !ok {
		return ErrNotMember
	}

	return nil
}

// notMember maps a violation of ownerMember to ErrNotMember.
func notMember(err error) error {
	if repositories.IsForeignKeyViolation(err, ownerMember) {
		return ErrNotMember
	}

	return err
}

// ErrReceiptReadOnly means the expense was imported from a receipt, whose
// details can't be edited.
var ErrReceiptReadOnly = errors.New("receipt expenses can't be edited")

// Repository reads and writes the expenses and expense_items tables.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Insert stores an expense with its items in s's household, as e.OwnerID's
// (s.UserID's when invalid), added by s.UserID. An owner outside the
// household returns ErrNotMember. Inserting an ID the household already has is a no-op, so
// client retries are safe; an ID outside it returns ErrIDTaken. An
// invoice number the household (or the user) already has returns
// ErrDuplicateInvoice. Items without an ID get one.
func (r *Repository) Insert(ctx context.Context, s models.Scope, e models.Expense) error {
	owner := e.OwnerID
	if !owner.Valid {
		owner = s.UserID
	}

	return notMember(repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		// An existing ID: a retry when it's the household's.
		var household pgtype.UUID
		err := tx.QueryRow(ctx, `SELECT household_id FROM expenses WHERE id = $1`, e.ID).Scan(&household)
		switch {
		case err == nil && household == s.HouseholdID:
			return nil
		case err == nil:
			return ErrIDTaken
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}

		if owner != s.UserID {
			if err := checkMember(ctx, tx, s.HouseholdID, owner); err != nil {
				return err
			}
		}

		if e.InvoiceNumber != "" {
			var dup bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM expenses WHERE household_id = $1 AND invoice_number = $2)`,
				s.HouseholdID, e.InvoiceNumber).Scan(&dup); err != nil {
				return err
			}

			if dup {
				return ErrDuplicateInvoice
			}
		}

		tag, err := tx.Exec(ctx, `
			INSERT INTO expenses (id, owner_id, household_id, invoice_number, issued_at, total, currency, tax_id, merchant, location, url, category_group_id, added_by,
				invoice_type, payment_methods)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, NULLIF($8, ''), $9, NULLIF($10, ''), NULLIF($11, ''), $12, $13, $14, $15)
			ON CONFLICT (id) DO NOTHING`,
			e.ID, owner, s.HouseholdID, e.InvoiceNumber, e.IssuedAt, e.Total, e.Currency, e.TaxID, e.Merchant, e.Location, e.URL,
			wholeBillGroup(e), s.UserID, invoiceType(e.InvoiceType), e.PaymentMethods)
		if repositories.IsUniqueViolation(err, "expenses_owner_id_invoice_number_key") {
			return ErrDuplicateInvoice
		}

		if err != nil {
			return err
		}

		if tag.RowsAffected() == 0 {
			// Inserted concurrently: a retry racing itself, or another
			// household's.
			if err := tx.QueryRow(ctx, `SELECT household_id FROM expenses WHERE id = $1`, e.ID).Scan(&household); err != nil {
				return err
			}

			if household != s.HouseholdID {
				return ErrIDTaken
			}

			return nil
		}

		return insertItems(ctx, tx, owner, s.HouseholdID, e.ID, e.Items)
	}))
}

// columns selects an expense row; optional text columns read as "".
const columns = `e.id, e.owner_id, e.added_by, e.household_id, COALESCE(e.invoice_number, ''), e.issued_at, e.total, e.currency,
	COALESCE(e.tax_id, ''), e.merchant, COALESCE(e.location, ''), COALESCE(e.url, ''), e.category_group_id,
	COALESCE(e.split_mode, ''), e.invoice_type, e.payment_methods, e.subscription_id, e.outside`

// scanExpense reads columns, then any further columns into extra.
func scanExpense(row pgx.Row, extra ...any) (models.Expense, error) {
	var e models.Expense
	var mode string
	var invoiceType pgtype.Int2
	err := row.Scan(append([]any{&e.ID, &e.OwnerID, &e.AddedBy, &e.HouseholdID, &e.InvoiceNumber, &e.IssuedAt, &e.Total, &e.Currency,
		&e.TaxID, &e.Merchant, &e.Location, &e.URL, &e.GroupID, &mode, &invoiceType, &e.PaymentMethods, &e.SubscriptionID, &e.Outside}, extra...)...)
	if mode != "" {
		e.Split = &models.Split{Mode: mode}
	}

	if invoiceType.Valid {
		t := models.VPInvoiceType(invoiceType.Int16)
		e.InvoiceType = &t
	}

	return e, err
}

// invoiceType stores a receipt's invoice type, NULL for none.
func invoiceType(t *models.VPInvoiceType) pgtype.Int2 {
	if t == nil {
		return pgtype.Int2{}
	}

	return pgtype.Int2{Int16: int16(*t), Valid: true}
}

// wholeBillGroup is the group to store for e: its GroupID when it has no
// items, else none.
func wholeBillGroup(e models.Expense) pgtype.UUID {
	if len(e.Items) > 0 {
		return pgtype.UUID{}
	}

	return e.GroupID
}

// Get returns one of the household's expenses with its items, or
// repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, householdID, id pgtype.UUID) (models.Expense, error) {
	e, err := scanExpense(r.db.QueryRow(ctx, `SELECT `+columns+` FROM expenses e WHERE e.id = $1 AND e.household_id = $2`, id, householdID))
	if err != nil {
		return models.Expense{}, repositories.NotFound(err)
	}

	items, err := r.items(ctx, householdID, []pgtype.UUID{id})
	if err != nil {
		return models.Expense{}, err
	}

	e.Items = items[id]

	list := []models.Expense{e}
	if err := r.splits(ctx, householdID, list); err != nil {
		return models.Expense{}, err
	}

	if err := r.plans(ctx, householdID, list); err != nil {
		return models.Expense{}, err
	}

	return list[0], nil
}

// expenseOrders are the ORDER BY clauses of the sorts; expense ID breaks
// ties so pages are stable.
var expenseOrders = map[models.ItemSort]string{
	models.ItemsNewest:    "e.issued_at DESC, e.id DESC",
	models.ItemsOldest:    "e.issued_at ASC, e.id ASC",
	models.ItemsTotalDesc: "e.total DESC, e.id DESC",
	models.ItemsTotalAsc:  "e.total ASC, e.id ASC",
}

// expenseConditions is the WHERE clause for f, and, when f filters by
// items, the condition an item of e must meet (with i for its itemRows
// line, so an expense without items stands as one), to use again in the
// same query: its parameters are among c's.
func expenseConditions(householdID pgtype.UUID, f models.ExpenseFilter) (c *conditions, item string) {
	c = &conditions{}
	c.add("e.household_id = ?", householdID)

	if !f.From.IsZero() {
		c.add("e.issued_at >= ?", f.From)
	}

	if !f.To.IsZero() {
		c.add("e.issued_at < ?", f.To)
	}

	if f.OwnerID.Valid {
		c.add(repositories.Involves("e", "?::uuid"), f.OwnerID, f.OwnerID)
	}

	if f.Merchant != "" {
		c.match("e.merchant", f.Merchant)
	}

	if f.Bookmarked {
		bookmarked(c, f.ViewerID)
	}

	if f.MinTotal != nil {
		c.add("e.total >= ?", int64(*f.MinTotal))
	}

	if f.MaxTotal != nil {
		c.add("e.total <= ?", int64(*f.MaxTotal))
	}

	if !f.ItemFilters() {
		return c, ""
	}

	// The item's own conditions, built apart and then moved into c, so
	// their parameter numbers follow c's.
	ic := &conditions{args: c.args}
	ic.add("i.expense_id = e.id AND i.household_id = e.household_id")
	categorized(ic, f.CategoryIDs, f.GroupIDs, f.Uncategorized)

	if f.Query != "" {
		ic.match("i.name", f.Query)
	}

	c.args = ic.args
	item = strings.Join(ic.parts, " AND ")
	c.parts = append(c.parts, "EXISTS (SELECT 1 FROM "+itemRows+" i WHERE "+item+")")

	return c, item
}

// List returns a page of the household's expenses matching f with their
// items, sorted by f.Sort (newest by default), and how many match in all
// with their sums by currency. With item filters, each expense's Matched
// is the sum of its items that meet them, and so is each sum's.
func (r *Repository) List(ctx context.Context, householdID pgtype.UUID, f models.ExpenseFilter) ([]models.Expense, models.Totals, error) {
	order, ok := expenseOrders[f.Sort]
	if !ok {
		order = expenseOrders[models.ItemsNewest]
	}

	c, item := expenseConditions(householdID, f)

	matched := "NULL::bigint"
	if item != "" {
		matched = "(SELECT COALESCE(sum(i.total - i.outside_total), 0) FROM " + itemRows + " i WHERE " + item + ")"
	}

	// Filtered by member, each expense and the sums carry their part.
	portion := "NULL::bigint"
	if f.OwnerID.Valid {
		c.args = append(c.args, f.OwnerID)
		portion = repositories.Portion("e", fmt.Sprintf("$%d::uuid", len(c.args)))
	}

	totals, err := sums(ctx, r.db, `SELECT e.currency, `+issuedDay+`, count(*), sum(`+repositories.Own("e")+`)::bigint, sum(`+matched+`)::bigint,
		sum(`+portion+`)::bigint
		FROM expenses e `+c.where()+` GROUP BY 1, 2`, c.args)
	if err != nil {
		return nil, models.Totals{}, err
	}

	total := totals.Count
	if total == 0 || f.Offset >= total {
		return []models.Expense{}, totals, nil
	}

	var limit pgtype.Int8
	if f.Limit > 0 {
		limit = pgtype.Int8{Int64: int64(f.Limit), Valid: true}
	}

	args := append(c.args, limit, max(f.Offset, 0))
	rows, err := r.db.Query(ctx, `SELECT `+columns+`, `+matched+`, `+portion+` FROM expenses e `+c.where()+
		fmt.Sprintf(` ORDER BY %s LIMIT $%d OFFSET $%d`, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, models.Totals{}, err
	}

	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Expense, error) {
		var m, p pgtype.Int8
		e, err := scanExpense(row, &m, &p)
		if m.Valid {
			a := models.Amount(m.Int64)
			e.Matched = &a
		}
		if p.Valid {
			a := models.Amount(p.Int64)
			e.Portion = &a
		}

		return e, err
	})
	if err != nil || len(list) == 0 {
		return list, totals, err
	}

	ids := make([]pgtype.UUID, len(list))
	for i, e := range list {
		ids[i] = e.ID
	}

	items, err := r.items(ctx, householdID, ids)
	if err != nil {
		return nil, models.Totals{}, err
	}

	for i := range list {
		list[i].Items = items[list[i].ID]
	}

	if err := r.splits(ctx, householdID, list); err != nil {
		return nil, models.Totals{}, err
	}

	if err := r.plans(ctx, householdID, list); err != nil {
		return nil, models.Totals{}, err
	}

	return list, totals, nil
}

// issuedDay is the SQL for the Belgrade day of expense e: the day whose
// NBS list its amounts convert at.
const issuedDay = `(e.issued_at AT TIME ZONE 'Europe/Belgrade')::date`

// sums runs a query grouped by currency and day (currency, day, count,
// total, matched total or NULL, portion or NULL) and adds up each
// currency's days, the largest sum first; each keeps its Days.
func sums(ctx context.Context, db repositories.DBTX, query string, args []any) (models.Totals, error) {
	rows, err := db.Query(ctx, query+` ORDER BY 1, 2`, args...)
	if err != nil {
		return models.Totals{}, err
	}

	defer rows.Close()

	// add adds v to *sum (nil until a value comes), and returns v.
	add := func(sum **models.Amount, v pgtype.Int8) *models.Amount {
		if !v.Valid {
			return nil
		}
		a := models.Amount(v.Int64)
		if *sum == nil {
			*sum = new(models.Amount)
		}
		**sum += a

		return &a
	}

	var list []models.CurrencySum
	for rows.Next() {
		var cur string
		var day pgtype.Date
		var count int
		var total int64
		var m, p pgtype.Int8
		if err := rows.Scan(&cur, &day, &count, &total, &m, &p); err != nil {
			return models.Totals{}, err
		}

		if n := len(list); n == 0 || list[n-1].Currency != cur {
			list = append(list, models.CurrencySum{Currency: cur})
		}
		s := &list[len(list)-1]
		s.Count += count
		s.Total += models.Amount(total)
		s.Days = append(s.Days, models.DaySum{Day: day.Time, Total: models.Amount(total), Matched: add(&s.Matched, m), Portion: add(&s.Portion, p)})
	}
	if err := rows.Err(); err != nil {
		return models.Totals{}, err
	}

	slices.SortStableFunc(list, func(a, b models.CurrencySum) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Currency, b.Currency))
	})

	t := models.Totals{Sums: list}
	for _, s := range list {
		t.Count += s.Count
	}

	return t, nil
}

// items returns the items of the given expenses, by expense, in ID order.
func (r *Repository) items(ctx context.Context, householdID pgtype.UUID, expenseIDs []pgtype.UUID) (map[pgtype.UUID][]models.Item, error) {
	rows, err := r.db.Query(ctx, `
		SELECT i.id, i.expense_id, i.owner_id, i.household_id, i.category_id, i.name, i.quantity, i.total,
			i.outside_quantity, i.outside_total, COALESCE(i.gtin, ''), COALESCE(i.category_source, ''), COALESCE(c.name, '')
		FROM expense_items i
		LEFT JOIN categories c ON c.id = i.category_id AND c.household_id = i.household_id
		WHERE i.household_id = $1 AND i.expense_id = ANY($2)
		ORDER BY i.expense_id, i.id`, householdID, expenseIDs)
	if err != nil {
		return nil, err
	}

	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Item, error) {
		var it models.Item
		err := row.Scan(&it.ID, &it.ExpenseID, &it.OwnerID, &it.HouseholdID, &it.CategoryID, &it.Name, &it.Quantity, &it.Total,
			&it.OutsideQuantity, &it.OutsideTotal, &it.GTIN, &it.CategorySource, &it.CategoryName)

		return it, err
	})
	if err != nil {
		return nil, err
	}

	splits, err := lineSplits(ctx, r.db, householdID, expenseIDs)
	if err != nil {
		return nil, err
	}

	out := make(map[pgtype.UUID][]models.Item, len(expenseIDs))
	for _, it := range items {
		it.Split = splits[it.ID]
		out[it.ExpenseID] = append(out[it.ExpenseID], it)
	}

	return out, nil
}

// Update replaces a manual expense's fields (time, total, currency,
// merchant, without items its group, and with a valid e.OwnerID its owner)
// and items; any member may. Its split and payment plan are spread over
// the new total (and end when it isn't positive). A receipt expense returns
// ErrReceiptReadOnly: its details come from the receipt. Unknown expenses
// give repositories.ErrNotFound, an owner outside the household
// ErrNotMember.
func (r *Repository) Update(ctx context.Context, householdID pgtype.UUID, e models.Expense) error {
	return notMember(repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var receipt bool
		var owner pgtype.UUID
		err := tx.QueryRow(ctx, `
			SELECT invoice_number IS NOT NULL, owner_id FROM expenses
			WHERE id = $1 AND household_id = $2 FOR UPDATE`, e.ID, householdID).Scan(&receipt, &owner)
		if err != nil {
			return repositories.NotFound(err)
		}

		if receipt {
			return ErrReceiptReadOnly
		}

		if e.OwnerID.Valid && e.OwnerID != owner {
			if err := checkMember(ctx, tx, householdID, e.OwnerID); err != nil {
				return err
			}

			owner = e.OwnerID
		}

		// The items' owner follows the expense's (ON UPDATE CASCADE).
		if _, err := tx.Exec(ctx, `
			UPDATE expenses SET issued_at = $3, total = $4, currency = $5, merchant = $6, category_group_id = $7, owner_id = $8,
				-- What people outside the household had of a bill without
				-- items stays while its total does; with items, syncOutside
				-- sums the lines below.
				outside = CASE WHEN total = $4 THEN outside ELSE 0 END
			WHERE id = $1 AND household_id = $2`,
			e.ID, householdID, e.IssuedAt, e.Total, e.Currency, e.Merchant, wholeBillGroup(e), owner); err != nil {
			return err
		}

		if err := recomputePlan(ctx, tx, e.ID, e.Total); err != nil {
			return err
		}

		if err := replaceItems(ctx, tx, owner, householdID, e.ID, e.Items); err != nil {
			return err
		}

		// Spreads the split over the new total, less the outside share.
		return syncOutside(ctx, tx, e.ID, owner)
	}))
}

// SetOwner gives one of the household's expenses, receipt or not, to
// another member, with its items; it returns the previous owner. An
// owner outside the household is ErrNotMember, an unknown expense
// repositories.ErrNotFound.
func (r *Repository) SetOwner(ctx context.Context, householdID, id, ownerID pgtype.UUID) (pgtype.UUID, error) {
	var previous pgtype.UUID
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT owner_id FROM expenses WHERE id = $1 AND household_id = $2 FOR UPDATE`, id, householdID).Scan(&previous)
		if err != nil {
			return repositories.NotFound(err)
		}

		if previous == ownerID {
			return nil
		}

		if err := checkMember(ctx, tx, householdID, ownerID); err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `UPDATE expenses SET owner_id = $3 WHERE id = $1 AND household_id = $2`, id, householdID, ownerID)

		return err
	})

	return previous, notMember(err)
}

// ErrHasItems means an expense with items can't have a group: its items'
// categories say what it was spent on.
var ErrHasItems = errors.New("expense has items")

// SetGroup puts one of the household's expenses without items in a
// category group (invalid: none). An expense with items is ErrHasItems,
// an unknown one repositories.ErrNotFound. The group must be the
// household's; the service checks.
func (r *Repository) SetGroup(ctx context.Context, householdID, id, groupID pgtype.UUID) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var items bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM expense_items i WHERE i.expense_id = e.id)
			FROM expenses e WHERE e.id = $1 AND e.household_id = $2 FOR UPDATE`, id, householdID).Scan(&items)
		if err != nil {
			return repositories.NotFound(err)
		}

		if items {
			return ErrHasItems
		}

		_, err = tx.Exec(ctx, `UPDATE expenses SET category_group_id = $3 WHERE id = $1 AND household_id = $2`, id, householdID, groupID)

		return err
	})
}

// ReplaceItems replaces an expense's items. Items without an ID get one.
// Unknown expenses give repositories.ErrNotFound.
func (r *Repository) ReplaceItems(ctx context.Context, householdID, expenseID pgtype.UUID, items []models.Item) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		owner, err := expenseOwner(ctx, tx, householdID, expenseID)
		if err != nil {
			return err
		}

		if err := replaceItems(ctx, tx, owner, householdID, expenseID, items); err != nil {
			return err
		}

		return syncOutside(ctx, tx, expenseID, owner)
	})
}

// expenseOwner returns the owner of one of the household's expenses, or
// repositories.ErrNotFound.
func expenseOwner(ctx context.Context, tx pgx.Tx, householdID, expenseID pgtype.UUID) (pgtype.UUID, error) {
	var owner pgtype.UUID
	err := tx.QueryRow(ctx, `SELECT owner_id FROM expenses WHERE id = $1 AND household_id = $2`, expenseID, householdID).Scan(&owner)

	return owner, repositories.NotFound(err)
}

// replaceItems deletes an expense's items and copies in new ones.
func replaceItems(ctx context.Context, tx pgx.Tx, ownerID, householdID, expenseID pgtype.UUID, items []models.Item) error {
	kept, err := outsideLines(ctx, tx, expenseID)
	if err != nil {
		return err
	}

	// Lines that stay keep what people outside the household had of them.
	items = slices.Clone(items)
	keepOutside(items, kept)
	if _, err := tx.Exec(ctx, `DELETE FROM expense_items WHERE expense_id = $1 AND household_id = $2`, expenseID, householdID); err != nil {
		return err
	}

	if len(items) > 0 {
		// Its items now say what it was spent on.
		if _, err := tx.Exec(ctx, `
			UPDATE expenses SET category_group_id = NULL
			WHERE id = $1 AND household_id = $2 AND category_group_id IS NOT NULL`, expenseID, householdID); err != nil {
			return err
		}
	}

	return insertItems(ctx, tx, ownerID, householdID, expenseID, items)
}

// insertItems copies in an expense's items (ownerID is the expense's
// owner); those without an ID get one. GTIN and CategorySource are stored
// as given ("" as NULL).
func insertItems(ctx context.Context, tx pgx.Tx, ownerID, householdID, expenseID pgtype.UUID, items []models.Item) error {
	if len(items) == 0 {
		return nil
	}

	rows := make([][]any, 0, len(items))
	for _, it := range items {
		id := it.ID
		if !id.Valid {
			id = models.NewID()
		}

		rows = append(rows, []any{id, expenseID, ownerID, householdID, it.CategoryID, it.Name, it.Quantity, it.Total,
			it.OutsideQuantity, it.OutsideTotal, nullable(it.GTIN), nullable(string(it.CategorySource))})
	}

	_, err := tx.CopyFrom(ctx, pgx.Identifier{"expense_items"},
		[]string{"id", "expense_id", "owner_id", "household_id", "category_id", "name", "quantity", "total",
			"outside_quantity", "outside_total", "gtin", "category_source"},
		pgx.CopyFromRows(rows))
	if repositories.IsUniqueViolation(err, "expense_items_pkey") {
		return ErrIDTaken
	}
	if err != nil {
		return err
	}

	// Lines kept from before keep who had them (see keepOutside); the
	// amounts are spread again when the split is (syncOutside).
	for i, it := range items {
		if len(it.Split) == 0 {
			continue
		}

		if err := insertLineSplit(ctx, tx, householdID, expenseID, rows[i][0].(pgtype.UUID), it.Split); err != nil {
			return err
		}
	}

	return nil
}

// SetItemCategory sets or clears (invalid categoryID) an item's category:
// a member's choice, which automatic categorization then leaves alone.
// Unknown items give repositories.ErrNotFound. The same-household foreign
// key refuses another household's category.
func (r *Repository) SetItemCategory(ctx context.Context, householdID, itemID, categoryID pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE expense_items SET category_id = $3, category_source = 'user'
		WHERE id = $1 AND household_id = $2`, itemID, householdID, categoryID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// ItemsToCategorize returns up to limit items that automatic
// categorization may set (no category source, or an automatic one), of
// the household (invalid: of every household), in ID order after
// afterID (invalid: from the start), with their expense's shop. Only ID,
// OwnerID, HouseholdID, CategoryID, Name, GTIN and CategorySource are
// set.
func (r *Repository) ItemsToCategorize(ctx context.Context, householdID, afterID pgtype.UUID, limit int) ([]models.ShopItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT i.id, i.owner_id, i.household_id, i.category_id, i.name, COALESCE(i.gtin, ''), COALESCE(i.category_source, ''),
			COALESCE(e.tax_id, ''), e.merchant
		FROM expense_items i JOIN expenses e ON e.id = i.expense_id
		WHERE (i.category_source IS NULL OR i.category_source IN ('learned', 'price_list', 'shop'))
		  AND ($3::uuid IS NULL OR i.household_id = $3)
		  AND ($1::uuid IS NULL OR i.id > $1)
		ORDER BY i.id
		LIMIT $2`, afterID, limit, householdID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.ShopItem, error) {
		var it models.ShopItem
		err := row.Scan(&it.ID, &it.OwnerID, &it.HouseholdID, &it.CategoryID, &it.Name, &it.GTIN, &it.CategorySource,
			&it.Shop.TaxID, &it.Shop.Name)

		return it, err
	})
}

// SetAutoCategories stores categories set automatically, with each
// item's CategorySource (learned, price_list or shop; none clears a
// learned category nothing backs any more). An item a member
// categorized in the meantime, or that moved to another household, is
// left alone.
func (r *Repository) SetAutoCategories(ctx context.Context, items []models.Item) error {
	if len(items) == 0 {
		return nil
	}

	ids := make([]pgtype.UUID, len(items))
	households := make([]pgtype.UUID, len(items))
	cats := make([]pgtype.UUID, len(items))
	sources := make([]string, len(items))
	for i, it := range items {
		ids[i], households[i], cats[i] = it.ID, it.HouseholdID, it.CategoryID
		sources[i] = string(it.CategorySource)
		if it.CategorySource == models.CategoryByUser {
			sources[i] = string(models.CategoryByPriceList)
		}
	}

	_, err := r.db.Exec(ctx, `
		UPDATE expense_items i SET category_id = u.category_id, category_source = NULLIF(u.source, '')
		FROM unnest($1::uuid[], $2::uuid[], $3::uuid[], $4::text[]) AS u (id, household_id, category_id, source)
		WHERE i.id = u.id AND i.household_id = u.household_id
		  AND (i.category_source IS NULL OR i.category_source IN ('learned', 'price_list', 'shop'))`,
		ids, households, cats, sources)

	return err
}

// nullable stores "" as NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}

	return s
}

// Delete removes one of the household's expenses and its items; any
// member may. Unknown expenses give repositories.ErrNotFound.
func (r *Repository) Delete(ctx context.Context, householdID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM expenses WHERE id = $1 AND household_id = $2`, id, householdID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// ReceiptState returns a receipt expense's verification link, whether its
// items were already fetched, and its stored journal. A manual expense
// has no link (""). Unknown expenses give repositories.ErrNotFound.
func (r *Repository) ReceiptState(ctx context.Context, householdID, id pgtype.UUID) (models.ReceiptState, error) {
	var link, journal pgtype.Text
	var out models.ReceiptState

	err := r.db.QueryRow(ctx, `
		SELECT e.url, EXISTS (SELECT 1 FROM expense_items i WHERE i.expense_id = e.id), e.journal
		FROM expenses e WHERE e.id = $1 AND e.household_id = $2`, id, householdID).
		Scan(&link, &out.Fetched, &journal)
	if err != nil {
		return models.ReceiptState{}, repositories.NotFound(err)
	}

	out.Link = link.String
	if journal.Valid {
		out.Journal = &journal.String
	}

	return out, nil
}

// SetJournal stores a receipt expense's journal ("" when the portal had
// none), leaving its items as they are. Unknown expenses give
// repositories.ErrNotFound.
func (r *Repository) SetJournal(ctx context.Context, householdID, id pgtype.UUID, journal string) error {
	tag, err := r.db.Exec(ctx, `UPDATE expenses SET journal = $3 WHERE id = $1 AND household_id = $2`, id, householdID, journal)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// ApplyReceipt stores what the portal says about a receipt expense: the
// seller, how it was paid and the items (replacing any), in one
// transaction. Item IDs are generated; barcodes and categories are stored
// as the items carry them.
func (r *Repository) ApplyReceipt(ctx context.Context, householdID, id pgtype.UUID, rc models.Receipt) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var owner pgtype.UUID
		err := tx.QueryRow(ctx, `
			UPDATE expenses SET tax_id = NULLIF($3, ''), merchant = $4, location = NULLIF($5, ''),
				category_group_id = CASE WHEN $6 THEN NULL ELSE category_group_id END,
				payment_methods = $7, journal = $8
			WHERE id = $1 AND household_id = $2
			RETURNING owner_id`,
			id, householdID, rc.TaxID, rc.Merchant, rc.Location, len(rc.Items) > 0, rc.PaymentMethods, rc.Journal).Scan(&owner)
		if err != nil {
			return repositories.NotFound(err)
		}

		kept, err := outsideLines(ctx, tx, id)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM expense_items WHERE expense_id = $1 AND household_id = $2`, id, householdID); err != nil {
			return err
		}

		items := make([]models.Item, len(rc.Items))
		for i, it := range rc.Items {
			it.ID = models.NewID()
			items[i] = it
		}

		// Fetched again (for its journal), the same lines keep what people
		// outside the household had of them.
		keepOutside(items, kept)
		if err := insertItems(ctx, tx, owner, householdID, id, items); err != nil {
			return err
		}

		return syncOutside(ctx, tx, id, owner)
	})
}

// PendingReceipts lists receipt expenses (with a verification link) that
// have no items yet, oldest first, then those fetched without their
// journal (before 1.6.0 it wasn't stored), across all households: the
// work for the receipt background jobs.
func (r *Repository) PendingReceipts(ctx context.Context, limit int) ([]models.ReceiptRef, error) {
	rows, err := r.db.Query(ctx, `
		SELECT e.household_id, e.id FROM expenses e
		CROSS JOIN LATERAL (SELECT NOT EXISTS (SELECT 1 FROM expense_items i WHERE i.expense_id = e.id) AS no_items) x
		WHERE e.url IS NOT NULL AND (x.no_items OR e.journal IS NULL)
		ORDER BY x.no_items DESC, e.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.ReceiptRef, error) {
		var ref models.ReceiptRef
		err := row.Scan(&ref.HouseholdID, &ref.ExpenseID)

		return ref, err
	})
}
