package repositories_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/monthlyreports"
	"sitnis/pkg/repositories/notifications"
	"sitnis/pkg/repositories/sessions"
	"sitnis/pkg/repositories/users"
)

func TestMonthlyReportsAndInbox(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		reports := monthlyreports.New(tx)
		inbox := notifications.New(tx)
		ana := newUser(t, ctx, tx, "report-ana")
		ivan := newUser(t, ctx, tx, "report-ivan")
		nov := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

		if err := users.New(tx).SetReportScope(ctx, ivan.ID, models.ReportOwn); err != nil {
			t.Fatal(err)
		}

		if u, _ := users.New(tx).GetByID(ctx, ana.ID); u.ReportScope != models.ReportHousehold {
			t.Errorf("default scope %q", u.ReportScope)
		}

		mine := func(list []monthlyreports.Candidate) map[pgtype.UUID]monthlyreports.Candidate {
			out := map[pgtype.UUID]monthlyreports.Candidate{}
			for _, c := range list {
				if c.UserID == ana.ID || c.UserID == ivan.ID {
					out[c.UserID] = c
				}
			}

			return out
		}

		all, err := reports.Candidates(ctx, nov, pgtype.UUID{})
		if c := mine(all); err != nil || len(c) != 2 || c[ivan.ID].Scope != models.ReportOwn || c[ana.ID].HouseholdID != ana.ID {
			t.Fatalf("Candidates = %+v, %v", c, err)
		}

		// Off by default: the report is stored, with no inbox entry.
		if u, _ := users.New(tx).GetByID(ctx, ivan.ID); u.AppPrefs != (models.AppPrefs{}) {
			t.Errorf("default app prefs %+v", u.AppPrefs)
		}

		rep, n, err := reports.Create(ctx, models.MonthlyReport{
			UserID: ivan.ID, HouseholdID: ivan.ID, Month: nov.AddDate(0, -3, 0), Scope: models.ReportOwn, StorageKey: "reports/i/2026-08.pdf", Size: 123,
		})
		if err != nil || !rep.ID.Valid || n.ID.Valid {
			t.Fatalf("Create, notifications off = %+v, %+v, %v", rep, n, err)
		}

		if list, _ := inbox.List(ctx, ivan.ID, 10); len(list) != 0 {
			t.Fatalf("inbox with notifications off: %+v", list)
		}

		if err := users.New(tx).SetAppPrefs(ctx, ana.ID, models.AppPrefs{Reports: true, Expenses: true}); err != nil {
			t.Fatal(err)
		}

		rep, n, err = reports.Create(ctx, models.MonthlyReport{
			UserID: ana.ID, HouseholdID: ana.ID, Month: nov, Scope: models.ReportHousehold, StorageKey: "reports/a/2026-11.pdf", Size: 123,
		})
		if err != nil || !rep.ID.Valid || n.ReportID != rep.ID || n.Kind != models.NotifyMonthlyReport {
			t.Fatalf("Create = %+v, %+v, %v", rep, n, err)
		}

		if _, _, err := reports.Create(ctx, models.MonthlyReport{
			UserID: ana.ID, HouseholdID: ana.ID, Month: nov, Scope: models.ReportHousehold, StorageKey: "x.pdf", Size: 1,
		}); err == nil {
			t.Fatal("a second report for the month was stored")
		}

		if c, _ := reports.Candidates(ctx, nov, ana.ID); len(c) != 0 {
			t.Errorf("Ana is still a candidate: %+v", c)
		}

		if c, _ := reports.Candidates(ctx, nov, ivan.ID); len(c) != 1 {
			t.Errorf("Ivan candidates %+v", c)
		}

		// Pages, newest month first.
		for _, m := range []time.Time{time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)} {
			if _, _, err := reports.Create(ctx, models.MonthlyReport{
				UserID: ana.ID, HouseholdID: ana.ID, Month: m, Scope: models.ReportHousehold, StorageKey: "k-" + m.Format("01") + ".pdf", Size: 1,
			}); err != nil {
				t.Fatal(err)
			}
		}

		page, total, err := reports.List(ctx, ana.ID, 2, 0)
		if err != nil || total != 3 || len(page) != 2 || !page[0].Month.Equal(nov) || page[1].Month.Month() != time.October {
			t.Fatalf("first page = %+v, %d, %v", page, total, err)
		}

		if page, total, _ := reports.List(ctx, ana.ID, 2, 2); total != 3 || len(page) != 1 || page[0].Month.Month() != time.September {
			t.Errorf("second page = %+v, %d", page, total)
		}

		if page, total, _ := reports.List(ctx, ana.ID, 2, 5); total != 3 || len(page) != 0 {
			t.Errorf("past the end = %+v, %d", page, total)
		}

		if got, err := reports.Get(ctx, ana.ID, rep.ID); err != nil || !got.Month.Equal(nov) || got.Size != 123 {
			t.Errorf("Get = %+v, %v", got, err)
		}

		if _, err := reports.Get(ctx, ivan.ID, rep.ID); err == nil {
			t.Error("Ivan got Ana's report")
		}

		// The inbox.
		list, err := inbox.List(ctx, ana.ID, 10)
		list = slices.DeleteFunc(list, func(x models.Notification) bool { return x.ReportID != rep.ID })
		if err != nil || len(list) != 1 || list[0].ReportID != rep.ID || !list[0].ReportMonth.Equal(nov) || !list[0].ReadAt.IsZero() ||
			list[0].ReportScope != models.ReportHousehold {
			t.Fatalf("List = %+v, %v", list, err)
		}

		if c, _ := inbox.Unread(ctx, ana.ID); c != 3 {
			t.Errorf("unread %d, want 3", c)
		}

		if err := inbox.MarkRead(ctx, ivan.ID, n.ID); err == nil {
			t.Error("Ivan marked Ana's notification read")
		}

		if err := inbox.MarkRead(ctx, ana.ID, n.ID); err != nil {
			t.Fatal(err)
		}

		if c, _ := inbox.Unread(ctx, ana.ID); c != 2 {
			t.Errorf("unread %d after reading one, want 2", c)
		}

		// Dismissing keeps the report; Ivan can't dismiss Ana's.
		if err := inbox.Delete(ctx, ivan.ID, n.ID); err == nil {
			t.Error("Ivan dismissed Ana's notification")
		}

		if err := inbox.Delete(ctx, ana.ID, n.ID); err != nil {
			t.Fatal(err)
		}

		if list, _ := inbox.List(ctx, ana.ID, 10); slices.ContainsFunc(list, func(x models.Notification) bool { return x.ID == n.ID }) {
			t.Errorf("dismissed notification still listed: %+v", list)
		}

		if _, err := reports.Get(ctx, ana.ID, rep.ID); err != nil {
			t.Errorf("dismissing removed the report: %v", err)
		}

		// Removing the month's report takes its notification along.
		keys, err := reports.Remove(ctx, nov, ana.ID)
		if err != nil || len(keys) != 1 || keys[0] != "reports/a/2026-11.pdf" {
			t.Fatalf("Remove = %v, %v", keys, err)
		}

		if keys, _ := reports.Remove(ctx, nov, ana.ID); len(keys) != 0 {
			t.Errorf("removed again: %v", keys)
		}
	})
}

