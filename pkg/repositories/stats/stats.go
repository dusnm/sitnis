// Package stats sums a household's spending for reports. Amounts stay in
// their own currencies; the reports service converts them.
package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Filter selects expenses: a household's, issued in [From, To), and only
// the bills Owner has a part of when Owner is valid, counting that part.
type Filter struct {
	HouseholdID pgtype.UUID
	Owner       pgtype.UUID
	From, To    time.Time
}

// CurrencyTotal is spending in one currency.
type CurrencyTotal struct {
	Currency string
	Total    int64
	Count    int
}

// CategoryTotal is spending in one category and currency. Category is
// invalid for uncategorized spending: items without a category, and what
// an expense's items don't account for (no items yet, or totals that
// don't add up); and for WholeBill, receipts without items in Group.
type CategoryTotal struct {
	Category pgtype.UUID
	Name     string
	Currency string
	Total    int64
	// Group is the category's group, or the receipts' for WholeBill
	// (invalid for uncategorized spending), with its name.
	Group     pgtype.UUID
	GroupName string
	WholeBill bool
}

// BucketTotal is spending in one time bucket and currency.
type BucketTotal struct {
	Start    time.Time // the bucket's first day, as a date
	Currency string
	Total    int64
}

// MerchantTotal is spending at one merchant: by tax ID (PIB) when known,
// else by name.
type MerchantTotal struct {
	TaxID    string
	Name     string
	Currency string
	Total    int64
	Count    int
}

// ItemTotal is one item line, with what it's shown with.
type ItemTotal struct {
	ID        pgtype.UUID
	ExpenseID pgtype.UUID
	Name      string
	Quantity  models.Quantity
	Total     int64
	Currency  string
	Merchant  string
	IssuedAt  time.Time
}

// MemberTotal is one member's spending: their parts of the bills.
type MemberTotal struct {
	Owner    pgtype.UUID
	Currency string
	Total    int64
}

// Repository queries spending.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// scoped are the filtered expenses, as a CTE named e. Filtered by owner
// ($4), they are the bills that member has a part of, and total is that
// part (see repositories.Portion); bill is always the whole bill.
var scoped = `e AS (
	SELECT x.id, x.owner_id, x.total AS bill,
		CASE WHEN $4::uuid IS NULL THEN x.total ELSE ` + repositories.Portion("x", "$4::uuid") + ` END AS total,
		x.currency, x.issued_at, x.tax_id, x.merchant, x.category_group_id
	FROM expenses x
	WHERE x.household_id = $1 AND x.issued_at >= $2 AND x.issued_at < $3
		AND ($4::uuid IS NULL OR ` + repositories.Involves("x", "$4::uuid") + `)
)`

// share is the SQL for item line i's part that is e's member's: all of
// it unless the bill is split, else in proportion to their part.
const share = `CASE WHEN e.total = e.bill OR e.bill = 0 THEN i.total
	ELSE round(i.total::numeric * e.total / e.bill)::bigint END`

func args(f Filter) []any {
	var owner any
	if f.Owner.Valid {
		owner = f.Owner
	}

	return []any{f.HouseholdID, f.From, f.To, owner}
}

// Totals sums spending and counts expenses, per currency.
func (r *Repository) Totals(ctx context.Context, f Filter) ([]CurrencyTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped+`
		SELECT currency, sum(total)::bigint, count(*)::int FROM e GROUP BY currency ORDER BY currency`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[CurrencyTotal])
}

// Categories sums spending per category and currency, from item line
// totals; a receipt without items counts in its group (WholeBill), and
// what items don't account for is uncategorized, so the sums match
// Totals.
func (r *Repository) Categories(ctx context.Context, f Filter) ([]CategoryTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped+`,
		raw AS (
			SELECT i.expense_id, i.category_id, sum(i.total) AS total,
				sum(`+share+`) AS part
			FROM expense_items i JOIN e ON e.id = i.expense_id
			WHERE i.household_id = $1
			GROUP BY 1, 2
		),
		-- A member's part of a split bill, spread over its lines: rounding
		-- leaves a para or two, which go to the largest line when the
		-- items make up the whole bill (else to what they don't cover).
		lines AS (
			SELECT r.expense_id, r.category_id,
				r.part + CASE WHEN e.total <> e.bill
					AND sum(r.total) OVER w = e.bill
					AND row_number() OVER (w ORDER BY abs(r.total) DESC, r.category_id NULLS LAST) = 1
					THEN e.total - sum(r.part) OVER w ELSE 0 END AS total
			FROM raw r JOIN e ON e.id = r.expense_id
			WINDOW w AS (PARTITION BY r.expense_id)
		),
		covered AS (SELECT expense_id, sum(total) AS total FROM lines GROUP BY 1),
		parts AS (
			SELECT e.currency, l.category_id, NULL::uuid AS bill_group, l.total FROM e JOIN lines l ON l.expense_id = e.id
			UNION ALL
			SELECT e.currency, NULL, CASE WHEN c.total IS NULL THEN e.category_group_id END, e.total - COALESCE(c.total, 0)
			FROM e LEFT JOIN covered c ON c.expense_id = e.id
			WHERE e.total <> COALESCE(c.total, 0)
		)
		SELECT p.category_id, COALESCE(c.name, ''), p.currency, sum(p.total)::bigint, g.id, COALESCE(g.name, ''),
			p.bill_group IS NOT NULL
		FROM parts p
		LEFT JOIN categories c ON c.id = p.category_id AND c.household_id = $1
		LEFT JOIN category_groups g ON g.id = COALESCE(c.group_id, p.bill_group) AND g.household_id = $1
		GROUP BY 1, 2, 3, 5, 6, 7
		HAVING sum(p.total) <> 0`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryTotal])
}

