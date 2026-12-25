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
	"sitnis/pkg/repositories/dataexports"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/notifications"
)

// claimMine makes the user's pending export the oldest, so Claim takes it
// before any other in the shared database.
func claimMine(t *testing.T, ctx context.Context, tx pgx.Tx, id pgtype.UUID) {
	t.Helper()

	if _, err := tx.Exec(ctx, `UPDATE data_exports SET requested_at = '2000-01-01' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func TestDataExports(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := dataexports.New(tx)
		ana := newUser(t, ctx, tx, "export-ana")

		e, created, err := repo.Request(ctx, ana.ID, models.DataExportInterval)
		if err != nil || !created || e.Status != models.DataExportPending || e.UserID != ana.ID || e.RequestedAt.IsZero() {
			t.Fatalf("Request = %+v, %v, %v", e, created, err)
		}

		// Asking again while it is pending returns it.
		again, created, err := repo.Request(ctx, ana.ID, models.DataExportInterval)
		if err != nil || created || again.ID != e.ID {
			t.Fatalf("second Request = %+v, %v, %v", again, created, err)
		}

		claimMine(t, ctx, tx, e.ID)

		var built models.DataExport
		got, found, err := repo.Claim(ctx, models.DataExportTTL, func(_ context.Context, c models.DataExport) (dataexports.Built, error) {
			built = c
			return dataexports.Built{StorageKey: "exports/ana/1.zip", Size: 42}, nil
		})
		if err != nil || !found || built.ID != e.ID || got.Status != models.DataExportReady || got.StorageKey != "exports/ana/1.zip" ||
			got.Size != 42 || got.ReadyAt.IsZero() || !got.ExpiresAt.Equal(got.ReadyAt.Add(models.DataExportTTL)) {
			t.Fatalf("Claim = %+v, %v, %v (built %+v)", got, found, err, built)
		}

		// Within the interval of a ready one: too soon.
		if _, err := tx.Exec(ctx, `UPDATE data_exports SET requested_at = now() WHERE id = $1`, e.ID); err != nil {
			t.Fatal(err)
		}

		if _, _, err := repo.Request(ctx, ana.ID, models.DataExportInterval); !errors.Is(err, dataexports.ErrTooSoon) {
			t.Fatalf("Request within the interval: %v", err)
		}

		// After it, a new one.
		if _, err := tx.Exec(ctx, `UPDATE data_exports SET requested_at = now() - interval '25 hours' WHERE id = $1`, e.ID); err != nil {
			t.Fatal(err)
		}

		second, created, err := repo.Request(ctx, ana.ID, models.DataExportInterval)
		if err != nil || !created || second.ID == e.ID {
			t.Fatalf("Request after the interval = %+v, %v, %v", second, created, err)
		}

		claimMine(t, ctx, tx, second.ID)

		got, found, err = repo.Claim(ctx, models.DataExportTTL, func(context.Context, models.DataExport) (dataexports.Built, error) {
			return dataexports.Built{}, errors.New("disk full")
		})
		if err != nil || !found || got.ID != second.ID || got.Status != models.DataExportFailed || got.Error != "disk full" {
			t.Fatalf("failed Claim = %+v, %v, %v", got, found, err)
		}

		if _, err := tx.Exec(ctx, `UPDATE data_exports SET requested_at = now() WHERE id = $1`, second.ID); err != nil {
			t.Fatal(err)
		}

		// A failed one doesn't count against the interval.
		third, created, err := repo.Request(ctx, ana.ID, models.DataExportInterval)
		if err != nil || !created {
			t.Fatalf("Request after a failure = %+v, %v, %v", third, created, err)
		}

		list, err := repo.List(ctx, ana.ID)
		if err != nil || len(list) != 3 || list[0].ID != third.ID || list[2].ID != e.ID {
			t.Fatalf("List = %+v, %v", list, err)
		}

		if g, err := repo.Get(ctx, ana.ID, e.ID); err != nil || g.Status != models.DataExportReady {
			t.Fatalf("Get = %+v, %v", g, err)
		}

		ivan := newUser(t, ctx, tx, "export-ivan")
		if _, err := repo.Get(ctx, ivan.ID, e.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Get by another user: %v", err)
		}

		// The inbox names the export; it goes with it.
		inbox := notifications.New(tx)
		if err := inbox.AddDataExport(ctx, ana.ID, e.ID); err != nil {
			t.Fatal(err)
		}

		if n, err := inbox.List(ctx, ana.ID, 10); err != nil || len(n) != 1 || n[0].Kind != models.NotifyDataExport || n[0].ExportID != e.ID {
			t.Fatalf("inbox = %+v, %v", n, err)
		}

		// Expired: purged with its notification, its key returned.
		if _, err := tx.Exec(ctx, `UPDATE data_exports SET expires_at = now() - interval '1 second' WHERE id = $1`, e.ID); err != nil {
			t.Fatal(err)
		}

		keys, err := repo.Purge(ctx, models.DataExportTTL)
		if err != nil || !slices.Contains(keys, "exports/ana/1.zip") {
			t.Fatalf("Purge = %v, %v", keys, err)
		}

		if _, err := repo.Get(ctx, ana.ID, e.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("expired export still there: %v", err)
		}

		if n, _ := inbox.List(ctx, ana.ID, 10); len(n) != 0 {
			t.Fatalf("its notification stayed: %+v", n)
		}

		// The failed one is kept a while for the record.
		if _, err := repo.Get(ctx, ana.ID, second.ID); err != nil {
			t.Fatalf("recent failed export purged: %v", err)
		}
	})
}

// The data an export holds: the user's own expenses and those they added
// for others, never another member's own; no secrets.
func TestDataExportData(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		ana, ivan := newUser(t, ctx, tx, "exportdata-ana"), newUser(t, ctx, tx, "exportdata-ivan")

		// Ivan joins Ana's household.
		if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $2 WHERE user_id = $1`, ivan.ID, ana.ID); err != nil {
			t.Fatal(err)
		}

		var groupID, catID pgtype.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM category_groups WHERE household_id = $1`, ana.ID).Scan(&groupID); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO categories (household_id, name, group_id) VALUES ($1, 'Mleko', $2) RETURNING id`,
			ana.ID, groupID).Scan(&catID); err != nil {
			t.Fatal(err)
		}

		repo := expenses.New(tx)
		own := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 125050, Currency: "RSD", Merchant: "Maxi"}
		if err := repo.Insert(ctx, sc(ana), own); err != nil {
			t.Fatal(err)
		}

		// Ana added one for Ivan; Ivan has one of his own.
		forIvan, ivans := models.NewID(), models.NewID()
		for _, e := range []struct {
			id      pgtype.UUID
			addedBy pgtype.UUID
		}{{forIvan, ana.ID}, {ivans, ivan.ID}} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO expenses (id, owner_id, added_by, household_id, issued_at, total, merchant)
				VALUES ($1, $2, $3, $4, now(), 500, 'Idea')`, e.id, ivan.ID, e.addedBy, ana.ID); err != nil {
				t.Fatal(err)
			}
		}

		// The one for Ivan is an advance receipt paid by card.
		if _, err := tx.Exec(ctx, `UPDATE expenses SET invoice_type = 4, payment_methods = '{card}' WHERE id = $1`, forIvan); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO expense_items (expense_id, owner_id, household_id, category_id, name, quantity, total, gtin)
			VALUES ($1, $2, $3, $4, 'Mleko 1l', 1.5, 22000, '08600000000001')`, own.ID, ana.ID, ana.ID, catID); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetPlan(ctx, ana.ID, own.ID, models.Plan{Method: "deferred", Fee: 100,
			Installments: []models.Installment{{DueOn: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)}}}); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO auth (user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads, totp_key, totp_algorithm)
			VALUES ($1, '\x00112233445566778899aabbccddeeff', '\x00112233445566778899aabbccddeeff', 1, 8, 1, '\x0102', 'SHA1')`, ana.ID); err != nil {
			t.Fatal(err)
		}

		d, err := dataexports.New(tx).Data(ctx, ana.ID)
		if err != nil {
			t.Fatal(err)
		}

		if d.Profile.Email != ana.Email || !d.Profile.TwoFactor || d.Profile.HouseholdName == "" || d.Profile.JoinedAt.IsZero() {
			t.Fatalf("profile %+v", d.Profile)
		}

		roles := map[pgtype.UUID]string{}
		for _, e := range d.Expenses {
			roles[e.ID] = e.Role
		}

		if len(roles) != 2 || roles[own.ID] != dataexports.RoleOwner || roles[forIvan] != dataexports.RoleAddedFor {
			t.Fatalf("expenses %+v", d.Expenses)
		}

		if _, ok := roles[ivans]; ok {
			t.Fatal("another member's own expense was exported")
		}

		// Ana's bookmarks: on her own expense, and on Ivan's,
		// which comes in only for it. Ivan's bookmark isn't hers.
		if _, err := repo.SetBookmark(ctx, ana.ID, ana.ID, own.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.SetBookmark(ctx, ana.ID, ana.ID, ivans); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.SetBookmark(ctx, ana.ID, ivan.ID, forIvan); err != nil {
			t.Fatal(err)
		}

		marks, err := dataexports.New(tx).Data(ctx, ana.ID)
		if err != nil {
			t.Fatal(err)
		}

		for _, e := range marks.Expenses {
			switch e.ID {
			case own.ID:
				if e.Bookmark == nil || e.Role != dataexports.RoleOwner {
					t.Fatalf("own expense's bookmark %+v", e.Bookmark)
				}
			case ivans:
				if e.Bookmark == nil || e.Role != dataexports.RoleBookmarked || e.YourPart != 0 {
					t.Fatalf("bookmarked expense %+v", e)
				}
			case forIvan:
				if e.Bookmark != nil {
					t.Fatalf("Ivan's bookmark exported for Ana: %+v", e.Bookmark)
				}
			}
		}

		if len(marks.Expenses) != 3 {
			t.Fatalf("with bookmarks %d expenses", len(marks.Expenses))
		}

		if _, err := tx.Exec(ctx, `DELETE FROM expense_bookmarks WHERE expense_id = ANY($1)`, []pgtype.UUID{own.ID, ivans, forIvan}); err != nil {
			t.Fatal(err)
		}

		for _, e := range d.Expenses {
			if e.ID == forIvan && (e.OwnerName != ivan.DisplayName || e.AddedByName != ana.DisplayName ||
				e.InvoiceType.Int16 != 4 || !e.InvoiceType.Valid || !slices.Equal(e.PaymentMethods, []string{"card"})) {
				t.Fatalf("added_for expense %+v", e)
			}

			if e.ID == own.ID && (e.InvoiceType.Valid || e.PaymentMethods != nil) {
				t.Fatalf("manual expense's receipt fields %+v", e)
			}

			if e.ID == own.ID {
				if len(e.Items) != 1 || e.Items[0].Quantity != "1.500" || e.Items[0].CategoryID != catID || e.Items[0].GTIN != "08600000000001" {
					t.Fatalf("items %+v", e.Items)
				}

				if p := e.Plan; p == nil || p.Method != "deferred" || p.Fee != 100 || len(p.Installments) != 1 ||
					p.Installments[0].Amount != 125050 || p.Installments[0].DueOn.Format(time.DateOnly) != "2027-02-01" {
					t.Fatalf("plan %+v", e.Plan)
				}
			} else if e.Plan != nil {
				t.Fatalf("plan of %+v", e)
			}
		}

		if len(d.Categories) != 1 || d.Categories[0].Name != "Mleko" || len(d.Groups) != 1 || d.Groups[0].ID != groupID {
			t.Fatalf("categories %+v, groups %+v", d.Categories, d.Groups)
		}

		if _, err := dataexports.New(tx).Data(ctx, models.NewID()); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Data of no one: %v", err)
		}
	})
}
