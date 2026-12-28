package repositories_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/repositories/notifications"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/split"
)

// splitHousehold makes a household of a (its host) and b and c, who
// joined it.
func splitHousehold(t *testing.T, ctx context.Context, tx pgx.Tx, prefix string) (a, b, c models.User) {
	t.Helper()

	a, b, c = newUser(t, ctx, tx, prefix+"-a"), newUser(t, ctx, tx, prefix+"-b"), newUser(t, ctx, tx, prefix+"-c")
	for _, u := range []models.User{b, c} {
		if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $2 WHERE user_id = $1`, u.ID, a.ID); err != nil {
			t.Fatal(err)
		}
	}

	return a, b, c
}

func parts(ids ...pgtype.UUID) []models.SplitPart {
	out := make([]models.SplitPart, len(ids))
	for i, id := range ids {
		out[i] = models.SplitPart{UserID: id, Weight: 1}
	}

	return out
}

// amountsOf maps a split's parts by member.
func amountsOf(e models.Expense) map[pgtype.UUID]models.Amount {
	out := map[pgtype.UUID]models.Amount{}
	if e.Split != nil {
		for _, p := range e.Split.Parts {
			out[p.UserID] = p.Amount
		}
	}

	return out
}

func TestSplitBills(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, c := splitHousehold(t, ctx, tx, "split")
		outsider := newUser(t, ctx, tx, "split-out")
		repo, st := expenses.New(tx), stats.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		food := models.NewID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO categories (id, household_id, name, group_id)
			VALUES ($1, $2, 'Hrana', (SELECT id FROM category_groups WHERE household_id = $2 AND code = 13))`, food, a.ID); err != nil {
			t.Fatal(err)
		}

		at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
		// 1.000,00 RSD with two lines, so a third of it doesn't come out even.
		bill := models.Expense{ID: models.NewID(), IssuedAt: at, Total: 100000, Currency: "RSD", Merchant: "Pijaca",
			Items: []models.Item{
				{ID: models.NewID(), Name: "Sir", Quantity: 1000, Total: 70000, CategoryID: food},
				{ID: models.NewID(), Name: "Hleb", Quantity: 1000, Total: 30000},
			}}
		if err := repo.Insert(ctx, home, bill); err != nil {
			t.Fatal(err)
		}

		before, err := repo.SetSplit(ctx, a.ID, bill.ID, split.ModeEqual, parts(c.ID, b.ID, a.ID), nil)
		if err != nil || len(before) != 0 {
			t.Fatalf("SetSplit = %v, %v", before, err)
		}

		got, err := repo.Get(ctx, a.ID, bill.ID)
		if err != nil || got.Split == nil || got.Split.Mode != split.ModeEqual || len(got.Split.Parts) != 3 {
			t.Fatalf("Get = %+v, %v", got.Split, err)
		}

		// The owner comes first and gets the leftover para.
		if got.Split.Parts[0].UserID != a.ID {
			t.Fatalf("parts %+v", got.Split.Parts)
		}

		if m := amountsOf(got); m[a.ID] != 33334 || m[b.ID] != 33333 || m[c.ID] != 33333 {
			t.Fatalf("amounts %v", m)
		}

		month := stats.Filter{HouseholdID: a.ID, From: at.AddDate(0, 0, -2), To: at.AddDate(0, 0, 2)}
		total := func(owner pgtype.UUID) int64 {
			f := month
			f.Owner = owner
			ts, err := st.Totals(ctx, f)
			if err != nil {
				t.Fatal(err)
			}

			var sum int64
			for _, x := range ts {
				sum += x.Total
			}

			return sum
		}

		if total(pgtype.UUID{}) != 100000 || total(a.ID) != 33334 || total(b.ID) != 33333 || total(c.ID) != 33333 {
			t.Fatalf("totals: household %d, a %d, b %d, c %d", total(pgtype.UUID{}), total(a.ID), total(b.ID), total(c.ID))
		}

		members, err := st.Members(ctx, month)
		if err != nil {
			t.Fatal(err)
		}

		byMember := map[pgtype.UUID]int64{}
		for _, m := range members {
			byMember[m.Owner] += m.Total
		}

		if byMember[a.ID] != 33334 || byMember[b.ID] != 33333 || byMember[c.ID] != 33333 {
			t.Fatalf("members %v", byMember)
		}

		// A member's categories add up to their part; lines are shared in
		// proportion (Sir: 700,00 × 33334 / 100000 rounds to 233,34).
		for u, top0 := range map[pgtype.UUID]int64{a.ID: 23334, b.ID: 23333} {
			f := month
			f.Owner = u
			cats, err := st.Categories(ctx, f)
			if err != nil {
				t.Fatal(err)
			}

			var sum, uncategorized int64
			for _, x := range cats {
				sum += x.Total
				if !x.Category.Valid {
					uncategorized += x.Total
				}
			}

			if sum != total(u) || uncategorized != 10000 {
				t.Fatalf("categories of %v: %+v", u, cats)
			}

			top, err := st.TopItems(ctx, f, 5)
			if err != nil || len(top) != 2 || top[0].Total != top0 {
				t.Fatalf("top items of %v: %+v, %v", u, top, err)
			}
		}

		// Listing by member brings the bill with their part.
		for u, want := range map[pgtype.UUID]models.Amount{a.ID: 33334, b.ID: 33333} {
			list, sums, err := repo.List(ctx, a.ID, models.ExpenseFilter{OwnerID: u})
			if err != nil || len(list) != 1 || list[0].Portion == nil || *list[0].Portion != want ||
				sums.Sums[0].Portion == nil || *sums.Sums[0].Portion != want {
				t.Fatalf("list for %v: %+v, %+v, %v", u, list, sums, err)
			}

			items, _, err := repo.ListItems(ctx, a.ID, models.ItemFilter{OwnerID: u}, 0, 0)
			if err != nil || len(items) != 2 {
				t.Fatalf("items for %v: %+v, %v", u, items, err)
			}
		}

		if list, _, _ := repo.List(ctx, a.ID, models.ExpenseFilter{}); len(list) != 1 || list[0].Portion != nil {
			t.Fatalf("household list %+v", list)
		}

		// The owner can leave themself out: their part is 0.
		if before, err = repo.SetSplit(ctx, a.ID, bill.ID, split.ModePercent, []models.SplitPart{{UserID: b.ID, Weight: 6000}, {UserID: c.ID, Weight: 4000}}, nil); err != nil || len(before) != 3 {
			t.Fatalf("SetSplit by percent = %v, %v", before, err)
		}

		if total(a.ID) != 0 || total(b.ID) != 60000 || total(c.ID) != 40000 {
			t.Fatalf("by percent: a %d, b %d, c %d", total(a.ID), total(b.ID), total(c.ID))
		}

		// An edit of the total spreads it again by the same weights.
		edit := bill
		edit.Total = 50000
		edit.Items = []models.Item{{ID: models.NewID(), Name: "Sir", Quantity: 1000, Total: 50000, CategoryID: food}}
		if err := repo.Update(ctx, a.ID, edit); err != nil {
			t.Fatal(err)
		}

		if total(b.ID) != 30000 || total(c.ID) != 20000 {
			t.Fatalf("after the edit: b %d, c %d", total(b.ID), total(c.ID))
		}

		// Given to b, the bill's remainder is b's: with a out of it, still
		// b's 60 % and c's 40 %.
		if _, err := repo.SetOwner(ctx, a.ID, bill.ID, b.ID); err != nil {
			t.Fatal(err)
		}

		if total(a.ID) != 0 || total(b.ID) != 30000 || total(c.ID) != 20000 {
			t.Fatalf("after SetOwner: a %d, b %d, c %d", total(a.ID), total(b.ID), total(c.ID))
		}

		// Invalid splits.
		for name, c := range map[string]struct {
			mode  string
			parts []models.SplitPart
			want  error
		}{
			"one member":    {split.ModeEqual, parts(a.ID), expenses.ErrSplitInvalid},
			"twice":         {split.ModeEqual, parts(a.ID, a.ID), expenses.ErrSplitInvalid},
			"not 100 %":     {split.ModePercent, []models.SplitPart{{UserID: a.ID, Weight: 5000}, {UserID: b.ID, Weight: 4000}}, expenses.ErrSplitInvalid},
			"not the total": {split.ModeAmounts, []models.SplitPart{{UserID: a.ID, Weight: 100}, {UserID: b.ID, Weight: 100}}, expenses.ErrSplitInvalid},
			"outsider":      {split.ModeEqual, parts(a.ID, outsider.ID), expenses.ErrNotMember},
		} {
			if _, err := repo.SetSplit(ctx, a.ID, bill.ID, c.mode, c.parts, nil); !errors.Is(err, c.want) {
				t.Errorf("%s: %v", name, err)
			}
		}

		if _, err := repo.SetSplit(ctx, a.ID, models.NewID(), split.ModeEqual, parts(a.ID, b.ID), nil); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown expense: %v", err)
		}

		refund := models.Expense{ID: models.NewID(), IssuedAt: at, Total: -500, Currency: "RSD", Merchant: "Povraćaj"}
		if _, err := tx.Exec(ctx, `
			INSERT INTO expenses (id, owner_id, household_id, issued_at, total, currency, merchant)
			VALUES ($1, $2, $2, $3, $4, 'RSD', 'Povraćaj')`, refund.ID, a.ID, at, refund.Total); err != nil {
			t.Fatal(err)
		}

		if _, err := repo.SetSplit(ctx, a.ID, refund.ID, split.ModeEqual, parts(a.ID, b.ID), nil); !errors.Is(err, expenses.ErrSplitNotAllowed) {
			t.Fatalf("refund: %v", err)
		}

		// The foreign key refuses a part for someone outside the household.
		if _, err := tx.Exec(ctx, `SAVEPOINT fk`); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO expense_splits (expense_id, household_id, user_id, weight, amount) VALUES ($1, $2, $3, 1, 0)`,
			bill.ID, a.ID, outsider.ID); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err == nil {
			t.Fatal("a part for an outsider was accepted")
		}

		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT fk`); err != nil {
			t.Fatal(err)
		}

		if err := repo.DeleteSplit(ctx, a.ID, bill.ID); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, a.ID, bill.ID); got.Split != nil || total(b.ID) != 50000 {
			t.Fatalf("after DeleteSplit: %+v, b %d", got.Split, total(b.ID))
		}
	})
}