// Buckets sums spending per bucket ("day", "week" from Monday, or
// "month") of the expenses' local time in tz, and currency.
func (r *Repository) Buckets(ctx context.Context, f Filter, bucket, tz string) ([]BucketTotal, error) {
	switch bucket {
	case "day", "week", "month":
	default:
		return nil, fmt.Errorf("stats: bucket %q", bucket)
	}

	rows, err := r.db.Query(ctx, `WITH `+scoped+`
		SELECT date_trunc($5, issued_at AT TIME ZONE $6)::date AS start, currency, sum(total)::bigint
		FROM e GROUP BY 1, 2 ORDER BY 1, 2`, append(args(f), bucket, tz)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[BucketTotal])
}

// Merchants sums spending per merchant and currency, with the number of
// expenses; a merchant is its PIB when known, else its name ignoring case.
func (r *Repository) Merchants(ctx context.Context, f Filter) ([]MerchantTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped+`
		SELECT COALESCE(tax_id, ''), max(merchant), currency, sum(total)::bigint, count(*)::int
		FROM e WHERE btrim(merchant) <> '' OR tax_id IS NOT NULL
		GROUP BY COALESCE(tax_id, ''), CASE WHEN tax_id IS NULL THEN lower(btrim(merchant)) END, currency`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[MerchantTotal])
}

// TopItems returns the n most expensive item lines in each currency,
// most expensive first. Converting a currency at one rate keeps its
// order, so the overall top n are among these.
func (r *Repository) TopItems(ctx context.Context, f Filter, n int) ([]ItemTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped+`,
		ranked AS (
			SELECT i.id, i.expense_id, i.name, i.quantity, `+share+` AS total, e.currency, e.merchant, e.issued_at,
				row_number() OVER (PARTITION BY e.currency ORDER BY `+share+` DESC, i.id) AS n
			FROM expense_items i JOIN e ON e.id = i.expense_id
			WHERE i.household_id = $1 AND i.total > 0 AND `+share+` > 0
		)
		SELECT id, expense_id, name, quantity, total, currency, merchant, issued_at
		FROM ranked WHERE n <= $5
		ORDER BY currency, total DESC, id`, append(args(f), n)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[ItemTotal])
}

// Members sums spending per member, and currency: each member's part of
// the bills (the whole bill for one that isn't split).
func (r *Repository) Members(ctx context.Context, f Filter) ([]MemberTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped+`,
		others AS (
			SELECT s.expense_id, sum(s.amount) AS amount
			FROM expense_splits s JOIN e ON e.id = s.expense_id
			WHERE s.user_id <> e.owner_id
			GROUP BY 1
		),
		portions AS (
			SELECT e.owner_id AS user_id, e.currency, e.bill - COALESCE(o.amount, 0) AS amount
			FROM e LEFT JOIN others o ON o.expense_id = e.id
			UNION ALL
			SELECT s.user_id, e.currency, s.amount
			FROM expense_splits s JOIN e ON e.id = s.expense_id
			WHERE s.user_id <> e.owner_id
		)
		SELECT user_id, currency, sum(amount)::bigint FROM portions
		WHERE $4::uuid IS NULL OR user_id = $4
		GROUP BY 1, 2`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[MemberTotal])
}

// MemberCount is how many members the household has.
func (r *Repository) MemberCount(ctx context.Context, householdID pgtype.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT count(*)::int FROM household_members WHERE household_id = $1`, householdID).Scan(&n)

	return n, err
}
