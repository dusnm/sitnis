// Package stats sums a household's spending for reports. Amounts stay in
// their own currencies, summed per Day too: the reports service converts
// them at the NBS list in effect on the day they count.
//
// Spending counts in outlays. An expense without a payment plan is one,
// its total when it was issued; one with a plan is one per installment,
// its part of the total and of the plan's fee, at midnight (Belgrade) of
// its date. Counted when bought instead, a planned expense is one outlay
// when it was issued: its total and the plan's whole fee.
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

// Basis is when spending counts.
type Basis string

const (
	// Paid counts an expense when it is paid: a planned one installment
	// by installment. The default.
	Paid Basis = "paid"
	// Bought counts an expense in full, its plan's fee too, when it was
	// issued.
	Bought Basis = "bought"
)

// Filter selects spending: a household's outlays in [From, To), counted
// by Basis (Paid when empty), and only of the bills Owner has a part of
// when Owner is valid, counting that part.
type Filter struct {
	HouseholdID pgtype.UUID
	Owner       pgtype.UUID
	From, To    time.Time
	Basis       Basis
}

// CurrencyTotal is spending in one currency on one Day (in Belgrade, as
// a date); Count is of the expenses, all of the currency's on its first
// day and 0 on the others, as one is paid on several days.
type CurrencyTotal struct {
	Currency string
	Day      time.Time
	Total    int64
	Count    int
}

// CategoryTotal is spending in one category and currency. Category is
// invalid for uncategorized spending: items without a category, and what
// an expense's items don't account for (no items yet, or totals that
// don't add up); for WholeBill, receipts without items in Group; and for
// Fees, the fees of payment plans.
type CategoryTotal struct {
	Category pgtype.UUID
	Name     string
	Currency string
	Day      time.Time
	Total    int64
	// Group is the category's group, or the receipts' for WholeBill
	// (invalid for uncategorized spending and fees), with its name.
	Group     pgtype.UUID
	GroupName string
	WholeBill bool
	// Fees is the line of payment plans' fees ("Naknade za rate"), in no
	// category or group.
	Fees bool
}

// BucketTotal is spending in one time bucket and currency.
type BucketTotal struct {
	Start    time.Time // the bucket's first day, as a date
	Currency string
	Day      time.Time
	Total    int64
}

// MerchantTotal is spending at one merchant on one Day: by tax ID (PIB)
// when known, else by name. Count is of the expenses, all of the
// merchant's in the currency on its first day and 0 on the others.
type MerchantTotal struct {
	TaxID    string
	Name     string
	Currency string
	Day      time.Time
	Total    int64
	Count    int
}

// ItemTotal is one item line, with what it's shown with. It converts at
// the list of the day it was bought (IssuedAt), even when paid in
// installments.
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

// MemberTotal is one member's spending on one Day: their parts of the
// bills.
type MemberTotal struct {
	Owner    pgtype.UUID
	Currency string
	Day      time.Time
	Total    int64
}

// Installment is one installment of a payment plan, in its expense's
// Currency: Amount is its part of the total and Fee of the plan's fee,
// the filter's member's part of them when it has one.
type Installment struct {
	ExpenseID pgtype.UUID
	Merchant  string
	// N is the installment's number, of Count.
	N, Count    int
	DueOn       time.Time
	Amount, Fee int64
	Currency    string
}

// Repository queries spending.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// day is the SQL for the date in Belgrade of timestamp t: the day whose
// list spending at t converts at.
func day(t string) string {
	return `(` + t + ` AT TIME ZONE 'Europe/Belgrade')::date`
}

// dueAt is the SQL for when installment i is paid: midnight of its date
// in Belgrade.
func dueAt(i string) string {
	return `(` + i + `.due_on::timestamp AT TIME ZONE 'Europe/Belgrade')`
}

