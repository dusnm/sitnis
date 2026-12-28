package repositories_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/plan"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/split"
)

// belgradeToday is today's date in Belgrade, as midnight UTC, the way
// installment dates are kept.
func belgradeToday(t *testing.T) time.Time {
	t.Helper()

	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		t.Fatal(err)
	}

	y, m, d := time.Now().In(loc).Date()

	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// installments are dates without typed amounts.
func installments(dates ...time.Time) []models.Installment {
	out := make([]models.Installment, len(dates))
	for i, d := range dates {
		out[i] = models.Installment{DueOn: d}
	}

	return out
}

func TestPlans(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a := newUser(t, ctx, tx, "plan")
		repo := expenses.New(tx)
		home := sc(a)
		today := belgradeToday(t)

		// 60.000 RSD on 12 card installments with a 600 RSD fee, the first
		// two months ago.
		tv := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 6000000, Currency: "RSD", Merchant: "Gigatron"}
		if err := repo.Insert(ctx, home, tv); err != nil {
			t.Fatal(err)
		}

		first := today.AddDate(0, -2, 0)
		card := models.Plan{Method: plan.MethodCard, Fee: 60000, Bank: "Intesa", Installments: installments(plan.Monthly(first, 12)...)}
		if err := repo.SetPlan(ctx, a.ID, tv.ID, card); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, a.ID, tv.ID)
		if err != nil || got.Plan == nil || got.Plan.Method != plan.MethodCard || got.Plan.Bank != "Intesa" || len(got.Plan.Installments) != 12 {
			t.Fatalf("Get = %+v, %v", got.Plan, err)
		}

		for i, in := range got.Plan.Installments {
			if in.N != i+1 || in.Amount != 500000 || in.Fee != 5000 || in.Weight != 1 || !in.DueOn.Equal(plan.Monthly(first, 12)[i]) {
				t.Fatalf("installment %d: %+v", i+1, in)
			}
		}

		// Two months have passed: two are paid, ten left with their fees.
		if got.Plan.PaidCount() != 2 || got.Plan.Remaining() != 10*505000 {
			t.Fatalf("paid %d, remaining %d", got.Plan.PaidCount(), got.Plan.Remaining())
		}

		if list, _, err := repo.List(ctx, a.ID, models.ExpenseFilter{}); err != nil || len(list) != 1 || list[0].Plan == nil ||
			len(list[0].Plan.Installments) != 12 {
			t.Fatalf("List = %+v, %v", list, err)
		}

		// Replaced by cheques with typed amounts, out of date order: they
		// are numbered by date, and the second keeps its mark.
		if err := repo.SetUncashed(ctx, a.ID, tv.ID, 2, true); err != nil {
			t.Fatal(err)
		}

		cheques := models.Plan{Method: plan.MethodCheques, Installments: []models.Installment{
			{DueOn: today.AddDate(0, 0, 20), Weight: 1000000},
			{DueOn: today.AddDate(0, 0, -10), Weight: 4500000, ChequeNumber: "0012345"},
			{DueOn: today.AddDate(0, 0, 10), Weight: 500000},
		}}
		if err := repo.SetPlan(ctx, a.ID, tv.ID, cheques); err != nil {
			t.Fatal(err)
		}

		got, _ = repo.Get(ctx, a.ID, tv.ID)
		ins := got.Plan.Installments
		if len(ins) != 3 || ins[0].Amount != 4500000 || ins[0].ChequeNumber != "0012345" || ins[1].Amount != 500000 || ins[2].Amount != 1000000 ||
			!ins[1].Uncashed || ins[0].Uncashed || got.Plan.Fee != 0 || got.Plan.Bank != "" || !got.Plan.OverChequeLimit {
			t.Fatalf("cheques %+v", got.Plan)
		}

		// The first is past, so paid; marked as not cashed, it isn't.
		if !ins[0].Paid || ins[1].Paid || got.Plan.PaidCount() != 1 {
			t.Fatalf("paid: %+v", ins)
		}

		if err := repo.SetUncashed(ctx, a.ID, tv.ID, 1, true); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, tv.ID); got.Plan.PaidCount() != 0 || got.Plan.Remaining() != 6000000 {
			t.Fatalf("uncashed: %+v", got.Plan)
		}

		if err := repo.SetUncashed(ctx, a.ID, tv.ID, 4, true); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("no fourth installment: %v", err)
		}

		// An edit of the total spreads it again in the same proportions.
		edit := tv
		edit.Total = 3000000
		if err := repo.Update(ctx, a.ID, edit); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, tv.ID); got.Plan.Installments[0].Amount != 2250000 ||
			got.Plan.Installments[1].Amount != 250000 || got.Plan.Installments[2].Amount != 500000 {
			t.Fatalf("after the edit: %+v", got.Plan.Installments)
		}

		// Invalid plans.
		for name, p := range map[string]models.Plan{
			"unknown method": {Method: "cash", Installments: installments(today)},
			"none":           {Method: plan.MethodCard},
			"not the total":  {Method: plan.MethodCheques, Installments: []models.Installment{{DueOn: today, Weight: 100}}},
			"no date":        {Method: plan.MethodDeferred, Installments: []models.Installment{{}}},
			"37":             {Method: plan.MethodCard, Installments: installments(plan.Monthly(today, 37)...)},
		} {
			if err := repo.SetPlan(ctx, a.ID, tv.ID, p); !errors.Is(err, expenses.ErrPlanInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}

		if err := repo.SetPlan(ctx, a.ID, models.NewID(), card); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown expense: %v", err)
		}

		// Refunds have no plan, and a total edited to one ends it.
		refund := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: -500, Currency: "RSD", Merchant: "Povraćaj"}
		if _, err := tx.Exec(ctx, `
			INSERT INTO expenses (id, owner_id, household_id, issued_at, total, currency, merchant)
			VALUES ($1, $2, $2, $3, $4, 'RSD', 'Povraćaj')`, refund.ID, a.ID, refund.IssuedAt, refund.Total); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetPlan(ctx, a.ID, refund.ID, card); !errors.Is(err, expenses.ErrPlanNotAllowed) {
			t.Fatalf("refund: %v", err)
		}

		edit.Total = -100
		if err := repo.Update(ctx, a.ID, edit); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, tv.ID); got.Plan != nil {
			t.Fatalf("plan of a refund: %+v", got.Plan)
		}

		// Removing a plan, and removing none.
		edit.Total = 6000000
		if err := repo.Update(ctx, a.ID, edit); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetPlan(ctx, a.ID, tv.ID, card); err != nil {
			t.Fatal(err)
		}

		if err := repo.DeletePlan(ctx, a.ID, tv.ID); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, tv.ID); got.Plan != nil {
			t.Fatalf("after DeletePlan: %+v", got.Plan)
		}

		if err := repo.DeletePlan(ctx, a.ID, tv.ID); err != nil {
			t.Fatalf("DeletePlan without a plan: %v", err)
		}

		if err := repo.DeletePlan(ctx, a.ID, models.NewID()); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("DeletePlan of an unknown expense: %v", err)
		}

		// Deleting the expense deletes its plan.
		if err := repo.SetPlan(ctx, a.ID, tv.ID, card); err != nil {
			t.Fatal(err)
		}

		if err := repo.Delete(ctx, a.ID, tv.ID); err != nil {
			t.Fatal(err)
		}

		var left int
		if err := tx.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM expense_plans WHERE expense_id = $1) + (SELECT count(*) FROM expense_installments WHERE expense_id = $1)`,
			tv.ID).Scan(&left); err != nil || left != 0 {
			t.Fatalf("rows left after Delete: %d, %v", left, err)
		}
	})
}

// A plan follows its expense when its owner leaves for a household of
// their own.
func TestPlanMovesWithHousehold(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, _ := splitHousehold(t, ctx, tx, "plan-move")
		repo := expenses.New(tx)

		e := models.Expense{ID: models.NewID(), OwnerID: b.ID, IssuedAt: time.Now(), Total: 90000, Currency: "RSD", Merchant: "Tehnomanija"}
		if err := repo.Insert(ctx, models.Scope{UserID: a.ID, HouseholdID: a.ID}, e); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetPlan(ctx, a.ID, e.ID, models.Plan{Method: plan.MethodCard, Installments: installments(plan.Monthly(belgradeToday(t), 3)...)}); err != nil {
			t.Fatal(err)
		}

		moved, err := households.New(tx).Leave(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatalf("constraints after leaving: %v", err)
		}

		got, err := repo.Get(ctx, moved, e.ID)
		if err != nil || got.Plan == nil || len(got.Plan.Installments) != 3 {
			t.Fatalf("after the move: %+v, %v", got.Plan, err)
		}

		var stale int
		if err := tx.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM expense_plans WHERE expense_id = $1 AND household_id <> $2)
				+ (SELECT count(*) FROM expense_installments WHERE expense_id = $1 AND household_id <> $2)`,
			e.ID, moved).Scan(&stale); err != nil || stale != 0 {
			t.Fatalf("rows left in the old household: %d, %v", stale, err)
		}

		if list, _, err := repo.Obligations(ctx, a.ID, pgtype.UUID{}); err != nil || len(list) != 0 {
			t.Fatalf("the old household's obligations: %+v, %v", list, err)
		}
	})
}

