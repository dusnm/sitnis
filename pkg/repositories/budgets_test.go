package repositories_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/budgets"
	"sitnis/pkg/repositories/categories"
)

// A household's budget is stored with its split; a new split replaces
// the old one, none keeps it, and a group's deletion takes its share.
func TestBudgets(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo, cats := budgets.New(tx), categories.New(tx)
		u := newUser(t, ctx, tx, "budget")

		if _, err := repo.Get(ctx, u.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Get without a budget: %v", err)
		}

		groups, err := cats.Groups(ctx, u.ID)
		if err != nil || len(groups) != 1 {
			t.Fatalf("groups %v, %v", groups, err)
		}

		other := groups[0].ID
		own, err := cats.CreateGroup(ctx, u.ID, "Putovanja")
		if err != nil {
			t.Fatal(err)
		}

		b, err := repo.Put(ctx, models.Budget{HouseholdID: u.ID, Amount: 6000000, Currency: "RSD", StartDay: 15, Advanced: true,
			Shares: []models.BudgetShare{{GroupID: other, Share: 2500}, {GroupID: own.ID, Share: 7500}}})
		if err != nil || b.Amount != 6000000 || b.StartDay != 15 || !b.Advanced || len(b.Shares) != 2 || b.UpdatedAt.IsZero() {
			t.Fatalf("Put = %+v, %v", b, err)
		}

		// Without shares, the split stays.
		b, err = repo.Put(ctx, models.Budget{HouseholdID: u.ID, Amount: 5000000, Currency: "EUR", StartDay: 1})
		if err != nil || b.Amount != 5000000 || b.Currency != "EUR" || b.Advanced || len(b.Shares) != 2 {
			t.Fatalf("Put without shares = %+v, %v", b, err)
		}

		// A new split replaces it.
		b, err = repo.Put(ctx, models.Budget{HouseholdID: u.ID, Amount: 5000000, Currency: "RSD", StartDay: 1,
			Shares: []models.BudgetShare{{GroupID: other, Share: 10000, Locked: true}}})
		if err != nil || len(b.Shares) != 1 || b.Shares[0].Share != 10000 || !b.Shares[0].Locked {
			t.Fatalf("Put with new shares = %+v, %v", b, err)
		}

		// Another household's group.
		stranger := newUser(t, ctx, tx, "budget-other")
		sg, _ := cats.Groups(ctx, stranger.ID)
		if _, err := repo.Put(ctx, models.Budget{HouseholdID: u.ID, Amount: 1, Currency: "RSD", StartDay: 1,
			Shares: []models.BudgetShare{{GroupID: sg[0].ID, Share: 10000}}}); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("another household's group: %v", err)
		}

		// Deleting a group takes its share with it.
		if _, err := repo.Put(ctx, models.Budget{HouseholdID: u.ID, Amount: 1, Currency: "RSD", StartDay: 1,
			Shares: []models.BudgetShare{{GroupID: other, Share: 4000}, {GroupID: own.ID, Share: 6000}}}); err != nil {
			t.Fatal(err)
		}

		if err := cats.DeleteGroup(ctx, u.ID, own.ID); err != nil {
			t.Fatal(err)
		}

		if b, err := repo.Get(ctx, u.ID); err != nil || len(b.Shares) != 1 || b.Shares[0].GroupID != other {
			t.Fatalf("after deleting a group: %+v, %v", b, err)
		}

		if err := repo.Delete(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		if err := repo.Delete(ctx, u.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("second Delete: %v", err)
		}

		var left int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM budget_groups WHERE household_id = $1`, u.ID).Scan(&left); err != nil || left != 0 {
			t.Fatalf("shares left: %d, %v", left, err)
		}
	})
}