// outlays are the filtered expenses' outlays by basis, as a CTE named o:
// n is the installment's number (0 for a whole expense), amount and fee
// what it pays, at when. bill is the expense's total and part the
// filter's member's part of it ($4; all of it without one), see
// repositories.Portion. A planned expense comes with all its
// installments when one of them is in the period, as a member's part of
// one depends on the others (see scaled). A bill is the household's part
// of it (repositories.Own): what people outside it had isn't spending. A
// bill with a plan has none of that, so its installments are all of it.
func outlays(b Basis) string {
	own := repositories.Own("x")
	cols := `x.owner_id, ` + own + ` AS bill,
		CASE WHEN $4::uuid IS NULL THEN ` + own + ` ELSE ` + repositories.Portion("x", "$4::uuid") + ` END AS part,
		x.currency, x.issued_at, x.tax_id, x.merchant, x.category_group_id`
	involves := `($4::uuid IS NULL OR ` + repositories.Involves("x", "$4::uuid") + `)`

	if b == Bought {
		return `o AS (
	SELECT x.id, 0::smallint AS n, ` + own + ` AS amount, COALESCE(p.fee, 0) AS fee, x.issued_at AS at, ` + cols + `
	FROM expenses x LEFT JOIN expense_plans p ON p.expense_id = x.id
	WHERE x.household_id = $1 AND x.issued_at >= $2 AND x.issued_at < $3 AND ` + involves + `
)`
	}

	return `o AS (
	SELECT x.id, 0::smallint AS n, ` + own + ` AS amount, 0::bigint AS fee, x.issued_at AS at, ` + cols + `
	FROM expenses x
	WHERE x.household_id = $1 AND x.issued_at >= $2 AND x.issued_at < $3 AND ` + involves + `
		AND NOT EXISTS (SELECT 1 FROM expense_installments i WHERE i.expense_id = x.id)
	UNION ALL
	SELECT x.id, i.n, i.amount, i.fee, ` + dueAt("i") + `, ` + cols + `
	FROM expense_installments i JOIN expenses x ON x.id = i.expense_id
	WHERE i.household_id = $1 AND ` + involves + `
		AND i.expense_id IN (SELECT d.expense_id FROM expense_installments d
			WHERE d.household_id = $1 AND ` + dueAt("d") + ` >= $2 AND ` + dueAt("d") + ` < $3)
)`
}

// scaled is the SQL for src's outlays (o's columns and a user_id) as
// what they pay of the part of the bill: total and fee. An expense paid
// at once pays the part itself, and the share of its plan's fee (fee ×
// part / bill, rounded half up). A plan's installments are scaled as
// plan.Scale does: the part's share of their sum spread over them in
// proportion by largest remainder (the leftover para to the largest
// remainders, ties to the earlier installment), and the same for their
// fees, so they add up to the shares exactly.
func scaled(src string) string {
	return `SELECT id, n, user_id, owner_id, bill, part, currency, at, issued_at, tax_id, merchant, category_group_id,
		(CASE WHEN n = 0 THEN part WHEN part = bill OR bill <= 0 THEN amount
			ELSE afloor + CASE WHEN row_number() OVER (w ORDER BY arem DESC, n) <= ashare - sum(afloor) OVER w THEN 1 ELSE 0 END
		END)::bigint AS total,
		(CASE WHEN part = bill OR bill <= 0 THEN fee
			ELSE ffloor + CASE WHEN row_number() OVER (w ORDER BY frem DESC, n) <= fshare - sum(ffloor) OVER w THEN 1 ELSE 0 END
		END)::bigint AS fee
	FROM (
		SELECT s.*,
			CASE WHEN asum > 0 THEN div(ashare * amount, asum) ELSE 0 END AS afloor,
			CASE WHEN asum > 0 THEN mod(ashare * amount, asum) ELSE 0 END AS arem,
			CASE WHEN fsum > 0 THEN div(fshare * fee, fsum) ELSE 0 END AS ffloor,
			CASE WHEN fsum > 0 THEN mod(fshare * fee, fsum) ELSE 0 END AS frem
		FROM (
			SELECT r.*,
				CASE WHEN r.bill > 0 AND r.part > 0 THEN div(r.asum * r.part * 2 + r.bill, 2 * r.bill::numeric) ELSE 0 END AS ashare,
				CASE WHEN r.bill > 0 AND r.part > 0 THEN div(r.fsum * r.part * 2 + r.bill, 2 * r.bill::numeric) ELSE 0 END AS fshare
			FROM (
				SELECT q.*, sum(q.amount) OVER (PARTITION BY q.id, q.user_id) AS asum,
					sum(q.fee) OVER (PARTITION BY q.id, q.user_id) AS fsum
				FROM (` + src + `) q
			) r
		) s
	) t
	WINDOW w AS (PARTITION BY id, user_id)`
}