func TestPushSubscriptions(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := notifications.New(tx)
		ana := newUser(t, ctx, tx, "push-ana")
		ivan := newUser(t, ctx, tx, "push-ivan")

		session := func(u models.User) pgtype.UUID {
			a, b := models.NewID(), models.NewID()
			s := models.Session{
				ID: models.NewID(), UserID: u.ID, TokenHash: append(a.Bytes[:], b.Bytes[:]...), DeviceID: models.NewID(),
				ExpiresAt: time.Now().Add(time.Hour), Verified: true,
			}
			if err := sessions.New(tx).Insert(ctx, s); err != nil {
				t.Fatal(err)
			}

			return s.ID
		}

		phone, laptop := session(ana), session(ivan)
		sub := models.PushSubscription{UserID: ana.ID, SessionID: phone, Endpoint: "https://fcm.googleapis.com/fcm/send/1", P256DH: "k", Auth: "a"}
		if err := repo.PutSubscription(ctx, sub); err != nil {
			t.Fatal(err)
		}

		if ok, _ := repo.SessionSubscribed(ctx, ana.ID, phone); !ok {
			t.Error("not subscribed")
		}

		// The same browser signed in as Ivan: the subscription moves.
		sub.UserID, sub.SessionID, sub.Auth = ivan.ID, laptop, "b"
		if err := repo.PutSubscription(ctx, sub); err != nil {
			t.Fatal(err)
		}

		if subs, _ := repo.Subscriptions(ctx, ana.ID); len(subs) != 0 {
			t.Errorf("Ana still has %+v", subs)
		}

		subs, err := repo.Subscriptions(ctx, ivan.ID)
		if err != nil || len(subs) != 1 || subs[0].Auth != "b" {
			t.Fatalf("Ivan's = %+v, %v", subs, err)
		}

		// Signing out of the session ends it.
		if err := sessions.New(tx).Delete(ctx, ivan.ID, laptop); err != nil {
			t.Fatal(err)
		}

		if subs, _ := repo.Subscriptions(ctx, ivan.ID); len(subs) != 0 {
			t.Errorf("left after signing out: %+v", subs)
		}
	})
}

