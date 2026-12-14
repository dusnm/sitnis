package repositories_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/plan"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/notifications"
	"sitnis/pkg/repositories/users"
)

// mine keeps the cheques of the given expenses: the database may hold
// others due the same day.
func mine(list []models.Obligation, ids ...pgtype.UUID) []models.Obligation {
	var out []models.Obligation
	for _, c := range list {
		for _, id := range ids {
			if c.ExpenseID == id {
				out = append(out, c)
			}
		}
	}

	return out
}

func TestChequeReminders(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		inbox := notifications.New(tx)
		repo := expenses.New(tx)
		ana, ivan := newUser(t, ctx, tx, "cheques-ana"), newUser(t, ctx, tx, "cheques-ivan")
		if err := users.New(tx).SetAppPrefs(ctx, ana.ID, models.AppPrefs{Cheques: true}); err != nil {
			t.Fatal(err)
		}

		if u, err := users.New(tx).GetByID(ctx, ana.ID); err != nil || u.AppPrefs != (models.AppPrefs{Cheques: true}) {
			t.Fatalf("app prefs %+v, %v", u.AppPrefs, err)
		}

		// Far ahead, so no one else's cheques are due then.
		day := time.Date(2099, 3, 10, 0, 0, 0, 0, time.UTC)
		add := func(u models.User, merchant, method string, fee models.Amount, dates ...time.Time) pgtype.UUID {
			t.Helper()

			e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 1500000, Currency: "RSD", Merchant: merchant}
			if err := repo.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}

			if err := repo.SetPlan(ctx, u.ID, e.ID, models.Plan{Method: method, Fee: fee, Installments: installments(dates...)}); err != nil {
				t.Fatal(err)
			}

			return e.ID
		}

		tv := add(ana, "Tehnomanija", plan.MethodCheques, 3000, day, day.AddDate(0, 1, 0), day.AddDate(0, 2, 0))
		sofa := add(ivan, "Matis", plan.MethodCheques, 0, day, day.AddDate(0, 1, 0))
		card := add(ana, "Gigatron", plan.MethodCard, 0, day, day.AddDate(0, 1, 0))
		held := add(ana, "Lesnina", plan.MethodCheques, 0, day, day.AddDate(0, 1, 0))
		if err := repo.SetUncashed(ctx, ana.ID, held, 1, true); err != nil {
			t.Fatal(err)
		}

		// Only the first cheques of tv and sofa: card installments and a
		// cheque marked as not cashed get no reminder.
		all, err := inbox.ChequesDue(ctx, plan.MethodCheques, day)
		if err != nil {
			t.Fatal(err)
		}

		due := mine(all, tv, sofa, card, held)
		if len(due) != 2 {
			t.Fatalf("ChequesDue = %+v", due)
		}

		var first models.Obligation
		for _, c := range due {
			if c.ExpenseID == tv {
				first = c
			}
		}

		if first.OwnerID != ana.ID || first.Merchant != "Tehnomanija" || first.Currency != "RSD" || first.Method != plan.MethodCheques ||
			first.N != 1 || first.Count != 3 || !first.DueOn.Equal(day) || first.Amount != 500000 || first.Fee != 1000 {
			t.Fatalf("cheque %+v", first)
		}

		// Ana wants them: told once.
		owner, added, err := inbox.AddChequeDue(ctx, first)
		if err != nil || !added || owner != ana.ID {
			t.Fatalf("AddChequeDue = %v, %v, %v", owner, added, err)
		}

		if _, added, err := inbox.AddChequeDue(ctx, first); err != nil || added {
			t.Fatalf("again = %v, %v", added, err)
		}

		// Ivan doesn't: not told, and not told later either.
		for _, c := range due {
			if c.ExpenseID != sofa {
				continue
			}

			if _, added, err := inbox.AddChequeDue(ctx, c); err != nil || added {
				t.Fatalf("Ivan's = %v, %v", added, err)
			}
		}

		if all, err := inbox.ChequesDue(ctx, plan.MethodCheques, day); err != nil || len(mine(all, tv, sofa, card, held)) != 0 {
			t.Fatalf("after reminding = %+v, %v", mine(all, tv, sofa), err)
		}

		if list, err := inbox.List(ctx, ivan.ID, 10); err != nil || len(list) != 0 {
			t.Fatalf("Ivan's inbox = %+v, %v", list, err)
		}

		list, err := inbox.List(ctx, ana.ID, 10)
		if err != nil || len(list) != 1 {
			t.Fatalf("Ana's inbox = %+v, %v", list, err)
		}

		n := list[0]
		in := n.Installment
		if n.Kind != models.NotifyChequeDue || n.Expense.ID != tv || n.Expense.Merchant != "Tehnomanija" ||
			in.N != 1 || in.Count != 3 || !in.DueOn.Equal(day) || in.Amount != 500000 || in.Fee != 1000 {
			t.Fatalf("notification %+v", n)
		}

		// A day without cheques.
		if all, err := inbox.ChequesDue(ctx, plan.MethodCheques, day.AddDate(0, 0, 1)); err != nil || len(all) != 0 {
			t.Fatalf("a day without cheques = %+v, %v", all, err)
		}

		// Setting the plan again keeps the reminder while the cheque's date
		// stays; moved to another day, it is reminded of again.
		dates := []time.Time{day, day.AddDate(0, 1, 0), day.AddDate(0, 2, 0)}
		if err := repo.SetPlan(ctx, ana.ID, tv, models.Plan{Method: plan.MethodCheques, Fee: 3000, Installments: installments(dates...)}); err != nil {
			t.Fatal(err)
		}

		if all, _ := inbox.ChequesDue(ctx, plan.MethodCheques, day); len(mine(all, tv)) != 0 {
			t.Fatalf("reminded again after an unchanged plan: %+v", mine(all, tv))
		}

		dates[0] = day.AddDate(0, 0, 1)
		if err := repo.SetPlan(ctx, ana.ID, tv, models.Plan{Method: plan.MethodCheques, Fee: 3000, Installments: installments(dates...)}); err != nil {
			t.Fatal(err)
		}

		if all, _ := inbox.ChequesDue(ctx, plan.MethodCheques, dates[0]); len(mine(all, tv)) != 1 {
			t.Fatalf("moved cheque: %+v", mine(all, tv))
		}
	})
}