// oColumns are o's columns but part.
const oColumns = `o.id, o.n, o.amount, o.fee, o.at, o.owner_id, o.bill, o.currency, o.issued_at, o.tax_id, o.merchant,
	o.category_group_id`

// scoped are the filtered outlays, as CTEs ending in one named e: id is
// the expense's, n the installment's (0 for an expense paid at once), at
// when it was paid and issued_at when it was bought. Filtered by owner
// ($4), they are of the bills that member has a part of, and total and
// fee are what they pay of that part (see scaled); bill is always the
// whole bill.
func scoped(b Basis) string {
	return outlays(b) + `,
e AS (
	SELECT * FROM (` + scaled(`SELECT o.*, NULL::uuid AS user_id FROM o`) + `) x
	WHERE at >= $2 AND at < $3
)`
}

// line is the SQL for the household's part of item line i: what people
// outside it didn't have.
const line = `(i.total - i.outside_total)`

// share is the SQL for item line i's part that is e's (ex is its
// expenses row): all of the household's part of it (line) unless e pays
// only part of the bill (a member's part, or an installment), else in
// proportion. Of a bill split by items, a member's part is their part of
// the line (repositories.LinePortion), and of an installment its share
// of that.
var share = `CASE WHEN $4::uuid IS NOT NULL AND ex.split_mode = 'items' THEN
		CASE WHEN e.total = e.part THEN ` + mine + `
		ELSE COALESCE(round((` + mine + `)::numeric * e.total / NULLIF(e.part, 0))::bigint, 0) END
	WHEN e.total = e.bill OR e.bill = 0 THEN ` + line + `
	ELSE round(` + line + `::numeric * e.total / e.bill)::bigint END`

// mine is the SQL for the filter's member's part of item line i of ex,
// split by items.
var mine = repositories.LinePortion("i", "ex", "$4::uuid")

func args(f Filter) []any {
	var owner any
	if f.Owner.Valid {
		owner = f.Owner
	}

	return []any{f.HouseholdID, f.From, f.To, owner}
}

// Totals sums spending, plans' fees included, per currency and day, and
// counts expenses per currency.
func (r *Repository) Totals(ctx context.Context, f Filter) ([]CurrencyTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped(f.Basis)+`,
		t AS (
			SELECT currency, `+day("at")+` AS day, sum(total + fee)::bigint AS total,
				row_number() OVER (PARTITION BY currency ORDER BY `+day("at")+`) = 1 AS first
			FROM e GROUP BY 1, 2
		),
		n AS (SELECT currency, count(DISTINCT id)::int AS n FROM e GROUP BY 1)
		SELECT t.currency, t.day, t.total, CASE WHEN t.first THEN n.n ELSE 0 END
		FROM t JOIN n USING (currency) ORDER BY 1, 2`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[CurrencyTotal])
}

