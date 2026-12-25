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
	"sitnis/pkg/repositories/users"
)

// marked lists the expenses of household h that viewer finds with f,
// with their bookmarks filled in as the service does.
func marked(t *testing.T, ctx context.Context, repo *expenses.Repository, h, viewer pgtype.UUID, f models.ExpenseFilter) []models.Expense {
	t.Helper()

	f.ViewerID = viewer
	list, _, err := repo.List(ctx, h, f)
	if err != nil {
		t.Fatal(err)
	}

	if err := repo.Bookmarks(ctx, viewer, list); err != nil {
		t.Fatal(err)
	}

	return list
}

func ids(list []models.Expense) map[pgtype.UUID]bool {
	out := map[pgtype.UUID]bool{}
	for _, e := range list {
		out[e.ID] = true
	}

	return out
}

func TestBookmarks(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, _ := splitHousehold(t, ctx, tx, "bookmark")
		outsider := newUser(t, ctx, tx, "bookmark-out")
		repo := expenses.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		add := func(owner pgtype.UUID, merchant string, at time.Time) models.Expense {
			e := models.Expense{ID: models.NewID(), OwnerID: owner, IssuedAt: at, Total: 120000, Currency: "RSD", Merchant: merchant}
			if err := repo.Insert(ctx, home, e); err != nil {
				t.Fatal(err)
			}

			return e
		}

		dec := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
		tv := add(a.ID, "Tehnomanija", dec)
		bread := add(a.ID, "Pekara", dec)
		bTV := add(b.ID, "Gigatron", dec.AddDate(0, -1, 0))

		// a bookmarks the TV, then again; the date stays.
		first, err := repo.SetBookmark(ctx, a.ID, a.ID, tv.ID)
		if err != nil || first.CreatedAt.IsZero() {
			t.Fatalf("SetBookmark = %+v, %v", first, err)
		}

		again, err := repo.SetBookmark(ctx, a.ID, a.ID, tv.ID)
		if err != nil || !again.CreatedAt.Equal(first.CreatedAt) {
			t.Fatalf("SetBookmark again = %+v, %v", again, err)
		}

		if _, err := repo.SetBookmark(ctx, a.ID, a.ID, bTV.ID); err != nil {
			t.Fatal(err)
		}

		// b bookmarks a's TV too; each sees only their own.
		if _, err := repo.SetBookmark(ctx, a.ID, b.ID, tv.ID); err != nil {
			t.Fatal(err)
		}

		all := marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{})
		for _, e := range all {
			switch e.ID {
			case tv.ID:
				if e.Bookmark == nil || !e.Bookmark.CreatedAt.Equal(first.CreatedAt) {
					t.Fatalf("a's TV bookmark %+v", e.Bookmark)
				}
			case bTV.ID:
				if e.Bookmark == nil {
					t.Fatalf("a's bookmark on b's TV %+v", e.Bookmark)
				}
			case bread.ID:
				if e.Bookmark != nil {
					t.Fatalf("bread bookmarked: %+v", e.Bookmark)
				}
			}
		}

		if got := ids(marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{Bookmarked: true})); len(got) != 2 || !got[tv.ID] || !got[bTV.ID] {
			t.Fatalf("a's bookmarked = %v", got)
		}

		if got := marked(t, ctx, repo, a.ID, b.ID, models.ExpenseFilter{Bookmarked: true}); len(got) != 1 || got[0].ID != tv.ID || got[0].Bookmark == nil {
			t.Fatalf("b's bookmarked = %+v", got)
		}

		// Combined with the other filters: dates, a member, the merchant.
		if got := ids(marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{Bookmarked: true, From: dec.AddDate(0, 0, -1)})); len(got) != 1 || !got[tv.ID] {
			t.Fatalf("bookmarked in December = %v", got)
		}

		if got := ids(marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{Bookmarked: true, OwnerID: b.ID})); len(got) != 1 || !got[bTV.ID] {
			t.Fatalf("bookmarked of b's = %v", got)
		}

		if got := ids(marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{Bookmarked: true, Merchant: "TEHNO"})); len(got) != 1 || !got[tv.ID] {
			t.Fatalf("bookmarked Tehnomanija = %v", got)
		}

		items, _, err := repo.ListItems(ctx, a.ID, models.ItemFilter{ViewerID: a.ID, Bookmarked: true}, 50, 0)
		if err != nil || len(items) != 2 {
			t.Fatalf("items of bookmarked = %d, %v", len(items), err)
		}

		// Without a viewer, nothing is bookmarked.
		if list, _, _ := repo.List(ctx, a.ID, models.ExpenseFilter{Bookmarked: true}); len(list) != 0 {
			t.Fatalf("bookmarked without a viewer = %d", len(list))
		}

		// Another household's expense isn't found.
		if _, err := repo.SetBookmark(ctx, outsider.ID, outsider.ID, tv.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("outsider bookmark: %v", err)
		}

		if err := repo.DeleteBookmark(ctx, outsider.ID, outsider.ID, tv.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("outsider delete: %v", err)
		}

		// Removing it, twice, is fine.
		for range 2 {
			if err := repo.DeleteBookmark(ctx, a.ID, a.ID, bTV.ID); err != nil {
				t.Fatal(err)
			}
		}

		if got := ids(marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{Bookmarked: true})); len(got) != 1 || !got[tv.ID] {
			t.Fatalf("after delete = %v", got)
		}

		// Deleting the expense deletes its bookmarks.
		if err := repo.Delete(ctx, a.ID, tv.ID); err != nil {
			t.Fatal(err)
		}

		var left int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM expense_bookmarks WHERE expense_id = $1`, tv.ID).Scan(&left); err != nil || left != 0 {
			t.Fatalf("bookmarks of a deleted expense: %d, %v", left, err)
		}
	})
}

func TestBookmarksMembersLeave(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b, c := splitHousehold(t, ctx, tx, "bookmark-leave")
		repo, hh := expenses.New(tx), households.New(tx)
		home := models.Scope{UserID: a.ID, HouseholdID: a.ID}

		add := func(owner pgtype.UUID) models.Expense {
			e := models.Expense{ID: models.NewID(), OwnerID: owner, IssuedAt: time.Now(), Total: 50000, Currency: "RSD", Merchant: "Kafana"}
			if err := repo.Insert(ctx, home, e); err != nil {
				t.Fatal(err)
			}

			return e
		}

		aBill, cBill := add(a.ID), add(c.ID)
		for _, m := range []struct{ user, bill pgtype.UUID }{{a.ID, cBill.ID}, {c.ID, aBill.ID}, {c.ID, cBill.ID}, {b.ID, aBill.ID}} {
			if _, err := repo.SetBookmark(ctx, a.ID, m.user, m.bill); err != nil {
				t.Fatal(err)
			}
		}

		// c leaves with their bill: a's bookmark on it and theirs on a's
		// go; theirs on their own bill goes with them.
		left, err := hh.Leave(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatalf("constraints after leaving: %v", err)
		}

		if got := ids(marked(t, ctx, repo, a.ID, a.ID, models.ExpenseFilter{Bookmarked: true})); len(got) != 0 {
			t.Fatalf("a's after c left = %v", got)
		}

		if got := ids(marked(t, ctx, repo, left, c.ID, models.ExpenseFilter{Bookmarked: true})); len(got) != 1 || !got[cBill.ID] {
			t.Fatalf("c's after leaving = %v", got)
		}

		// b deletes their account: their bookmark goes too.
		if _, err := users.New(tx).Delete(ctx, b.ID, pgtype.UUID{}); err != nil {
			t.Fatal(err)
		}

		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM expense_bookmarks WHERE user_id = $1`, b.ID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("b's bookmarks after deleting the account: %d, %v", n, err)
		}
	})
}
