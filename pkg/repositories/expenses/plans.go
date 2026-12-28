package expenses

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/plan"
	"sitnis/pkg/repositories"
)

// ErrPlanNotAllowed means the expense can't be paid in installments: a
// refund, a bill of nothing, or one people outside the household had part
// of (see SetOutside).
var ErrPlanNotAllowed = errors.New("expense can't have a payment plan")

// ErrPlanInvalid means the plan doesn't fit plan.Check: an unknown
// method, too few or too many installments, or typed amounts that don't
// add up to the total.
var ErrPlanInvalid = errors.New("invalid payment plan")

// today is the SQL for the date in Belgrade, the day installments fall
// due by.
const today = `(now() AT TIME ZONE 'Europe/Belgrade')::date`

// SetPlan makes one of the household's expenses paid by p, replacing any
// earlier plan. p's installments are put in date order and numbered from
// 1; their weights are the amounts the user typed (0 when none was),
// which must add up to the total when given. An installment keeps its
// Uncashed mark when one with its number had it, and its reminder (see
// notifications.ChequesDue) when one had its number and date. A total that isn't
// positive is ErrPlanNotAllowed, a plan that doesn't fit ErrPlanInvalid,
// an unknown expense repositories.ErrNotFound.
func (r *Repository) SetPlan(ctx context.Context, householdID, id pgtype.UUID, p models.Plan) error {
	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var total, outside int64
		err := tx.QueryRow(ctx, `
			SELECT total, outside FROM expenses WHERE id = $1 AND household_id = $2 FOR UPDATE`,
			id, householdID).Scan(&total, &outside)
		if err != nil {
			return repositories.NotFound(err)
		}

		// A bill others had part of is paid at once; see SetOutside.
		if total <= 0 || outside > 0 {
			return ErrPlanNotAllowed
		}

		list := slices.Clone(p.Installments)
		slices.SortStableFunc(list, func(a, b models.Installment) int { return a.DueOn.Compare(b.DueOn) })
		typed := make([]int64, len(list))
		for i, in := range list {
			if in.DueOn.IsZero() {
				return ErrPlanInvalid
			}
			typed[i] = in.Weight
		}

		if err := plan.Check(p.Method, total, int64(p.Fee), typed); err != nil {
			return ErrPlanInvalid
		}

		rows, err := tx.Query(ctx, `SELECT n FROM expense_installments WHERE expense_id = $1 AND uncashed`, id)
		if err != nil {
			return err
		}

		uncashed, err := pgx.CollectRows(rows, pgx.RowTo[int16])
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO expense_plans (expense_id, household_id, method, fee, bank)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''))
			ON CONFLICT (expense_id) DO UPDATE SET method = EXCLUDED.method, fee = EXCLUDED.fee, bank = EXCLUDED.bank`,
			id, householdID, p.Method, p.Fee, p.Bank); err != nil {
			return err
		}

		// A cheque reminded of stays so while its number and date stay.
		rows, err = tx.Query(ctx, `
			DELETE FROM expense_installments WHERE expense_id = $1
			RETURNING n, due_on, reminded_at`, id)
		if err != nil {
			return err
		}

		type cheque struct {
			n   int16
			due string
		}
		reminded := map[cheque]pgtype.Timestamptz{}
		var n int16
		var due pgtype.Date
		var at pgtype.Timestamptz
		if _, err := pgx.ForEachRow(rows, []any{&n, &due, &at}, func() error {
			reminded[cheque{n, due.Time.Format(time.DateOnly)}] = at
			return nil
		}); err != nil {
			return err
		}

		weights := plan.Weights(typed)
		amounts, fees := plan.Schedule(total, int64(p.Fee), weights)
		for i, in := range list {
			n := int16(i + 1)
			due := pgtype.Date{Time: in.DueOn, Valid: true}
			if _, err := tx.Exec(ctx, `
				INSERT INTO expense_installments (expense_id, household_id, n, due_on, weight, amount, fee, cheque_number, uncashed, reminded_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10)`,
				id, householdID, n, due, weights[i], amounts[i], fees[i],
				in.ChequeNumber, slices.Contains(uncashed, n), reminded[cheque{n, in.DueOn.Format(time.DateOnly)}]); err != nil {
				return err
			}
		}

		return nil
	})
}

// DeletePlan ends the plan of one of the household's expenses: it counts
// as paid at once again, when it was issued. An unknown expense is
// repositories.ErrNotFound; one without a plan is left as it is.
func (r *Repository) DeletePlan(ctx context.Context, householdID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM expense_plans WHERE expense_id = $1 AND household_id = $2`, id, householdID)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}

	var found bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM expenses WHERE id = $1 AND household_id = $2)`, id, householdID).Scan(&found); err != nil {
		return err
	}

	if !found {
		return repositories.ErrNotFound
	}

	return nil
}

// SetUncashed marks installment n of one of the household's plans as not
// yet cashed, or clears the mark. An unknown expense or installment is
// repositories.ErrNotFound.
func (r *Repository) SetUncashed(ctx context.Context, householdID, id pgtype.UUID, n int, uncashed bool) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE expense_installments SET uncashed = $4 WHERE expense_id = $1 AND household_id = $2 AND n = $3`,
		id, householdID, n, uncashed)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// recomputePlan spreads an expense's new total over its installments by
