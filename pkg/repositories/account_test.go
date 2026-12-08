package repositories_test

import (
	"context"
	"errors"
	"slices"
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

// household puts guest in host's household (whose ID is host's).
func household(t *testing.T, ctx context.Context, tx pgx.Tx, host, guest models.User) {
	t.Helper()

	code := []byte("delete-" + guest.ID.String())
	hh := households.New(tx)
	if err := hh.CreateInvite(ctx, host.ID, host.ID, code, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if _, err := hh.Join(ctx, guest.ID, code); err != nil {
		t.Fatal(err)
	}
}

// addExpense stores an expense with one item for owner in household,
// entered by by.
func addExpense(t *testing.T, ctx context.Context, tx pgx.Tx, household, by, owner pgtype.UUID, invoice string) models.Expense {
	t.Helper()

	e := models.Expense{ID: models.NewID(), OwnerID: owner, IssuedAt: time.Now(), Total: 100, Currency: "RSD",
		Merchant: "Pekara", InvoiceNumber: invoice,
		Items: []models.Item{{ID: models.NewID(), Name: "Hleb", Quantity: 1000, Total: 100}}}
	if err := expenses.New(tx).Insert(ctx, models.Scope{UserID: by, HouseholdID: household}, e); err != nil {
		t.Fatal(err)
	}

	return e
}

func count(t *testing.T, ctx context.Context, tx pgx.Tx, query string, args ...any) int {
	t.Helper()

	var n int
	if err := tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// immediate checks the deferred foreign keys now, as the commit would.
func immediate(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()

	if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		t.Fatalf("constraints at commit: %v", err)
	}
}

func addReport(t *testing.T, ctx context.Context, tx pgx.Tx, user, household pgtype.UUID, month, key string) {
	t.Helper()

	if _, err := tx.Exec(ctx, `
		INSERT INTO monthly_reports (user_id, household_id, month, scope, storage_key, size)
		VALUES ($1, $2, $3, 'own', $4, 10)`, user, household, month, key); err != nil {
		t.Fatal(err)
	}
}

func addExport(t *testing.T, ctx context.Context, tx pgx.Tx, user pgtype.UUID, status, key string) {
	t.Helper()

	var err error
	if status == "ready" {
		_, err = tx.Exec(ctx, `
			INSERT INTO data_exports (user_id, status, storage_key, size, ready_at, expires_at)
			VALUES ($1, 'ready', $2, 10, now(), now() + interval '7 days')`, user, key)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO data_exports (user_id, status, storage_key) VALUES ($1, $2, NULLIF($3, ''))`, user, status, key)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// Given to another member, the user's expenses and items become theirs;
// a receipt they already have isn't duplicated. The household stays.
func TestDeleteAccountHandsOver(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		host, guest := newUser(t, ctx, tx, "del-host"), newUser(t, ctx, tx, "del-guest")
		household(t, ctx, tx, host, guest)
		if _, err := tx.Exec(ctx, `UPDATE users SET display_name = 'Marko' WHERE id = $1`, host.ID); err != nil {
			t.Fatal(err)
		}

		own := addExpense(t, ctx, tx, host.ID, guest.ID, guest.ID, "")
		dup := addExpense(t, ctx, tx, host.ID, guest.ID, guest.ID, "INV-"+guest.ID.String())
		if _, err := tx.Exec(ctx, `UPDATE expenses SET invoice_number = $2 WHERE id = $1`,
			addExpense(t, ctx, tx, host.ID, host.ID, host.ID, "").ID, dup.InvoiceNumber); err != nil {
			t.Fatal(err)
		}

		d, err := users.New(tx).Delete(ctx, guest.ID, host.ID)
		if err != nil || d.GivenTo != "Marko" || d.Email != guest.Email || d.DisplayName != "Ana" {
			t.Fatalf("Delete = %+v, %v", d, err)
		}

		immediate(t, ctx, tx)

		got, err := expenses.New(tx).Get(ctx, host.ID, own.ID)
		if err != nil || got.OwnerID != host.ID || got.AddedBy.Valid || got.Items[0].OwnerID != host.ID {
			t.Fatalf("handed over: %+v, %v", got, err)
		}

		if n := count(t, ctx, tx, `SELECT count(*) FROM expenses WHERE id = $1`, dup.ID); n != 0 {
			t.Fatal("a duplicate receipt was kept")
		}

		if n := count(t, ctx, tx, `SELECT count(*) FROM users WHERE id = $1`, guest.ID) +
			count(t, ctx, tx, `SELECT count(*) FROM household_members WHERE user_id = $1`, guest.ID) +
			count(t, ctx, tx, `SELECT count(*) FROM expense_items WHERE owner_id = $1`, guest.ID); n != 0 {
			t.Fatalf("%d of the user's rows left", n)
		}

		if n := count(t, ctx, tx, `SELECT count(*) FROM households WHERE id = $1`, host.ID); n != 1 {
			t.Fatal("the household was deleted")
		}
	})
}

// Without a handover the user's expenses go; one they entered for another
// member stays, with nobody as its adder.
func TestDeleteAccountWithoutHandover(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		host, guest := newUser(t, ctx, tx, "del-host"), newUser(t, ctx, tx, "del-guest")
		household(t, ctx, tx, host, guest)

		own := addExpense(t, ctx, tx, host.ID, guest.ID, guest.ID, "")
		forHost := addExpense(t, ctx, tx, host.ID, guest.ID, host.ID, "")

		if _, err := users.New(tx).Delete(ctx, guest.ID, pgtype.UUID{}); err != nil {
			t.Fatal(err)
		}

		immediate(t, ctx, tx)

		if n := count(t, ctx, tx, `SELECT count(*) FROM expenses WHERE id = $1`, own.ID) +
			count(t, ctx, tx, `SELECT count(*) FROM expense_items WHERE expense_id = $1`, own.ID); n != 0 {
			t.Fatal("the user's expense survived")
		}

		got, err := expenses.New(tx).Get(ctx, host.ID, forHost.ID)
		if err != nil || got.OwnerID != host.ID || got.AddedBy.Valid || len(got.Items) != 1 {
			t.Fatalf("an expense entered for the host: %+v, %v", got, err)
		}
	})
}

// The last member's household goes with them, and with it former
// members' reports of it.
func TestDeleteAccountLastMember(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u, other := newUser(t, ctx, tx, "del-last"), newUser(t, ctx, tx, "del-other")
		e := addExpense(t, ctx, tx, u.ID, u.ID, u.ID, "")

		if _, err := users.New(tx).SetPhotoKey(ctx, u.ID, "users/last/photo.jpg"); err != nil {
			t.Fatal(err)
		}
		addReport(t, ctx, tx, u.ID, u.ID, "2026-11-01", "reports/last.pdf")
		addReport(t, ctx, tx, other.ID, u.ID, "2026-10-01", "reports/former.pdf")
		addReport(t, ctx, tx, other.ID, other.ID, "2026-11-01", "reports/other.pdf")
		addExport(t, ctx, tx, u.ID, "ready", "exports/last.zip")
		addExport(t, ctx, tx, u.ID, "failed", "")

		d, err := users.New(tx).Delete(ctx, u.ID, pgtype.UUID{})
		if err != nil {
			t.Fatal(err)
		}

		slices.Sort(d.Files)
		if want := []string{"exports/last.zip", "reports/former.pdf", "reports/last.pdf", "users/last/photo.jpg"}; !slices.Equal(d.Files, want) {
			t.Fatalf("files %q, want %q", d.Files, want)
		}

		immediate(t, ctx, tx)

		if n := count(t, ctx, tx, `SELECT count(*) FROM households WHERE id = $1`, u.ID) +
			count(t, ctx, tx, `SELECT count(*) FROM category_groups WHERE household_id = $1`, u.ID) +
			count(t, ctx, tx, `SELECT count(*) FROM expenses WHERE id = $1`, e.ID) +
			count(t, ctx, tx, `SELECT count(*) FROM data_exports WHERE user_id = $1`, u.ID); n != 0 {
			t.Fatalf("%d rows left", n)
		}

		if n := count(t, ctx, tx, `SELECT count(*) FROM monthly_reports WHERE user_id = $1`, other.ID); n != 1 {
			t.Fatalf("%d of the other user's reports left, want 1", n)
		}
	})
}

// Expenses go only to another member of the household; a pending export
// blocks the deletion. Refused, nothing changes.
func TestDeleteAccountRefused(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		host, guest, outsider := newUser(t, ctx, tx, "del-host"), newUser(t, ctx, tx, "del-guest"), newUser(t, ctx, tx, "del-out")
		household(t, ctx, tx, host, guest)
		e := addExpense(t, ctx, tx, host.ID, guest.ID, guest.ID, "")
		repo := users.New(tx)

		for _, to := range []pgtype.UUID{outsider.ID, guest.ID, models.NewID()} {
			if _, err := repo.Delete(ctx, guest.ID, to); !errors.Is(err, users.ErrNotMember) {
				t.Fatalf("give to %v: %v", to, err)
			}
		}

		if _, err := repo.Delete(ctx, outsider.ID, host.ID); !errors.Is(err, users.ErrNotMember) {
			t.Fatalf("give to another household's member: %v", err)
		}

		if _, err := repo.Delete(ctx, models.NewID(), pgtype.UUID{}); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown user: %v", err)
		}

		addExport(t, ctx, tx, guest.ID, "pending", "")
		if _, err := repo.Delete(ctx, guest.ID, host.ID); !errors.Is(err, users.ErrExportPending) {
			t.Fatalf("with a pending export: %v", err)
		}

		if got, err := expenses.New(tx).Get(ctx, host.ID, e.ID); err != nil || got.OwnerID != guest.ID {
			t.Fatalf("after refusals: %+v, %v", got, err)
		}

		if n := count(t, ctx, tx, `SELECT count(*) FROM users WHERE id = ANY($1)`, []pgtype.UUID{host.ID, guest.ID, outsider.ID}); n != 3 {
			t.Fatalf("%d users left, want 3", n)
		}

		// Once it is done, the account can go.
		if _, err := tx.Exec(ctx, `UPDATE data_exports SET status = 'failed' WHERE user_id = $1`, guest.ID); err != nil {
			t.Fatal(err)
		}

		if _, err := repo.Delete(ctx, guest.ID, host.ID); err != nil {
			t.Fatal(err)
		}

		immediate(t, ctx, tx)
	})
}