// Categories sums spending per category and currency, from item line
// totals; a receipt without items counts in its group (WholeBill), what
// items don't account for is uncategorized, and plans' fees are a line of
// their own (Fees), so the sums match Totals.
func (r *Repository) Categories(ctx context.Context, f Filter) ([]CategoryTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped(f.Basis)+`,
		raw AS (
			SELECT e.id, e.n, i.category_id, sum(`+line+`) AS total,
				sum(`+share+`) AS part
			FROM expense_items i JOIN e ON e.id = i.expense_id JOIN expenses ex ON ex.id = i.expense_id
			WHERE i.household_id = $1
			GROUP BY 1, 2, 3
		),
		-- What an outlay pays of a bill (a member's part, an installment),
		-- spread over its lines: rounding leaves a para or two, which go to
		-- the largest line when the items make up the whole bill (else to
		-- what they don't cover).
		lines AS (
			SELECT r.id, r.n, r.category_id,
				r.part + CASE WHEN e.total <> e.bill
					AND sum(r.total) OVER w = e.bill
					AND row_number() OVER (w ORDER BY abs(r.total) DESC, r.category_id NULLS LAST) = 1
					THEN e.total - sum(r.part) OVER w ELSE 0 END AS total
			FROM raw r JOIN e ON e.id = r.id AND e.n = r.n
			WINDOW w AS (PARTITION BY r.id, r.n)
		),
		covered AS (SELECT id, n, sum(total) AS total FROM lines GROUP BY 1, 2),
		parts AS (
			SELECT e.currency, e.at, l.category_id, NULL::uuid AS bill_group, l.total, false AS fees
			FROM e JOIN lines l ON l.id = e.id AND l.n = e.n
			UNION ALL
			SELECT e.currency, e.at, NULL, CASE WHEN c.total IS NULL THEN e.category_group_id END, e.total - COALESCE(c.total, 0), false
			FROM e LEFT JOIN covered c ON c.id = e.id AND c.n = e.n
			WHERE e.total <> COALESCE(c.total, 0)
			UNION ALL
			SELECT e.currency, e.at, NULL, NULL, e.fee, true FROM e WHERE e.fee <> 0
		)
		SELECT p.category_id, COALESCE(c.name, ''), p.currency, `+day("p.at")+`, sum(p.total)::bigint, g.id, COALESCE(g.name, ''),
			p.bill_group IS NOT NULL, p.fees
		FROM parts p
		LEFT JOIN categories c ON c.id = p.category_id AND c.household_id = $1
		LEFT JOIN category_groups g ON g.id = COALESCE(c.group_id, p.bill_group) AND g.household_id = $1
		GROUP BY 1, 2, 3, 4, 6, 7, 8, 9
		HAVING sum(p.total) <> 0`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryTotal])
}

// Buckets sums spending per bucket ("day", "week" from Monday, or
// "month") of the outlays' local time in tz, and currency.
func (r *Repository) Buckets(ctx context.Context, f Filter, bucket, tz string) ([]BucketTotal, error) {
	switch bucket {
	case "day", "week", "month":
	default:
		return nil, fmt.Errorf("stats: bucket %q", bucket)
	}

	rows, err := r.db.Query(ctx, `WITH `+scoped(f.Basis)+`
		SELECT date_trunc($5, at AT TIME ZONE $6)::date AS start, currency, `+day("at")+`, sum(total + fee)::bigint
		FROM e GROUP BY 1, 2, 3 ORDER BY 1, 2, 3`, append(args(f), bucket, tz)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[BucketTotal])
}

// Merchants sums spending per merchant and currency, with the number of
// expenses; a merchant is its PIB when known, else its name ignoring case.
func (r *Repository) Merchants(ctx context.Context, f Filter) ([]MerchantTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped(f.Basis)+`,
		m AS (
			SELECT COALESCE(tax_id, '') AS tax_id, CASE WHEN tax_id IS NULL THEN lower(btrim(merchant)) END AS name,
				merchant, currency, at, total + fee AS total, id
			FROM e WHERE btrim(merchant) <> '' OR tax_id IS NOT NULL
		),
		n AS (
			SELECT tax_id, name, currency, max(merchant) AS merchant, count(DISTINCT id)::int AS n, min(`+day("at")+`) AS first
			FROM m GROUP BY 1, 2, 3
		)
		SELECT m.tax_id, n.merchant, m.currency, `+day("m.at")+` AS day, sum(m.total)::bigint,
			CASE WHEN `+day("m.at")+` = n.first THEN n.n ELSE 0 END
		FROM m JOIN n ON n.tax_id = m.tax_id AND n.name IS NOT DISTINCT FROM m.name AND n.currency = m.currency
		GROUP BY m.tax_id, m.name, m.currency, n.merchant, n.n, n.first, 4`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[MerchantTotal])
}