func TestSecondaryCurrency(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := users.New(tx)
		u := newUser(t, ctx, tx, "secondary")

		if err := repo.SetSecondaryCurrency(ctx, u.ID, "EUR"); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.Currency != "RSD" || got.SecondaryCurrency != "EUR" {
			t.Fatalf("after setting: %q, %q", got.Currency, got.SecondaryCurrency)
		}

		// The display currency becomes the secondary one: that is cleared.
		if err := repo.SetCurrency(ctx, u.ID, "EUR"); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.Currency != "EUR" || got.SecondaryCurrency != "" {
			t.Fatalf("after switching the display currency: %q, %q", got.Currency, got.SecondaryCurrency)
		}

		if err := repo.SetSecondaryCurrency(ctx, u.ID, "RSD"); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetSecondaryCurrency(ctx, u.ID, ""); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.SecondaryCurrency != "" {
			t.Fatalf("not cleared: %q", got.SecondaryCurrency)
		}
	})

	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u := newUser(t, ctx, tx, "secondary-same")

		// The database refuses it even without the service's check.
		if err := users.New(tx).SetSecondaryCurrency(ctx, u.ID, "RSD"); err == nil {
			t.Fatal("secondary currency equal to the display currency was stored")
		}
	})
}

// An expense_assigned names its expense and actor, and goes with the
// expense.
func TestExpenseAssignedInbox(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		inbox := notifications.New(tx)
		ana, ivan := newUser(t, ctx, tx, "assigned-ana"), newUser(t, ctx, tx, "assigned-ivan")
		e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 125000, Currency: "RSD", Merchant: "Maxi"}
		if err := expenses.New(tx).Insert(ctx, sc(ana), e); err != nil {
			t.Fatal(err)
		}

		// Off by default: nothing is added.
		if _, added, err := inbox.AddExpenseAssigned(ctx, ana.ID, e.ID, ivan.ID); err != nil || added {
			t.Fatalf("AddExpenseAssigned, off = %v, %v", added, err)
		}

		if err := users.New(tx).SetAppPrefs(ctx, ana.ID, models.AppPrefs{Expenses: true}); err != nil {
			t.Fatal(err)
		}

		name, added, err := inbox.AddExpenseAssigned(ctx, ana.ID, e.ID, ivan.ID)
		if err != nil || !added || name != ivan.DisplayName {
			t.Fatalf("AddExpenseAssigned = %q, %v, %v", name, added, err)
		}

		list, err := inbox.List(ctx, ana.ID, 10)
		if err != nil || len(list) != 1 {
			t.Fatalf("List = %+v, %v", list, err)
		}

		n := list[0]
		if n.Kind != models.NotifyExpenseAssigned || n.Expense.ID != e.ID || n.Expense.Merchant != "Maxi" ||
			n.Expense.Total != 125000 || n.Expense.Currency != "RSD" || n.ActorID != ivan.ID || n.ActorName != ivan.DisplayName || n.ReportID.Valid {
			t.Fatalf("notification %+v", n)
		}

		if err := expenses.New(tx).Delete(ctx, ana.ID, e.ID); err != nil {
			t.Fatal(err)
		}

		if list, _ := inbox.List(ctx, ana.ID, 10); len(list) != 0 {
			t.Fatalf("after deleting the expense: %+v", list)
		}
	})
}

func TestAnnounceRelease(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		if _, err := tx.Exec(ctx, `DELETE FROM app_state`); err != nil {
			t.Fatal(err)
		}

		inbox := notifications.New(tx)
		ana := newUser(t, ctx, tx, "release-ana")
		newer := func(v string) func(string) bool {
			return func(announced string) bool { return announced != v }
		}

		// The first start records its version and tells nobody.
		if users, err := inbox.AnnounceRelease(ctx, "1.0.0", newer("1.0.0")); err != nil || len(users) != 0 {
			t.Fatalf("first start: %v %v", users, err)
		}

		users, err := inbox.AnnounceRelease(ctx, "1.1.0", newer("1.1.0"))
		if err != nil || !slices.Contains(users, ana.ID) {
			t.Fatalf("update: %v %v", users, err)
		}

		list, err := inbox.List(ctx, ana.ID, 10)
		if err != nil || len(list) != 1 || list[0].Kind != models.NotifyAppUpdated || list[0].AppVersion != "1.1.0" {
			t.Fatalf("inbox %+v %v", list, err)
		}

		// The same release again tells nobody.
		if users, err := inbox.AnnounceRelease(ctx, "1.1.0", newer("1.1.0")); err != nil || len(users) != 0 {
			t.Fatalf("again: %v %v", users, err)
		}

		var v string
		if err := tx.QueryRow(ctx, `SELECT announced_version FROM app_state`).Scan(&v); err != nil || v != "1.1.0" {
			t.Fatalf("announced %q %v", v, err)
		}
	})
}