// Members who leave, or delete their account, hand their parts back to
// the bills' owners; a bill left with one member isn't split.
func TestSplitMembersLeave(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, c := splitHousehold(t, ctx, tx, "split-leave")
		repo, hh := expenses.New(tx), households.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		add := func(sc models.Scope, owner pgtype.UUID) models.Expense {
			e := models.Expense{ID: models.NewID(), OwnerID: owner, IssuedAt: time.Now(), Total: 90000, Currency: "RSD", Merchant: "Kafana"}
			if err := repo.Insert(ctx, sc, e); err != nil {
				t.Fatal(err)
			}

			return e
		}

		aBill := add(home, a.ID)
		cBill := add(home, c.ID)
		for _, e := range []models.Expense{aBill, cBill} {
			if _, err := repo.SetSplit(ctx, a.ID, e.ID, split.ModeEqual, parts(a.ID, b.ID, c.ID), nil); err != nil {
				t.Fatal(err)
			}
		}

		// c leaves with their bill: their part of a's comes back to a, and
		// their own bill isn't split with those who stay.
		left, err := hh.Leave(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatalf("constraints after leaving: %v", err)
		}

		if got, _ := repo.Get(ctx, a.ID, aBill.ID); amountsOf(got)[a.ID] != 60000 || amountsOf(got)[b.ID] != 30000 || len(got.Split.Parts) != 2 {
			t.Fatalf("a's bill after c left: %+v", got.Split)
		}

		if got, err := repo.Get(ctx, left, cBill.ID); err != nil || got.Split != nil {
			t.Fatalf("c's bill after leaving: %+v, %v", got.Split, err)
		}

		// b deletes their account: a's bill is only a's again.
		if _, err := users.New(tx).Delete(ctx, b.ID, pgtype.UUID{}); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, a.ID, aBill.ID); got.Split != nil {
			t.Fatalf("a's bill after b deleted their account: %+v", got.Split)
		}
	})
}

