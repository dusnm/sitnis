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
	"sitnis/pkg/repositories/subscriptions"
	"sitnis/pkg/subscription"
	"sitnis/pkg/taxonomy"
)

// pretplate gives the household Obrazovanje i slobodno vreme and its
// Pretplate category, as new households and the 1.5.0 upgrade have.
func pretplate(t *testing.T, ctx context.Context, tx pgx.Tx, household pgtype.UUID) pgtype.UUID {
	t.Helper()

	var group, category pgtype.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO category_groups (household_id, name, code) VALUES ($1, 'Obrazovanje i slobodno vreme', 9) RETURNING id`,
		household).Scan(&group); err != nil {
		t.Fatal(err)
	}

	if err := tx.QueryRow(ctx, `
		INSERT INTO categories (household_id, name, code, group_id) VALUES ($1, 'Pretplate', $2, $3) RETURNING id`,
		household, taxonomy.Subscriptions, group).Scan(&category); err != nil {
		t.Fatal(err)
	}

	return category
}

func belgrade(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		t.Fatal(err)
	}

	return loc
}

func newSubscription(owner models.User, name string, next time.Time) models.Subscription {
	return models.Subscription{
		ID: models.NewID(), HouseholdID: owner.ID, OwnerID: owner.ID, AddedBy: owner.ID, Name: name, Amount: 119900, Currency: "RSD",
		Period: subscription.Monthly, AnchorOn: next, NextDueOn: next,
	}
}

func TestSubscriptionCharges(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a := newUser(t, ctx, tx, "sub")
		category := pretplate(t, ctx, tx, a.ID)
		repo := subscriptions.New(tx)
		today, loc := belgradeToday(t), belgrade(t)

		// Two months behind: three charges are due, today's included.
		anchor := plan.AddMonths(today, -2)
		s := newSubscription(a, "Netflix", anchor)
		s.Website = "https://netflix.com"
		if err := repo.Insert(ctx, s); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, a.ID, s.ID)
		if err != nil || got.Name != "Netflix" || !got.NextDueOn.Equal(anchor) || got.IconStatus != models.IconPending || got.Cancelled() {
			t.Fatalf("Get = %+v, %v", got, err)
		}

		if ids, err := repo.DueIDs(ctx, today); err != nil || !containsID(ids, s.ID) {
			t.Fatalf("DueIDs = %v, %v", ids, err)
		}

		made, err := repo.Charge(ctx, s.ID, today, loc)
		if err != nil || made != 3 {
			t.Fatalf("Charge = %d, %v", made, err)
		}

		rows, err := tx.Query(ctx, `
			SELECT e.subscription_due_on, e.issued_at, e.total, e.merchant, e.added_by, i.name, i.category_id, i.category_source, i.total
			FROM expenses e JOIN expense_items i ON i.expense_id = e.id
			WHERE e.subscription_id = $1 ORDER BY e.subscription_due_on`, s.ID)
		if err != nil {
			t.Fatal(err)
		}

		type charge struct {
			due       pgtype.Date
			issued    time.Time
			total     int64
			merchant  string
			addedBy   pgtype.UUID
			item      string
			category  pgtype.UUID
			source    string
			itemTotal int64
		}
		charges, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (charge, error) {
			var c charge
			err := r.Scan(&c.due, &c.issued, &c.total, &c.merchant, &c.addedBy, &c.item, &c.category, &c.source, &c.itemTotal)
			return c, err
		})
		if err != nil || len(charges) != 3 {
			t.Fatalf("%d charges, %v", len(charges), err)
		}

		period := subscription.Period{Kind: subscription.Monthly}
		for k, c := range charges {
			d := subscription.Nth(period, anchor, k)
			issued := c.issued.In(loc)
			if !c.due.Time.Equal(d) || issued.Hour() != 12 || issued.Day() != d.Day() || c.total != 119900 || c.itemTotal != 119900 ||
				c.merchant != "Netflix" || c.addedBy.Valid || c.item != subscription.Label(period, d) || c.category != category || c.source != "user" {
				t.Errorf("charge %d = %+v", k, c)
			}
		}

		got, _ = repo.Get(ctx, a.ID, s.ID)
		if want := plan.AddMonths(anchor, 3); !got.NextDueOn.Equal(want) {
			t.Errorf("next %v, want %v", got.NextDueOn, want)
		}

		// Charged once: again, nothing; nor after a charge is deleted.
		if made, err := repo.Charge(ctx, s.ID, today, loc); err != nil || made != 0 {
			t.Fatalf("second Charge = %d, %v", made, err)
		}

		if _, err := tx.Exec(ctx, `DELETE FROM expenses WHERE subscription_id = $1 AND subscription_due_on = $2`, s.ID, today); err != nil {
			t.Fatal(err)
		}

		if made, _ := repo.Charge(ctx, s.ID, today, loc); made != 0 {
			t.Fatalf("deleted charge made again: %d", made)
		}

		// Deleting the subscription keeps its expenses, unlinked.
		if icon, err := repo.Delete(ctx, a.ID, s.ID); err != nil || icon != "" {
			t.Fatalf("Delete = %q, %v", icon, err)
		}

		if n := count(t, ctx, tx, `SELECT count(*) FROM expenses WHERE owner_id = $1 AND merchant = 'Netflix' AND subscription_id IS NULL`, a.ID); n != 2 {
			t.Fatalf("%d expenses kept", n)
		}

		if _, err := repo.Get(ctx, a.ID, s.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("deleted: %v", err)
		}
	})
}

func containsID(ids []pgtype.UUID, id pgtype.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}

	return false
}

func TestSubscriptionCancelResume(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a := newUser(t, ctx, tx, "subc")
		b := newUser(t, ctx, tx, "subd")
		repo := subscriptions.New(tx)
		today, loc := belgradeToday(t), belgrade(t)

		s := newSubscription(a, "Teretana", today)
		if err := repo.Insert(ctx, s); err != nil {
			t.Fatal(err)
		}

		// Another household sees nothing of it.
		if err := repo.Cancel(ctx, b.ID, s.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("other household's Cancel: %v", err)
		}

		if err := repo.Cancel(ctx, a.ID, s.ID); err != nil {
			t.Fatal(err)
		}

		if err := repo.Cancel(ctx, a.ID, s.ID); !errors.Is(err, subscriptions.ErrCancelled) {
			t.Fatalf("cancelled twice: %v", err)
		}

		// A cancelled one isn't due, nor charged, and isn't uncategorized
		// when the household has no Pretplate.
		if ids, _ := repo.DueIDs(ctx, today); containsID(ids, s.ID) {
			t.Fatal("cancelled is due")
		}

		if made, err := repo.Charge(ctx, s.ID, today, loc); err != nil || made != 0 {
			t.Fatalf("cancelled Charge = %d, %v", made, err)
		}

		list, err := repo.List(ctx, a.ID, pgtype.UUID{})
		if err != nil || len(list) != 1 || !list[0].Cancelled() {
			t.Fatalf("List = %+v, %v", list, err)
		}

		next := today.AddDate(0, 0, 3)
		if err := repo.Resume(ctx, a.ID, s.ID, next); err != nil {
			t.Fatal(err)
		}

		if err := repo.Resume(ctx, a.ID, s.ID, next); !errors.Is(err, subscriptions.ErrActive) {
			t.Fatalf("resumed twice: %v", err)
		}

		got, _ := repo.Get(ctx, a.ID, s.ID)
		if got.Cancelled() || !got.NextDueOn.Equal(next) || !got.AnchorOn.Equal(next) {
			t.Fatalf("resumed: %+v", got)
		}

		// Without a Pretplate category the charge's item has none.
		if made, err := repo.Charge(ctx, s.ID, next, loc); err != nil || made != 1 {
			t.Fatalf("Charge = %d, %v", made, err)
		}

		if n := count(t, ctx, tx, `
			SELECT count(*) FROM expense_items i JOIN expenses e ON e.id = i.expense_id
			WHERE e.subscription_id = $1 AND i.category_id IS NULL`, s.ID); n != 1 {
			t.Fatalf("%d uncategorized items", n)
		}

		// An owner from another household is refused.
		other := newSubscription(a, "X", today)
		other.OwnerID = b.ID
		if err := repo.Insert(ctx, other); !errors.Is(err, subscriptions.ErrNotMember) {
			t.Fatalf("foreign owner: %v", err)
		}
	})
}

func TestSubscriptionIcons(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a := newUser(t, ctx, tx, "subi")
		repo := subscriptions.New(tx)
		today := belgradeToday(t)

		s := newSubscription(a, "Spotify", today.AddDate(0, 0, 5))
		s.Website = "https://spotify.com"
		if err := repo.Insert(ctx, s); err != nil {
			t.Fatal(err)
		}

		pending, ok, err := repo.PendingIcon(ctx)
		if err != nil || !ok || pending.IconStatus != models.IconPending {
			t.Fatalf("PendingIcon = %+v, %v, %v", pending, ok, err)
		}

		if ok, err := repo.SetIcon(ctx, s.ID, s.Website, "households/x/icon-1.png"); err != nil || !ok {
			t.Fatalf("SetIcon = %v, %v", ok, err)
		}

		got, _ := repo.Get(ctx, a.ID, s.ID)
		if got.IconStatus != models.IconReady || got.IconKey != "households/x/icon-1.png" || got.IconFetchedAt.IsZero() {
			t.Fatalf("ready: %+v", got)
		}

		// A new website drops the icon (returned, to delete its file) and
		// makes a new one pending; a fetch of the old site is stale.
		got.Website = "https://open.spotify.com"
		if old, err := repo.Update(ctx, got); err != nil || old != "households/x/icon-1.png" {
			t.Fatalf("Update = %q, %v", old, err)
		}

		if ok, _ := repo.SetIcon(ctx, s.ID, "https://spotify.com", "households/x/icon-2.png"); ok {
			t.Fatal("stale icon stored")
		}

		got, _ = repo.Get(ctx, a.ID, s.ID)
		if got.IconStatus != models.IconPending || got.IconKey != "" {
			t.Fatalf("after website change: %+v", got)
		}

		if ok, _ := repo.SetIcon(ctx, s.ID, got.Website, ""); !ok {
			t.Fatal("failure not recorded")
		}

		if got, _ = repo.Get(ctx, a.ID, s.ID); got.IconStatus != models.IconFailed {
			t.Fatalf("failed: %+v", got)
		}

		// Other edits keep the icon state; no website, no icon.
		got.Amount = 99900
		if old, err := repo.Update(ctx, got); err != nil || old != "" {
			t.Fatalf("amount Update = %q, %v", old, err)
		}

		if got, _ = repo.Get(ctx, a.ID, s.ID); got.IconStatus != models.IconFailed || got.Amount != 99900 {
			t.Fatalf("after amount: %+v", got)
		}

		got.Website = ""
		if _, err := repo.Update(ctx, got); err != nil {
			t.Fatal(err)
		}

		if got, _ = repo.Get(ctx, a.ID, s.ID); got.IconStatus != "" || got.Website != "" {
			t.Fatalf("no website: %+v", got)
		}
	})
}

func TestSubscriptionHouseholdMove(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		host := newUser(t, ctx, tx, "subh")
		guest := newUser(t, ctx, tx, "subg")
		repo := subscriptions.New(tx)

		s := newSubscription(guest, "HBO", belgradeToday(t).AddDate(0, 0, 1))
		if err := repo.Insert(ctx, s); err != nil {
			t.Fatal(err)
		}

		household(t, ctx, tx, host, guest)
		immediate(t, ctx, tx)

		if _, err := repo.Get(ctx, guest.ID, s.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("left behind: %v", err)
		}

		got, err := repo.Get(ctx, host.ID, s.ID)
		if err != nil || got.OwnerID != guest.ID {
			t.Fatalf("moved: %+v, %v", got, err)
		}

		// Listed for the household, and for its owner only.
		if list, _ := repo.List(ctx, host.ID, guest.ID); len(list) != 1 {
			t.Fatalf("owner's list: %d", len(list))
		}

		if list, _ := repo.List(ctx, host.ID, host.ID); len(list) != 0 {
			t.Fatalf("host's list: %d", len(list))
		}
	})
}