func TestObligations(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, _ := splitHousehold(t, ctx, tx, "obligations")
		repo := expenses.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}
		today := belgradeToday(t)

		add := func(merchant string, total models.Amount) models.Expense {
			e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: total, Currency: "RSD", Merchant: merchant}
			if err := repo.Insert(ctx, home, e); err != nil {
				t.Fatal(err)
			}

			return e
		}

		// 100,00 in 3 with a 1,00 fee, the first a month ago: two open,
		// today's and the last, in a later month.
		tv := add("Gigatron", 10000)
		last := today.AddDate(0, 0, 40)
		if err := repo.SetPlan(ctx, a.ID, tv.ID, models.Plan{Method: plan.MethodCard, Fee: 100,
			Installments: installments(today.AddDate(0, 0, -30), today, last)}); err != nil {
			t.Fatal(err)
		}

		// Two cheques long past, the first not cashed yet; paid in full
		// otherwise.
		sofa := add("Forma Ideale", 20000)
		if err := repo.SetPlan(ctx, a.ID, sofa.ID, models.Plan{Method: plan.MethodCheques,
			Installments: installments(today.AddDate(0, -3, 0), today.AddDate(0, -2, 0))}); err != nil {
			t.Fatal(err)
		}

		// Paid off: not listed.
		old := add("Stari dug", 5000)
		if err := repo.SetPlan(ctx, a.ID, old.ID, models.Plan{Method: plan.MethodDeferred,
			Installments: installments(today.AddDate(0, 0, -1))}); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetUncashed(ctx, a.ID, sofa.ID, 1, true); err != nil {
			t.Fatal(err)
		}

		list, sums, err := repo.Obligations(ctx, a.ID, pgtype.UUID{})
		if err != nil || len(list) != 3 {
			t.Fatalf("Obligations = %+v, %v", list, err)
		}

		// Soonest first: the uncashed cheque, then tv's second and third.
		if list[0].ExpenseID != sofa.ID || list[0].N != 1 || list[0].Count != 2 || !list[0].Uncashed || list[0].Amount != 10000 {
			t.Fatalf("first %+v", list[0])
		}

		if list[1].ExpenseID != tv.ID || list[1].N != 2 || list[1].Count != 3 || list[1].Amount != 3333 || list[1].Fee != 33 ||
			list[1].Merchant != "Gigatron" || list[1].Method != plan.MethodCard || !list[1].DueOn.Equal(today) ||
			!list[1].LastDueOn.Equal(last) || list[2].N != 3 {
			t.Fatalf("tv %+v, %+v", list[1], list[2])
		}

		// What's left: 100,00 + 33,66 + 33,66; this month, the cheque and
		// today's installment.
		if len(sums) != 1 || sums[0].Currency != "RSD" || sums[0].Remaining != 10000+3366+3366 || sums[0].ThisMonth != 10000+3366 {
			t.Fatalf("sums %+v", sums)
		}

		// Split with b, a member sees their part of each installment.
		if _, err := repo.SetSplit(ctx, a.ID, tv.ID, split.ModeEqual, parts(a.ID, b.ID), nil); err != nil {
			t.Fatal(err)
		}

		mine, _, err := repo.Obligations(ctx, a.ID, b.ID)
		if err != nil || len(mine) != 2 || mine[0].ExpenseID != tv.ID {
			t.Fatalf("b's obligations %+v, %v", mine, err)
		}

		// b's 50,00 of the bill: 16,67 for each of the first two (rounded),
		// 16,66 for the last; their 0,50 of the fee likewise.
		if mine[0].Amount != 1667 || mine[1].Amount != 1666 || mine[0].Fee != 17 || mine[1].Fee != 16 {
			t.Fatalf("b's parts %+v", mine)
		}
	})
}