// A split's inbox entry is only added for members who want them, and
// carries their part.
func TestSplitNotification(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, _ := splitHousehold(t, ctx, tx, "split-note")
		repo, inbox := expenses.New(tx), notifications.New(tx)

		e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 1000, Currency: "RSD", Merchant: "Pekara"}
		if err := repo.Insert(ctx, models.Scope{UserID: a.ID, HouseholdID: a.ID}, e); err != nil {
			t.Fatal(err)
		}

		if _, err := repo.SetSplit(ctx, a.ID, e.ID, split.ModeAmounts, []models.SplitPart{{UserID: a.ID, Weight: 750}, {UserID: b.ID, Weight: 250}}, nil); err != nil {
			t.Fatal(err)
		}

		if _, added, err := inbox.AddExpenseSplit(ctx, b.ID, e.ID, a.ID); err != nil || added {
			t.Fatalf("with the setting off: added %v, %v", added, err)
		}

		if err := users.New(tx).SetAppPrefs(ctx, b.ID, models.AppPrefs{Expenses: true}); err != nil {
			t.Fatal(err)
		}

		name, added, err := inbox.AddExpenseSplit(ctx, b.ID, e.ID, a.ID)
		if err != nil || !added || name != a.DisplayName {
			t.Fatalf("AddExpenseSplit = %q, %v, %v", name, added, err)
		}

		list, err := inbox.List(ctx, b.ID, 10)
		if err != nil || len(list) != 1 || list[0].Kind != models.NotifyExpenseSplit ||
			list[0].Expense.Portion == nil || *list[0].Expense.Portion != 250 || list[0].Expense.Total != 1000 {
			t.Fatalf("inbox %+v, %v", list, err)
		}
	})
}
