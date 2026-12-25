package repositories_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/shoplogos"
	"sitnis/pkg/repositories/subscriptions"
)

func TestShopLogos(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u := newUser(t, ctx, tx, "logos")
		home := models.Scope{UserID: u.ID, HouseholdID: u.ID}
		exp := expenses.New(tx)
		repo := shoplogos.New(tx)

		dec := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
		add := func(merchant, taxID string) models.Expense {
			e := models.Expense{ID: models.NewID(), OwnerID: u.ID, IssuedAt: dec, Total: 120000, Currency: "RSD", Merchant: merchant, TaxID: taxID}
			if err := exp.Insert(ctx, home, e); err != nil {
				t.Fatal(err)
			}

			return e
		}

		byPIB := add("BRICO S DOO", "907730128")
		byMB := add("LIDL SRBIJA KD", "906884584")
		none := add("Pekara", "")

		// The orgs: one gives its PIB, one its MB, which the seller was
		// matched to; a third never gets a logo.
		orgs := []shoplogos.Org{
			{ID: "aaaaaaaaaaaaaaaaaaaaaaa1", Name: "Brico", LogoURL: "https://x/brico.png"},
			{ID: "aaaaaaaaaaaaaaaaaaaaaaa2", Name: "Lidl", ThumbURL: "https://x/lidl-100.png"},
			{ID: "aaaaaaaaaaaaaaaaaaaaaaa3", Name: "Nobody"},
		}
		if err := repo.Seen(ctx, orgs); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO shop_activities (tax_id, mb, resolved_at) VALUES ('906884584', '90699264', now())`); err != nil {
			t.Fatal(err)
		}

		next, ok, err := repo.Next(ctx, time.Now().Add(-time.Hour))
		if err != nil || !ok || next.Status != shoplogos.Pending {
			t.Fatalf("Next = %+v, %v, %v", next, ok, err)
		}

		save := func(res shoplogos.Result) string {
			t.Helper()
			old, err := repo.Save(ctx, res)
			if err != nil {
				t.Fatal(err)
			}

			return old
		}

		save(shoplogos.Result{OrgID: orgs[0].ID, TaxID: "907730128", FileKey: "shop-logos/brico-1.png"})
		save(shoplogos.Result{OrgID: orgs[1].ID, MB: "90699264", Website: "https://lidl.example", FileKey: "shop-logos/lidl-1.png"})
		save(shoplogos.Result{OrgID: orgs[2].ID})

		if n, err := repo.LinkSellers(ctx); err != nil || n != 2 {
			t.Fatalf("LinkSellers = %d, %v; want 2", n, err)
		}

		if n, err := repo.LinkSellers(ctx); err != nil || n != 0 {
			t.Fatalf("LinkSellers again = %d, %v; want 0", n, err)
		}

		// Nothing is due: two ready, one failed just now.
		if l, ok, err := repo.Next(ctx, time.Now().Add(-time.Hour)); err != nil || ok {
			t.Fatalf("Next with nothing due = %+v, %v, %v", l, ok, err)
		}

		// A failed one is due again after the retry period.
		if l, ok, err := repo.Next(ctx, time.Now().Add(time.Hour)); err != nil || !ok || l.ID != orgs[2].ID {
			t.Fatalf("Next for a retry = %+v, %v, %v", l, ok, err)
		}

		list := []models.Expense{byPIB, byMB, none}
		if err := exp.ShopLogos(ctx, list); err != nil {
			t.Fatal(err)
		}

		if list[0].Logo == nil || list[0].Logo.Kind != models.LogoShop || list[0].Logo.ID != orgs[0].ID || list[0].Logo.Version != "1" {
			t.Errorf("by PIB: logo %+v", list[0].Logo)
		}

		if list[1].Logo == nil || list[1].Logo.ID != orgs[1].ID {
			t.Errorf("by MB: logo %+v", list[1].Logo)
		}

		if list[2].Logo != nil {
			t.Errorf("without a PIB: logo %+v", list[2].Logo)
		}

		// A subscription's charge shows its subscription's icon, even
		// from a shop with a logo; none while the icon isn't fetched.
		subs := subscriptions.New(tx)
		sub := newSubscription(u, "Lidl Plus", belgradeToday(t).AddDate(0, 0, 5))
		sub.Website = "https://lidl.example"
		if err := subs.Insert(ctx, sub); err != nil {
			t.Fatal(err)
		}

		charge := add("Lidl Plus", "906884584")
		if _, err := tx.Exec(ctx, `UPDATE expenses SET subscription_id = $1 WHERE id = $2`, sub.ID, charge.ID); err != nil {
			t.Fatal(err)
		}

		charge.SubscriptionID = sub.ID
		list = []models.Expense{charge}
		if err := exp.ShopLogos(ctx, list); err != nil || list[0].Logo == nil || list[0].Logo.Kind != models.LogoShop {
			t.Fatalf("a charge before its icon: logo %+v, %v", list[0].Logo, err)
		}

		if ok, err := subs.SetIcon(ctx, sub.ID, sub.Website, "households/x/icon-1.png"); err != nil || !ok {
			t.Fatalf("SetIcon = %v, %v", ok, err)
		}

		list = []models.Expense{charge}
		if err := exp.ShopLogos(ctx, list); err != nil {
			t.Fatal(err)
		}

		if l := list[0].Logo; l == nil || l.Kind != models.LogoSubscription || l.ID != sub.ID.String() || l.Version == "" {
			t.Fatalf("a charge: logo %+v", l)
		}

		// The match is cleared (the register is imported again): the
		// link stays.
		if _, err := tx.Exec(ctx, `DELETE FROM shop_activities`); err != nil {
			t.Fatal(err)
		}

		list = []models.Expense{byMB}
		if err := exp.ShopLogos(ctx, list); err != nil || list[0].Logo == nil {
			t.Fatalf("after the match is cleared: logo %+v, %v", list[0].Logo, err)
		}

		// Lidl's logo changes: it is fetched again, showing the old one
		// meanwhile; the new file replaces it at the next version.
		orgs[1].ThumbURL = "https://x/lidl-new-100.png"
		if err := repo.Seen(ctx, orgs[1:2]); err != nil {
			t.Fatal(err)
		}

		if l, err := repo.Get(ctx, orgs[1].ID); err != nil || l.Status != shoplogos.Pending || l.FileKey != "shop-logos/lidl-1.png" {
			t.Fatalf("after a new logo = %+v, %v", l, err)
		}

		list = []models.Expense{byMB}
		if err := exp.ShopLogos(ctx, list); err != nil || list[0].Logo == nil {
			t.Fatalf("while fetching again: logo %+v, %v", list[0].Logo, err)
		}

		if old := save(shoplogos.Result{OrgID: orgs[1].ID, MB: "90699264", FileKey: "shop-logos/lidl-2.png"}); old != "shop-logos/lidl-1.png" {
			t.Errorf("Save replaced %q, want the old file", old)
		}

		// A failed fetch keeps the file there is.
		if err := repo.Seen(ctx, []shoplogos.Org{{ID: orgs[1].ID, Name: "Lidl", ThumbURL: "https://x/lidl-3.png"}}); err != nil {
			t.Fatal(err)
		}

		if old := save(shoplogos.Result{OrgID: orgs[1].ID, MB: "90699264"}); old != "" {
			t.Errorf("a failed fetch replaced %q", old)
		}

		l, err := repo.Get(ctx, orgs[1].ID)
		if err != nil || l.Status != shoplogos.Ready || l.FileKey != "shop-logos/lidl-2.png" || l.Version != 2 {
			t.Fatalf("after a failed refetch = %+v, %v", l, err)
		}
	})
}
