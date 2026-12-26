package repositories_test

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories/expenses"
)

func TestPurchases(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, _ := splitHousehold(t, ctx, tx, "prices")
		stranger := newUser(t, ctx, tx, "prices-out")
		repo := expenses.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}
		gtin := testGTIN(t)
		day := func(d int) time.Time { return time.Date(2026, 11, d, 10, 0, 0, 0, time.UTC) }

		add := func(sc models.Scope, owner pgtype.UUID, merchant, currency string, at time.Time, items ...models.Item) []pgtype.UUID {
			t.Helper()
			var ids []pgtype.UUID
			var total models.Amount
			for i := range items {
				items[i].ID = models.NewID()
				ids = append(ids, items[i].ID)
				total += items[i].Total
			}

			e := models.Expense{ID: models.NewID(), OwnerID: owner, IssuedAt: at, Total: total, Currency: currency, Merchant: merchant, Items: items}
			if err := repo.Insert(ctx, sc, e); err != nil {
				t.Fatal(err)
			}

			return ids
		}

		first := add(home, a.ID, "Lidl", "RSD", day(1),
			models.Item{Name: "KAFA MLEVENA 200G", Quantity: 1000, Total: 37999, GTIN: gtin},
			models.Item{Name: "KAFA MLEVENA 500G", Quantity: 1000, Total: 89999})
		// Another member, another shop, the name printed differently: the
		// same product by name; its discount line isn't a purchase.
		second := add(home, b.ID, "Maxi", "RSD", day(5),
			models.Item{Name: "Kafa  mlevena 200g", Quantity: 2000, Total: 79998},
			models.Item{Name: "Kafa mlevena 200g", Quantity: 1000, Total: -2000})
		// Another name, the same barcode; two lines of it on one receipt
		// are one purchase.
		third := add(home, a.ID, "Lidl", "RSD", day(9),
			models.Item{Name: "BELLAROM KAFA 200G", Quantity: 1000, Total: 41999, GTIN: gtin},
			models.Item{Name: "BELLAROM KAFA 200G", Quantity: 2000, Total: 83998, GTIN: gtin})
		slices.SortFunc(third, func(x, y pgtype.UUID) int { return bytes.Compare(x.Bytes[:], y.Bytes[:]) })
		euro := add(home, a.ID, "Spar", "EUR", day(12), models.Item{Name: "kafa mlevena 200g", Quantity: 1000, Total: 450})
		add(models.Scope{UserID: stranger.ID, HouseholdID: stranger.ID}, stranger.ID, "Lidl", "RSD", day(3),
			models.Item{Name: "KAFA MLEVENA 200G", Quantity: 1000, Total: 100, GTIN: gtin})

		got, err := repo.Purchases(ctx, a.ID, first[0])
		if err != nil {
			t.Fatal(err)
		}

		amt := func(n models.Amount) *models.Amount { return &n }
		want := []struct {
			item  pgtype.UUID
			unit  models.Amount
			prev  *models.Amount
			owner pgtype.UUID
		}{
			{euro[0], 450, nil, a.ID},
			{third[0], 41999, amt(39999), a.ID},
			{second[0], 39999, amt(37999), b.ID},
			{first[0], 37999, nil, a.ID},
		}

		if len(got) != len(want) {
			t.Fatalf("got %d purchases, want %d: %+v", len(got), len(want), got)
		}

		for i, w := range want {
			p := got[i]
			if p.ItemID != w.item || p.UnitPrice != w.unit || (w.item == third[0] && (p.Quantity != 3000 || p.Total != 125997)) || p.OwnerID != w.owner || (p.Previous == nil) != (w.prev == nil) ||
				(w.prev != nil && *p.Previous != *w.prev) {
				t.Errorf("purchase %d = %+v (previous %v), want %+v", i, p, p.Previous, w)
			}
		}

		// The 500 g pack is a product of its own.
		if got, err := repo.Purchases(ctx, a.ID, first[1]); err != nil || len(got) != 1 {
			t.Fatalf("500 g: %d purchases, %v", len(got), err)
		}

		// Another household's item gives nothing.
		if got, err := repo.Purchases(ctx, stranger.ID, first[0]); err != nil || len(got) != 0 {
			t.Fatalf("stranger: %+v, %v", got, err)
		}
	})
}