// TopItems returns the n most expensive item lines in each currency,
// most expensive first, by what was spent on them in the period (of a
// planned expense, their part of its installments). Each converts at its
// own day's rate, so the overall top n are nearly always among these;
// rates moving apart by more than the gap between two items could swap
// one in from below.
func (r *Repository) TopItems(ctx context.Context, f Filter, n int) ([]ItemTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped(f.Basis)+`,
		spent AS (
			SELECT i.id, sum(`+share+`)::bigint AS total
			FROM expense_items i JOIN e ON e.id = i.expense_id JOIN expenses ex ON ex.id = i.expense_id
			WHERE i.household_id = $1 AND i.total > 0
			GROUP BY i.id
		),
		ranked AS (
			SELECT i.id, i.expense_id, i.name, i.quantity, s.total, x.currency, x.merchant, x.issued_at,
				row_number() OVER (PARTITION BY x.currency ORDER BY s.total DESC, i.id) AS n
			FROM spent s JOIN expense_items i ON i.id = s.id JOIN expenses x ON x.id = i.expense_id
			WHERE s.total > 0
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
// the bills (the whole bill for one that isn't split), and of the plans'
// fees.
func (r *Repository) Members(ctx context.Context, f Filter) ([]MemberTotal, error) {
	rows, err := r.db.Query(ctx, `WITH `+outlays(f.Basis)+`,
		others AS (
			SELECT s.expense_id, sum(s.amount) AS amount
			FROM expense_splits s JOIN (SELECT DISTINCT id, owner_id FROM o) e ON e.id = s.expense_id
			WHERE s.user_id <> e.owner_id
			GROUP BY 1
		),
		portions AS (
			SELECT `+oColumns+`, o.owner_id AS user_id, o.bill - COALESCE(x.amount, 0) AS part
			FROM o LEFT JOIN others x ON x.expense_id = o.id
			UNION ALL
			SELECT `+oColumns+`, s.user_id, s.amount
			FROM expense_splits s JOIN o ON o.id = s.expense_id
			WHERE s.user_id <> o.owner_id
		),
		m AS (`+scaled(`SELECT * FROM portions`)+`)
		SELECT user_id, currency, `+day("at")+`, sum(total + fee)::bigint FROM m
		WHERE at >= $2 AND at < $3 AND ($4::uuid IS NULL OR user_id = $4)
		GROUP BY 1, 2, 3`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[MemberTotal])
}

// Installments lists the plans' installments due in the period, by date
// and merchant, whatever the filter's Basis; with an Owner, their part of
// each.
func (r *Repository) Installments(ctx context.Context, f Filter) ([]Installment, error) {
	rows, err := r.db.Query(ctx, `WITH `+scoped(Paid)+`
		SELECT e.id, e.merchant, e.n,
			(SELECT count(*) FROM expense_installments c WHERE c.expense_id = e.id),
			(e.at AT TIME ZONE 'Europe/Belgrade')::date, e.total, e.fee, e.currency
		FROM e WHERE e.n > 0
		ORDER BY e.at, e.merchant, e.id, e.n`, args(f)...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Installment, error) {
		var x Installment
		var due pgtype.Date
		err := row.Scan(&x.ExpenseID, &x.Merchant, &x.N, &x.Count, &due, &x.Amount, &x.Fee, &x.Currency)
		x.DueOn = due.Time

		return x, err
	})
}

// MemberCount is how many members the household has.
func (r *Repository) MemberCount(ctx context.Context, householdID pgtype.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT count(*)::int FROM household_members WHERE household_id = $1`, householdID).Scan(&n)

	return n, err
}
