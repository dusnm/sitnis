package repositories_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	adminrepo "sitnis/pkg/repositories/admin"
	authrepo "sitnis/pkg/repositories/auth"
	emailrepo "sitnis/pkg/repositories/email"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/repositories/sessions"
)

// TestAdminSeesNoHouseholdData checks the admin repository's promise:
// accounts and counts, never what a household keeps.
func TestAdminSeesNoHouseholdData(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u := newUser(t, ctx, tx, "admin-privacy")
		const merchant, item = "Tajni trgovac 7f3a", "Tajna stavka 9c1e"
		e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 98765432, Currency: "RSD", Merchant: merchant,
			Items: []models.Item{{Name: item, Quantity: 1000, Total: 98765432}}}
		if err := expenses.New(tx).Insert(ctx, sc(u), e); err != nil {
			t.Fatal(err)
		}

		repo := adminrepo.New(tx)
		now := time.Now()
		var out []any
		add := func(v any, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, v)
		}

		add(repo.Counts(ctx, now))
		add(repo.Users(ctx, "", now))
		add(repo.Households(ctx))
		add(repo.Invites(ctx))
		add(repo.Mail(ctx, adminrepo.MailQueued, now))
		add(repo.Mail(ctx, adminrepo.MailFailed, now))
		add(repo.PushServices(ctx))
		add(repo.JobFacts(ctx))

		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}

		for _, secret := range []string{merchant, item, "98765432", "987654.32"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("the admin repository shows %q", secret)
			}
		}

		hs, _ := repo.Households(ctx)
		i := slices.IndexFunc(hs, func(h adminrepo.Household) bool { return h.ID == u.ID })
		if i < 0 || hs[i].Expenses != 1 || !slices.Equal(hs[i].Members, []string{u.DisplayName}) {
			t.Fatalf("the household isn't counted: %+v", hs)
		}
	})
}

func TestAdminUsersAndSignOut(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u := newUser(t, ctx, tx, "admin-users")
		repo := adminrepo.New(tx)

		// Not an admin yet; the authenticator reads it with the household.
		hh, admin, err := households.New(tx).Membership(ctx, u.ID)
		if err != nil || hh != u.ID || admin {
			t.Fatalf("Membership = %v, %v, %v", hh, admin, err)
		}

		if _, err := repo.SetAdmin(ctx, strings.ToUpper(u.Email), true); err != nil {
			t.Fatal(err)
		}

		if _, admin, _ := households.New(tx).Membership(ctx, u.ID); !admin {
			t.Fatal("not an admin after SetAdmin")
		}

		admins, err := repo.Admins(ctx)
		if err != nil || !slices.ContainsFunc(admins, func(a adminrepo.Admin) bool { return a.Email == u.Email && !a.TOTP }) {
			t.Fatalf("Admins = %+v, %v", admins, err)
		}

		if _, err := repo.SetAdmin(ctx, "nobody-"+u.Email, true); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("SetAdmin of nobody: %v", err)
		}

		// Two sessions, one expired.
		ss := sessions.New(tx)
		for i, exp := range []time.Time{time.Now().Add(time.Hour), time.Now().Add(-time.Hour)} {
			h := make([]byte, 32)
			h[0], h[1] = byte(i+1), u.ID.Bytes[15]
			copy(h[2:], u.ID.Bytes[:])
			err := ss.Insert(ctx, models.Session{ID: models.NewID(), UserID: u.ID, TokenHash: h, UserAgent: "test",
				IP: netip.MustParseAddr("192.0.2.1"), ExpiresAt: exp, Verified: true, DeviceID: models.NewID()})
			if err != nil {
				t.Fatal(err)
			}
		}

		us, err := repo.Users(ctx, strings.ToUpper(u.Email[:20]), time.Now())
		if err != nil || len(us) != 1 {
			t.Fatalf("Users = %+v, %v", us, err)
		}

		got := us[0]
		if got.ID != u.ID || !got.Admin || got.Sessions != 1 || got.HouseholdMembers != 1 || got.SessionExpires.IsZero() {
			t.Fatalf("user = %+v", got)
		}

		n, err := repo.SignOut(ctx, u.ID)
		if err != nil || n != 2 {
			t.Fatalf("SignOut = %d, %v", n, err)
		}

		if list, _ := ss.List(ctx, u.ID); len(list) != 0 {
			t.Fatalf("sessions left: %+v", list)
		}

		if _, err := repo.SignOut(ctx, models.NewID()); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("SignOut of nobody: %v", err)
		}
	})
}

func TestAdminRetryMail(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u := newUser(t, ctx, tx, "admin-mail")
		mail := emailrepo.New(tx)
		tokens := authrepo.NewEmailTokens(tx)
		repo := adminrepo.New(tx)
		now := time.Now()

		token := func(expires time.Time) pgtype.UUID {
			h := make([]byte, 32)
			nid := models.NewID()
			copy(h, nid.Bytes[:])
			id, err := tokens.Issue(ctx, authrepo.EmailToken{UserID: u.ID, Purpose: models.TokenReset, Hash: h, Email: u.Email, ExpiresAt: expires})
			if err != nil {
				t.Fatal(err)
			}
			return id
		}

		insert := func(tok pgtype.UUID) pgtype.UUID {
			id, err := mail.Insert(ctx, emailrepo.Queued{UserID: u.ID, Kind: models.EmailReset, To: u.Email, Text: "t", HTML: "h", TokenID: tok})
			if err != nil {
				t.Fatal(err)
			}
			return id
		}

		plain := insert(pgtype.UUID{})
		queued := insert(pgtype.UUID{})
		// Issuing a reset token revokes the older ones, so make the dead
		// link's first.
		dead := insert(token(now.Add(-time.Minute)))
		for _, id := range []pgtype.UUID{plain, dead} {
			if err := mail.MarkFailed(ctx, id, 3, now, "550"); err != nil {
				t.Fatal(err)
			}
		}

		if got, _ := mail.Get(ctx, dead); got.Text != "" {
			t.Fatalf("a dead link's mail keeps its body: %+v", got)
		}

		failed, err := repo.Mail(ctx, adminrepo.MailFailed, now)
		if err != nil {
			t.Fatal(err)
		}

		retryable := map[pgtype.UUID]bool{}
		for _, m := range failed {
			retryable[m.ID] = m.Retryable
		}

		if !retryable[plain] || retryable[dead] {
			t.Fatalf("retryable = %v", retryable)
		}

		if n, err := repo.RetryMail(ctx, dead, now); err != nil || n != 0 {
			t.Fatalf("retrying a dead link = %d, %v", n, err)
		}

		if n, err := repo.RetryMail(ctx, queued, now); err != nil || n != 0 {
			t.Fatalf("retrying queued mail = %d, %v", n, err)
		}

		if n, err := repo.RetryMail(ctx, pgtype.UUID{}, now); err != nil || n < 1 {
			t.Fatalf("RetryMail(all) = %d, %v", n, err)
		}

		got, _ := mail.Get(ctx, plain)
		if !got.FailedAt.IsZero() || got.Attempts != 0 || got.LastError != "" || got.Text != "t" {
			t.Fatalf("after a retry: %+v", got)
		}
	})
}
