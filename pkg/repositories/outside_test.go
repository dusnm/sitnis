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
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/split"
)

// A bar tab with friends: they paid back what they had, which isn't the
// household's spending; their lines keep their categories.
func TestOutsideShare(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, _ := splitHousehold(t, ctx, tx, "outside")
		repo, st := expenses.New(tx), stats.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		drinks, soft := models.NewID(), models.NewID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO categories (id, household_id, name, group_id) VALUES
				($1, $3, 'Pića', (SELECT id FROM category_groups WHERE household_id = $3 AND code = 13)),
				($2, $3, 'Sokovi', (SELECT id FROM category_groups WHERE household_id = $3 AND code = 13))`,
			drinks, soft, a.ID); err != nil {
			t.Fatal(err)
		}

		at := time.Date(2026, 12, 20, 16, 50, 0, 0, time.UTC)
		mojito, cola, hugo, island := models.NewID(), models.NewID(), models.NewID(), models.NewID()
		tab := models.Expense{ID: models.NewID(), IssuedAt: at, Total: 1103000, Currency: "RSD", Merchant: "Just Beer",
			Items: []models.Item{
				{ID: mojito, Name: "MOJITO", Quantity: 6000, Total: 444000, CategoryID: drinks},
				{ID: cola, Name: "COCA COLA ZERO", Quantity: 1000, Total: 31000, CategoryID: soft},
				{ID: hugo, Name: "HUGO SPRITZ", Quantity: 1000, Total: 64000, CategoryID: drinks},
				{ID: island, Name: "LONG ISLAND", Quantity: 6000, Total: 564000, CategoryID: drinks},
			}}
		if err := repo.Insert(ctx, home, tab); err != nil {
			t.Fatal(err)
		}

		// 4 of the 6 Mojitos and all the Long Islands were the friends'.
		lines := []models.OutsideLine{{ItemID: mojito, Quantity: 4000}, {ItemID: island, Quantity: 6000}, {ItemID: cola}}
		if err := repo.SetOutside(ctx, a.ID, tab.ID, 0, lines); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, a.ID, tab.ID)
		if err != nil || got.Total != 1103000 || got.Outside != 860000 || got.Own() != 243000 || len(got.Items) != 4 {
			t.Fatalf("Get = total %d, outside %d, %d items, %v", got.Total, got.Outside, len(got.Items), err)
		}

		byID := map[pgtype.UUID]models.Item{}
		for _, it := range got.Items {
			byID[it.ID] = it
		}

		if m := byID[mojito]; m.OutsideQuantity != 4000 || m.OutsideTotal != 296000 || m.CategoryID != drinks {
			t.Fatalf("mojito %+v", m)
		}

		if l := byID[island]; l.OutsideTotal != 564000 || l.CategoryID != drinks {
			t.Fatalf("long island %+v", l)
		}

		month := stats.Filter{HouseholdID: a.ID, From: at.AddDate(0, 0, -2), To: at.AddDate(0, 0, 2)}
		spent := func(owner pgtype.UUID) int64 {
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

		if spent(pgtype.UUID{}) != 243000 {
			t.Fatalf("spent %d", spent(pgtype.UUID{}))
		}

		// Categories are exact per line: 2 Mojitos and the Hugo, and the
		// Coca-Cola; the Long Islands are in none.
		byCategory := func(owner pgtype.UUID) map[pgtype.UUID]int64 {
			f := month
			f.Owner = owner
			cats, err := st.Categories(ctx, f)
			if err != nil {
				t.Fatal(err)
			}

			out := map[pgtype.UUID]int64{}
			for _, c := range cats {
				out[c.Category] += c.Total
			}

			return out
		}

		if c := byCategory(pgtype.UUID{}); c[drinks] != 212000 || c[soft] != 31000 || len(c) != 2 {
			t.Fatalf("categories %v", c)
		}

		top, err := st.TopItems(ctx, month, 5)
		if err != nil || len(top) != 3 || top[0].Total != 148000 {
			t.Fatalf("top items %+v, %v", top, err)
		}

		// The household's part is split among its members.
		if _, err := repo.SetSplit(ctx, a.ID, tab.ID, split.ModeEqual, parts(a.ID, b.ID), nil); err != nil {
			t.Fatal(err)
		}

		if spent(a.ID) != 121500 || spent(b.ID) != 121500 {
			t.Fatalf("split: a %d, b %d", spent(a.ID), spent(b.ID))
		}

		if c := byCategory(b.ID); c[drinks]+c[soft] != 121500 {
			t.Fatalf("b's categories %v", c)
		}

		got, _ = repo.Get(ctx, a.ID, tab.ID)
		if m := amountsOf(got); m[a.ID] != 121500 || m[b.ID] != 121500 {
			t.Fatalf("split amounts %v", m)
		}

		// Amounts in a split by amounts add up to the household's part.
		if _, err := repo.SetSplit(ctx, a.ID, tab.ID, split.ModeAmounts, []models.SplitPart{{UserID: a.ID, Weight: 1103000 - 100000}, {UserID: b.ID, Weight: 100000}}, nil); !errors.Is(err, expenses.ErrSplitInvalid) {
			t.Fatalf("split of the whole bill: %v", err)
		}

		// Lists and sums are spending; the bill keeps its total.
		list, sums, err := repo.List(ctx, a.ID, models.ExpenseFilter{})
		if err != nil || len(list) != 1 || list[0].Total != 1103000 || list[0].Outside != 860000 || sums.Sums[0].Total != 243000 {
			t.Fatalf("list %+v, %+v, %v", list, sums, err)
		}

		items, isums, err := repo.ListItems(ctx, a.ID, models.ItemFilter{ExpenseID: tab.ID}, 0, 0)
		if err != nil || len(items) != 4 || isums.Sums[0].Total != 243000 {
			t.Fatalf("items %d, %+v, %v", len(items), isums, err)
		}

		counted, _, _ := repo.ListItems(ctx, a.ID, models.ItemFilter{ExpenseID: tab.ID, Outside: models.ItemsCounted}, 0, 0)
		others, _, _ := repo.ListItems(ctx, a.ID, models.ItemFilter{ExpenseID: tab.ID, Outside: models.ItemsOutside}, 0, 0)
		if len(counted) != 3 || len(others) != 2 {
			t.Fatalf("counted %d, others' %d", len(counted), len(others))
		}

		// Fetched again for its journal, the same lines keep their marks.
		rc := models.Receipt{Merchant: "Just Beer", Items: []models.Item{
			{Name: "MOJITO", Quantity: 6000, Total: 444000}, {Name: "COCA COLA ZERO", Quantity: 1000, Total: 31000},
			{Name: "HUGO SPRITZ", Quantity: 1000, Total: 64000}, {Name: "LONG ISLAND", Quantity: 6000, Total: 564000},
		}}
		if err := repo.ApplyReceipt(ctx, a.ID, tab.ID, rc); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, tab.ID); got.Outside != 860000 {
			t.Fatalf("after fetching again: outside %d", got.Outside)
		}

		if m := amountsOf(got); m[a.ID] != 121500 {
			t.Fatalf("after fetching again: split %v", m)
		}

		// What doesn't fit the bill.
		for name, c := range map[string]struct {
			amount models.Amount
			lines  []models.OutsideLine
		}{
			"an amount for a bill with items": {amount: 1000},
			"more than a line has":            {lines: []models.OutsideLine{{ItemID: got.Items[0].ID, Quantity: 7000}}},
			"a line twice":                    {lines: []models.OutsideLine{{ItemID: got.Items[0].ID, Quantity: 1000}, {ItemID: got.Items[0].ID, Quantity: 1000}}},
			"another bill's line":             {lines: []models.OutsideLine{{ItemID: models.NewID(), Quantity: 1000}}},
			"all of it": {lines: []models.OutsideLine{
				{ItemID: got.Items[0].ID, Quantity: 6000}, {ItemID: got.Items[1].ID, Quantity: 1000},
				{ItemID: got.Items[2].ID, Quantity: 1000}, {ItemID: got.Items[3].ID, Quantity: 6000},
			}},
		} {
			if err := repo.SetOutside(ctx, a.ID, tab.ID, c.amount, c.lines); !errors.Is(err, expenses.ErrOutsideInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}

		// A bill others had part of is paid at once.
		card := models.Plan{Method: plan.MethodCard, Installments: installments(plan.Monthly(at, 3)...)}
		if err := repo.SetPlan(ctx, a.ID, tab.ID, card); !errors.Is(err, expenses.ErrPlanNotAllowed) {
			t.Fatalf("SetPlan: %v", err)
		}

		if err := repo.ClearOutside(ctx, a.ID, tab.ID); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, tab.ID); got.Outside != 0 || spent(pgtype.UUID{}) != 1103000 || amountsOf(got)[b.ID] != 551500 {
			t.Fatalf("cleared: outside %d, spent %d, split %v", got.Outside, spent(pgtype.UUID{}), amountsOf(got))
		}

		for _, it := range got.Items {
			if it.OutsideQuantity != 0 || it.OutsideTotal != 0 {
				t.Fatalf("cleared line %+v", it)
			}
		}

		// ... and one paid in installments can't have it.
		if err := repo.SetPlan(ctx, a.ID, tab.ID, card); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetOutside(ctx, a.ID, tab.ID, 0, lines); !errors.Is(err, expenses.ErrOutsideNotAllowed) {
			t.Fatalf("planned: %v", err)
		}
	})
}

// A bill without items takes an amount; it stays while its total does.
func TestOutsideAmount(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a := newUser(t, ctx, tx, "outside-amount")
		repo, st := expenses.New(tx), stats.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		at := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
		dinner := models.Expense{ID: models.NewID(), IssuedAt: at, Total: 1000000, Currency: "RSD", Merchant: "Restoran"}
		refund := models.Expense{ID: models.NewID(), IssuedAt: at, Total: -50000, Currency: "RSD", Merchant: "Povraćaj"}
		for _, e := range []models.Expense{dinner, refund} {
			if err := repo.Insert(ctx, home, e); err != nil {
				t.Fatal(err)
			}
		}

		if err := repo.SetOutside(ctx, a.ID, refund.ID, 1000, nil); !errors.Is(err, expenses.ErrOutsideNotAllowed) {
			t.Fatalf("refund: %v", err)
		}

		if err := repo.SetOutside(ctx, a.ID, dinner.ID, 1000000, nil); !errors.Is(err, expenses.ErrOutsideInvalid) {
			t.Fatalf("all of it: %v", err)
		}

		if err := repo.SetOutside(ctx, a.ID, models.NewID(), 1000, nil); err == nil {
			t.Fatal("an unknown bill")
		}

		if err := repo.SetOutside(ctx, a.ID, dinner.ID, 600000, nil); err != nil {
			t.Fatal(err)
		}

		f := stats.Filter{HouseholdID: a.ID, From: at.AddDate(0, 0, -1), To: at.AddDate(0, 0, 1)}
		spent := func() int64 {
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

		if spent() != 400000-50000 {
			t.Fatalf("spent %d", spent())
		}

		items, sums, err := repo.ListItems(ctx, a.ID, models.ItemFilter{ExpenseID: dinner.ID}, 0, 0)
		if err != nil || len(items) != 1 || items[0].OutsideTotal != 600000 || sums.Sums[0].Total != 400000 {
			t.Fatalf("items %+v, %+v, %v", items, sums, err)
		}

		// Renamed, it keeps it; a new total ends it.
		edit := dinner
		edit.Merchant = "Restoran Kod Mike"
		if err := repo.Update(ctx, a.ID, edit); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, a.ID, dinner.ID); got.Outside != 600000 {
			t.Fatalf("renamed: outside %d", got.Outside)
		}

		edit.Total = 900000
		if err := repo.Update(ctx, a.ID, edit); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, a.ID, dinner.ID); got.Outside != 0 {
			t.Fatalf("new total: outside %d", got.Outside)
		}
	})
}
