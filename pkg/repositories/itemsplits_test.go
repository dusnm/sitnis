package repositories_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/split"
)

// A shop receipt split by items: each member's part is their lines, and
// so is their spending by category.
func TestItemSplit(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, c := splitHousehold(t, ctx, tx, "itemsplit")
		repo, st := expenses.New(tx), stats.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		drinks, snacks := models.NewID(), models.NewID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO categories (id, household_id, name, group_id) VALUES
				($1, $3, 'Pića', (SELECT id FROM category_groups WHERE household_id = $3 AND code = 13)),
				($2, $3, 'Grickalice', (SELECT id FROM category_groups WHERE household_id = $3 AND code = 13))`,
			drinks, snacks, a.ID); err != nil {
			t.Fatal(err)
		}

		at := time.Date(2026, 12, 20, 16, 50, 0, 0, time.UTC)
		beer, wine, chips, discount, cheese := models.NewID(), models.NewID(), models.NewID(), models.NewID(), models.NewID()
		bill := models.Expense{ID: models.NewID(), IssuedAt: at, Total: 196000, Currency: "RSD", Merchant: "Maxi",
			Items: []models.Item{
				{ID: beer, Name: "PIVO", Quantity: 3000, Total: 54000, CategoryID: drinks},
				{ID: wine, Name: "VINO", Quantity: 1000, Total: 90000, CategoryID: drinks},
				{ID: chips, Name: "ČIPS", Quantity: 1000, Total: 30000, CategoryID: snacks},
				{ID: discount, Name: "POPUST", Quantity: 1000, Total: -3000, CategoryID: snacks},
				{ID: cheese, Name: "SIR", Quantity: 500, Total: 25000, CategoryID: snacks},
			}}
		if err := repo.Insert(ctx, home, bill); err != nil {
			t.Fatal(err)
		}

		to := func(item pgtype.UUID, ps ...models.SplitPart) models.ItemSplit {
			return models.ItemSplit{ItemID: item, Parts: ps}
		}
		one := func(u pgtype.UUID) models.SplitPart { return models.SplitPart{UserID: u, Weight: 1} }
		pieces := func(u pgtype.UUID, q int64) models.SplitPart { return models.SplitPart{UserID: u, Weight: q} }

		// Beers 2 to a and 1 to b, the wine b's, the discount and the
		// cheese c's; the chips shared by all three.
		items := []models.ItemSplit{
			to(beer, pieces(a.ID, 2000), pieces(b.ID, 1000)),
			to(wine, one(b.ID)),
			to(discount, one(c.ID)),
			to(cheese, one(c.ID)),
		}
		if _, err := repo.SetSplit(ctx, a.ID, bill.ID, split.ModeItems, parts(a.ID, b.ID, c.ID), items); err != nil {
			t.Fatal(err)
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
		byCategory := func(owner pgtype.UUID) map[pgtype.UUID]int64 {
			f := month
			f.Owner = owner
			cats, err := st.Categories(ctx, f)
			if err != nil {
				t.Fatal(err)
			}

			out := map[pgtype.UUID]int64{}
			for _, x := range cats {
				out[x.Category] += x.Total
			}

			return out
		}
		check := func(when string, want map[pgtype.UUID][3]int64) {
			t.Helper()
			got, err := repo.Get(ctx, a.ID, bill.ID)
			if err != nil {
				t.Fatal(err)
			}

			m := amountsOf(got)
			for u, w := range want {
				cats := byCategory(u)
				if int64(m[u]) != w[0] || spent(u) != w[0] || cats[drinks] != w[1] || cats[snacks] != w[2] {
					t.Errorf("%s: %x part %d, spent %d, categories %v; want %v", when, u.Bytes[:2], m[u], spent(u), cats, w)
				}

				_, totals, err := repo.ListItems(ctx, a.ID, models.ItemFilter{ExpenseID: bill.ID, OwnerID: u}, 0, 0)
				if err != nil || len(totals.Sums) != 1 || totals.Sums[0].Portion == nil || int64(*totals.Sums[0].Portion) != w[0] {
					t.Errorf("%s: %x items' portion %+v, %v", when, u.Bytes[:2], totals.Sums, err)
				}
			}
		}

		check("set", map[pgtype.UUID][3]int64{
			a.ID: {46000, 36000, 10000},
			b.ID: {118000, 108000, 10000},
			c.ID: {32000, 0, 32000},
		})

		// Each line says who had it.
		got, _ := repo.Get(ctx, a.ID, bill.ID)
		if got.Split == nil || got.Split.Mode != split.ModeItems {
			t.Fatalf("split %+v", got.Split)
		}
		for _, it := range got.Items {
			if it.ID == beer && (len(it.Split) != 2 || it.Split[0].UserID != a.ID || it.Split[0].Amount != 36000 || it.Split[1].Weight != 1000) {
				t.Errorf("beer's split %+v", it.Split)
			}
			if it.ID == chips && len(it.Split) != 3 {
				t.Errorf("chips' split %+v", it.Split)
			}
		}

		// Others had one of the beers: the household's two are spread by
		// the same pieces, in proportion.
		if err := repo.SetOutside(ctx, a.ID, bill.ID, 0, []models.OutsideLine{{ItemID: beer, Quantity: 1000}}); err != nil {
			t.Fatal(err)
		}
		check("outside", map[pgtype.UUID][3]int64{
			a.ID: {34000, 24000, 10000},
			b.ID: {112000, 102000, 10000},
			c.ID: {32000, 0, 32000},
		})

		// Fetched again, the same lines keep who had them.
		rc := models.Receipt{Merchant: "Maxi", Items: []models.Item{
			{Name: "PIVO", Quantity: 3000, Total: 54000, CategoryID: drinks},
			{Name: "VINO", Quantity: 1000, Total: 90000, CategoryID: drinks},
			{Name: "ČIPS", Quantity: 1000, Total: 30000, CategoryID: snacks},
			{Name: "POPUST", Quantity: 1000, Total: -3000, CategoryID: snacks},
			{Name: "SIR", Quantity: 500, Total: 25000, CategoryID: snacks},
		}}
		if err := repo.ApplyReceipt(ctx, a.ID, bill.ID, rc); err != nil {
			t.Fatal(err)
		}
		check("fetched again", map[pgtype.UUID][3]int64{
			a.ID: {34000, 24000, 10000},
			b.ID: {112000, 102000, 10000},
			c.ID: {32000, 0, 32000},
		})

		// c leaves: their lines are the owner's again.
		if _, err := households.New(tx).Leave(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		check("c left", map[pgtype.UUID][3]int64{
			a.ID: {66000, 24000, 42000},
			b.ID: {112000, 102000, 10000},
		})

		// What doesn't divide.
		got, _ = repo.Get(ctx, a.ID, bill.ID)
		line := map[string]pgtype.UUID{}
		for _, it := range got.Items {
			line[it.Name] = it.ID
		}
		for name, items := range map[string][]models.ItemSplit{
			"pieces that don't add up": {to(line["PIVO"], pieces(a.ID, 1000), pieces(b.ID, 2000))},
			"half pieces":              {to(line["VINO"], pieces(a.ID, 500), pieces(b.ID, 1500))},
			"a stranger":               {to(line["VINO"], one(c.ID))},
			"an unknown line":          {to(models.NewID(), one(a.ID))},
			"a line twice":             {to(line["VINO"], one(a.ID)), to(line["VINO"], one(b.ID))},
			"no one":                   {to(line["VINO"])},
		} {
			if _, err := repo.SetSplit(ctx, a.ID, bill.ID, split.ModeItems, parts(a.ID, b.ID), items); !errors.Is(err, expenses.ErrSplitInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}

		// Another mode drops the lines' parts.
		if _, err := repo.SetSplit(ctx, a.ID, bill.ID, split.ModeEqual, parts(a.ID, b.ID), nil); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM expense_item_splits WHERE expense_id = $1`, bill.ID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("lines' parts left: %d, %v", n, err)
		}
		if got, _ = repo.Get(ctx, a.ID, bill.ID); len(got.Items[0].Split) != 0 {
			t.Fatalf("items still split: %+v", got.Items[0].Split)
		}

		// A member whose lines come to less than nothing.
		odd := models.Expense{ID: models.NewID(), IssuedAt: at, Total: 10000, Currency: "RSD", Merchant: "Maxi",
			Items: []models.Item{
				{ID: models.NewID(), Name: "KAFA", Quantity: 1000, Total: 15000},
				{ID: models.NewID(), Name: "POVRATNA NAKNADA", Quantity: 1000, Total: -5000},
			}}
		if err := repo.Insert(ctx, home, odd); err != nil {
			t.Fatal(err)
		}
		bad := []models.ItemSplit{to(odd.Items[0].ID, one(a.ID)), to(odd.Items[1].ID, one(b.ID))}
		if _, err := repo.SetSplit(ctx, a.ID, odd.ID, split.ModeItems, parts(a.ID, b.ID), bad); !errors.Is(err, expenses.ErrSplitInvalid) {
			t.Errorf("negative part: %v", err)
		}

		// A bill without items has no lines to divide.
		plain := models.Expense{ID: models.NewID(), IssuedAt: at, Total: 10000, Currency: "RSD", Merchant: "Pijaca"}
		if err := repo.Insert(ctx, home, plain); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.SetSplit(ctx, a.ID, plain.ID, split.ModeItems, parts(a.ID, b.ID), nil); !errors.Is(err, expenses.ErrSplitInvalid) {
			t.Errorf("without items: %v", err)
		}
	})
}