// the stored weights, or ends the plan when the total isn't positive. The
// fee doesn't depend on the total, so it stays.
func recomputePlan(ctx context.Context, tx pgx.Tx, id pgtype.UUID, total models.Amount) error {
	if total <= 0 {
		_, err := tx.Exec(ctx, `DELETE FROM expense_plans WHERE expense_id = $1`, id)

		return err
	}

	rows, err := tx.Query(ctx, `SELECT weight FROM expense_installments WHERE expense_id = $1 ORDER BY n`, id)
	if err != nil {
		return err
	}

	weights, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(weights) == 0 {
		return err
	}

	amounts, _ := plan.Schedule(int64(total), 0, weights)
	for i, a := range amounts {
		if _, err := tx.Exec(ctx, `UPDATE expense_installments SET amount = $3 WHERE expense_id = $1 AND n = $2`,
			id, i+1, a); err != nil {
			return err
		}
	}

	return nil
}

// plans fills in the plans of the given expenses, their installments in
// order.
func (r *Repository) plans(ctx context.Context, householdID pgtype.UUID, list []models.Expense) error {
	if len(list) == 0 {
		return nil
	}

	ids := make([]pgtype.UUID, len(list))
	for i, e := range list {
		ids[i] = e.ID
	}

	rows, err := r.db.Query(ctx, `
		SELECT p.expense_id, p.method, p.fee, COALESCE(p.bank, ''),
			i.n, i.due_on, i.weight, i.amount, i.fee, COALESCE(i.cheque_number, ''), i.uncashed,
			i.due_on < `+today+` AND NOT i.uncashed
		FROM expense_plans p
		JOIN expense_installments i ON i.expense_id = p.expense_id
		WHERE p.household_id = $1 AND p.expense_id = ANY($2)
		ORDER BY p.expense_id, i.n`, householdID, ids)
	if err != nil {
		return err
	}

	by := make(map[pgtype.UUID]*models.Plan)
	var expenseID pgtype.UUID
	var p models.Plan
	var in models.Installment
	var due pgtype.Date
	_, err = pgx.ForEachRow(rows, []any{&expenseID, &p.Method, &p.Fee, &p.Bank,
		&in.N, &due, &in.Weight, &in.Amount, &in.Fee, &in.ChequeNumber, &in.Uncashed, &in.Paid}, func() error {
		x, ok := by[expenseID]
		if !ok {
			x = &models.Plan{Method: p.Method, Fee: p.Fee, Bank: p.Bank}
			by[expenseID] = x
		}

		in.DueOn = due.Time
		x.Installments = append(x.Installments, in)

		return nil
	})
	if err != nil {
		return err
	}

	for i := range list {
		e := &list[i]
		e.Plan = by[e.ID]
		if e.Plan != nil {
			e.Plan.OverChequeLimit = overChequeLimit(*e.Plan, e.Currency)
		}
	}

	return nil
}

// overChequeLimit reports whether a cheque of p, in currency, is above
// plan.ChequeLimit.
func overChequeLimit(p models.Plan, currency string) bool {
	amounts, fees := make([]int64, len(p.Installments)), make([]int64, len(p.Installments))
	for i, in := range p.Installments {
		amounts[i], fees[i] = int64(in.Amount), int64(in.Fee)
	}

	return plan.OverChequeLimit(p.Method, currency, amounts, fees)
}

// Obligations lists the household's open installments, soonest first: due
// today or later, or cheques not cashed yet; with a valid owner, only the
// plans of expenses they have a part of, with their part of each
// installment. It also returns what's left to pay by currency, the
// largest first.
func (r *Repository) Obligations(ctx context.Context, householdID, owner pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error) {
	c := &conditions{}
	c.add("i.household_id = ?", householdID)
	portion := "e.total"
	if owner.Valid {
		c.add(repositories.Involves("e", "?::uuid"), owner, owner)
		c.args = append(c.args, owner)
		portion = repositories.Portion("e", fmt.Sprintf("$%d::uuid", len(c.args)))
	}

	// Plans with something open, all their installments: a member's part
	// of an installment depends on the others (see plan.Scale).
	c.add(`EXISTS (SELECT 1 FROM expense_installments o
		WHERE o.expense_id = i.expense_id AND (o.due_on >= ` + today + ` OR o.uncashed))`)

	rows, err := r.db.Query(ctx, `
		SELECT e.id, e.owner_id, e.merchant, e.currency, e.total, `+portion+`, p.method, COALESCE(p.bank, ''),
			i.n, i.due_on, i.amount, i.fee, COALESCE(i.cheque_number, ''), i.uncashed,
			i.due_on >= `+today+` OR i.uncashed,
			i.due_on < (date_trunc('month', `+today+`) + interval '1 month')::date
		FROM expense_installments i
		JOIN expense_plans p ON p.expense_id = i.expense_id
		JOIN expenses e ON e.id = i.expense_id
		`+c.where()+`
		ORDER BY e.id, i.n`, c.args...)
	if err != nil {
		return nil, nil, err
	}

	type row struct {
		models.Obligation
		total, part int64
		open, month bool
	}

	all, err := pgx.CollectRows(rows, func(cr pgx.CollectableRow) (row, error) {
		var x row
		var due pgtype.Date
		err := cr.Scan(&x.ExpenseID, &x.OwnerID, &x.Merchant, &x.Currency, &x.total, &x.part, &x.Method, &x.Bank,
			&x.N, &due, &x.Amount, &x.Fee, &x.ChequeNumber, &x.Uncashed, &x.open, &x.month)
		x.DueOn = due.Time

		return x, err
	})
	if err != nil {
		return nil, nil, err
	}

	out := []models.Obligation{}
	sums := map[string]*models.ObligationSum{}
	for start := 0; start < len(all); {
		end := start + 1
		for end < len(all) && all[end].ExpenseID == all[start].ExpenseID {
			end++
		}

		group := all[start:end]
		amounts, fees := make([]int64, len(group)), make([]int64, len(group))
		for i, x := range group {
			amounts[i], fees[i] = int64(x.Amount), int64(x.Fee)
		}

		part, total := group[0].part, group[0].total
		amounts, fees = plan.Scale(amounts, part, total), plan.Scale(fees, part, total)
		last := group[len(group)-1].DueOn
		for i, x := range group {
			if !x.open {
				continue
			}

			o := x.Obligation
			o.Amount, o.Fee = models.Amount(amounts[i]), models.Amount(fees[i])
			o.Count, o.LastDueOn = len(group), last
			out = append(out, o)

			s, ok := sums[o.Currency]
			if !ok {
				s = &models.ObligationSum{Currency: o.Currency}
				sums[o.Currency] = s
			}

			s.Remaining += o.Amount + o.Fee
			if x.month {
				s.ThisMonth += o.Amount + o.Fee
			}
		}

		start = end
	}

	slices.SortStableFunc(out, func(a, b models.Obligation) int {
		return cmp.Or(a.DueOn.Compare(b.DueOn), cmp.Compare(a.Merchant, b.Merchant),
			cmp.Compare(a.ExpenseID.String(), b.ExpenseID.String()), cmp.Compare(a.N, b.N))
	})

	totals := make([]models.ObligationSum, 0, len(sums))
	for _, s := range sums {
		totals = append(totals, *s)
	}

	slices.SortFunc(totals, func(a, b models.ObligationSum) int {
		return cmp.Or(cmp.Compare(b.Remaining, a.Remaining), cmp.Compare(a.Currency, b.Currency))
	})

	return out, totals, nil
}
