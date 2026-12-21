package repositories_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"math/rand/v2"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/models"
	"sitnis/pkg/plan"
	"sitnis/pkg/pricelists"
	"sitnis/pkg/productname"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/accounts"
	authrepo "sitnis/pkg/repositories/auth"
	"sitnis/pkg/repositories/categories"
	"sitnis/pkg/repositories/choices"
	"sitnis/pkg/repositories/companies"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/repositories/invites"
	"sitnis/pkg/repositories/pricedownloads"
	"sitnis/pkg/repositories/products"
	ratesrepo "sitnis/pkg/repositories/rates"
	"sitnis/pkg/repositories/sessions"
	"sitnis/pkg/repositories/settings"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/services/categorize"
	"sitnis/pkg/shops"
	"sitnis/pkg/taxonomy"
)

// withTx runs fn in a transaction that is always rolled back. It needs a
// provisioned database:
//
//	SITNIS_TEST_DATABASE_URL=postgres://sitnis:sitnis@localhost:5432/sitnis go test ./pkg/repositories
func withTx(t *testing.T, fn func(ctx context.Context, tx pgx.Tx)) {
	t.Helper()

	url := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	fn(ctx, tx)
}

// newUser inserts a user whose email is unique per run: name + a fresh ID,
// so tests do not depend on the database being empty.
// newUser inserts a user in a personal household whose ID is the user's
// own, so tests can pass a user's ID where a household is scoped (see
// sc); the household starts without categories.
func newUser(t *testing.T, ctx context.Context, tx pgx.Tx, name string) models.User {
	t.Helper()

	u := models.User{ID: models.NewID(), DisplayName: "Ana"}
	u.Email = name + "-" + u.ID.String() + "@example.com"
	if err := users.New(tx).Insert(ctx, u); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO households (id, name) VALUES ($1, $2)`, u.ID, "Test "+name); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO household_members (user_id, household_id) VALUES ($1, $1)`, u.ID); err != nil {
		t.Fatal(err)
	}

	// Every household has Ostalo, the group categories go in by default.
	if _, err := tx.Exec(ctx, `INSERT INTO category_groups (household_id, name, code) VALUES ($1, 'Ostalo', 13)`, u.ID); err != nil {
		t.Fatal(err)
	}

	return u
}

// sc is a newUser's scope: the user in their own household.
func sc(u models.User) models.Scope {
	return models.Scope{UserID: u.ID, HouseholdID: u.ID}
}

func TestUsers(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := users.New(tx)
		u := newUser(t, ctx, tx, "Ana")

		got, err := repo.GetByEmail(ctx, strings.ToUpper(u.Email))
		if err != nil || got.ID != u.ID || got.Email != u.Email || got.PhotoKey != "" {
			t.Fatalf("GetByEmail = %+v, %v", got, err)
		}

		if err := repo.Insert(ctx, models.User{ID: models.NewID(), Email: strings.ToLower(u.Email), DisplayName: "x"}); !errors.Is(err, users.ErrEmailTaken) {
			t.Fatalf("duplicate email: %v", err)
		}
	})

	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := users.New(tx)
		u := newUser(t, ctx, tx, "b")

		if old, err := repo.SetPhotoKey(ctx, u.ID, "users/b/photo.jpg"); err != nil || old != "" {
			t.Fatalf("SetPhotoKey = %q, %v", old, err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.PhotoKey != "users/b/photo.jpg" {
			t.Fatalf("photo key %q", got.PhotoKey)
		}

		if old, err := repo.SetPhotoKey(ctx, u.ID, ""); err != nil || old != "users/b/photo.jpg" {
			t.Fatalf("clearing: previous %q, %v", old, err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.PhotoKey != "" {
			t.Fatal("photo not cleared")
		}

		if _, err := repo.GetByID(ctx, models.NewID()); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown user: %v", err)
		}
	})
}

func TestAuth(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := authrepo.New(tx)
		u := newUser(t, ctx, tx, "c")

		a := models.Auth{UserID: u.ID, PasswordHash: make([]byte, 32), PasswordSalt: make([]byte, 16), Argon2: models.DefaultArgon2Params}
		if err := repo.Insert(ctx, a); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, u.ID)
		if err != nil || got.TOTPEnabled() || got.TOTPAlgorithm != "" || got.TOTPLastStep != nil || got.Argon2 != models.DefaultArgon2Params {
			t.Fatalf("Get = %+v, %v", got, err)
		}

		if err := repo.SetTOTP(ctx, u.ID, []byte{1, 2, 3}, "SHA256"); err != nil {
			t.Fatal(err)
		}

		// Replay protection: a step is used once, earlier steps never.
		for _, c := range []struct {
			step int64
			ok   bool
		}{{100, true}, {100, false}, {99, false}, {101, true}} {
			ok, err := repo.UseTOTPStep(ctx, u.ID, c.step)
			if err != nil || ok != c.ok {
				t.Fatalf("UseTOTPStep(%d) = %v, %v; want %v", c.step, ok, err, c.ok)
			}
		}

		got, _ = repo.Get(ctx, u.ID)
		if !got.TOTPEnabled() || got.TOTPAlgorithm != "SHA256" || got.TOTPLastStep == nil || *got.TOTPLastStep != 101 {
			t.Fatalf("after TOTP: %+v", got)
		}

		// Setting TOTP again forgets the last step; nil turns it off.
		if err := repo.SetTOTP(ctx, u.ID, nil, ""); err != nil {
			t.Fatal(err)
		}

		got, _ = repo.Get(ctx, u.ID)
		if got.TOTPEnabled() || got.TOTPAlgorithm != "" || got.TOTPLastStep != nil {
			t.Fatalf("after disable: %+v", got)
		}

		if err := repo.SetPassword(ctx, u.ID, make([]byte, 32), make([]byte, 16), models.Argon2Params{Time: 3, Memory: 1024, Threads: 2}); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, u.ID); got.Argon2.Time != 3 || got.Argon2.Threads != 2 {
			t.Fatalf("parameters not updated: %+v", got.Argon2)
		}
	})
}

func TestSessions(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := sessions.New(tx)
		u := newUser(t, ctx, tx, "d")
		hash := func(b byte) []byte { h := make([]byte, 32); h[0] = b; return h }

		s := models.Session{
			ID: models.NewID(), UserID: u.ID, TokenHash: hash(1),
			UserAgent: "Sitnis/1.2.0 (Android 16; Pixel 8)", IP: netip.MustParseAddr("192.0.2.10"),
			ExpiresAt: time.Now().Add(time.Hour), Verified: true, DeviceID: models.NewID(),
		}
		if err := repo.Insert(ctx, s); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, s.ID)
		if err != nil || got.IP != s.IP || got.UserAgent != s.UserAgent || string(got.TokenHash) != string(hash(1)) {
			t.Fatalf("Get = %+v, %v", got, err)
		}

		// Rotation is compare-and-swap on the current hash.
		newExp := time.Now().Add(48 * time.Hour)
		if ok, err := repo.Rotate(ctx, s.ID, hash(1), hash(2), newExp, netip.MustParseAddr("2001:db8::1")); err != nil || !ok {
			t.Fatalf("Rotate = %v, %v", ok, err)
		}

		if ok, _ := repo.Rotate(ctx, s.ID, hash(1), hash(3), newExp, netip.Addr{}); ok {
			t.Fatal("rotated with an old hash")
		}

		got, _ = repo.Get(ctx, s.ID)
		if string(got.TokenHash) != string(hash(2)) || got.IP.String() != "2001:db8::1" || got.ExpiresAt.Sub(newExp).Abs() > time.Millisecond {
			t.Fatalf("after rotate: %+v", got)
		}

		// A session without an IP.
		other := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(9), UserAgent: "", ExpiresAt: time.Now().Add(time.Hour), Verified: true}
		if err := repo.Insert(ctx, other); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, other.ID); got.IP.IsValid() {
			t.Fatalf("IP should be unknown, got %v", got.IP)
		}

		// Expired sessions cannot be rotated and are not listed.
		expired := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(7), UserAgent: "old", ExpiresAt: time.Now().Add(-time.Minute), Verified: true}
		if err := repo.Insert(ctx, expired); err != nil {
			t.Fatal(err)
		}

		if ok, _ := repo.Rotate(ctx, expired.ID, hash(7), hash(8), newExp, netip.Addr{}); ok {
			t.Fatal("rotated an expired session")
		}

		list, err := repo.List(ctx, u.ID)
		if err != nil || len(list) != 2 {
			t.Fatalf("List = %d sessions, %v", len(list), err)
		}

		if n, err := repo.DeleteOthers(ctx, u.ID, s.ID); err != nil || n != 2 {
			t.Fatalf("DeleteOthers = %d, %v", n, err)
		}

		if _, err := repo.Get(ctx, other.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("other session still there: %v", err)
		}

		// A user can only delete their own sessions.
		stranger := newUser(t, ctx, tx, "e")
		if err := repo.Delete(ctx, stranger.ID, s.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("deleted someone else's session: %v", err)
		}

		if err := repo.Delete(ctx, u.ID, s.ID); err != nil {
			t.Fatal(err)
		}
	})
}

// An unverified session (login waiting for TOTP) is verified once, cannot
// be rotated before that, and is not listed.
func TestSessionVerify(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := sessions.New(tx)
		u := newUser(t, ctx, tx, "v")
		hash := func(b byte) []byte { h := make([]byte, 32); h[0] = b; return h }

		p := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(1), UserAgent: "x", ExpiresAt: time.Now().Add(5 * time.Minute)}
		if err := repo.Insert(ctx, p); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, p.ID); got.Verified {
			t.Fatal("inserted as verified")
		}

		if ok, _ := repo.Rotate(ctx, p.ID, hash(1), hash(2), time.Now().Add(time.Hour), netip.Addr{}); ok {
			t.Fatal("rotated an unverified session")
		}

		if list, _ := repo.List(ctx, u.ID); len(list) != 0 {
			t.Fatalf("unverified session listed: %d", len(list))
		}

		if ok, _ := repo.Verify(ctx, p.ID, hash(9), hash(2), time.Now().Add(time.Hour), netip.Addr{}); ok {
			t.Fatal("verified with a wrong hash")
		}

		exp := time.Now().Add(30 * 24 * time.Hour)
		if ok, err := repo.Verify(ctx, p.ID, hash(1), hash(2), exp, netip.MustParseAddr("192.0.2.5")); err != nil || !ok {
			t.Fatalf("Verify = %v, %v", ok, err)
		}

		got, _ := repo.Get(ctx, p.ID)
		if !got.Verified || string(got.TokenHash) != string(hash(2)) || got.IP.String() != "192.0.2.5" || got.ExpiresAt.Sub(exp).Abs() > time.Millisecond {
			t.Fatalf("after Verify: %+v", got)
		}

		if ok, _ := repo.Verify(ctx, p.ID, hash(2), hash(3), exp, netip.Addr{}); ok {
			t.Fatal("verified twice")
		}

		if list, _ := repo.List(ctx, u.ID); len(list) != 1 {
			t.Fatalf("verified session not listed: %d", len(list))
		}

		// An expired unverified session cannot be verified.
		late := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(5), UserAgent: "x", ExpiresAt: time.Now().Add(-time.Second)}
		if err := repo.Insert(ctx, late); err != nil {
			t.Fatal(err)
		}

		if ok, _ := repo.Verify(ctx, late.ID, hash(5), hash(6), exp, netip.Addr{}); ok {
			t.Fatal("verified an expired session")
		}
	})
}

// Upsert (development seeds) creates an account with a fixed ID, then
// resets it: new credentials, TOTP replay state cleared, categories kept.
func TestAccountUpsert(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := accounts.New(tx)
		u := models.User{ID: models.NewID(), DisplayName: "Seed"}
		u.Email = "seed-" + u.ID.String() + "@example.com"
		a := models.Auth{UserID: u.ID, PasswordHash: make([]byte, 32), PasswordSalt: make([]byte, 16), Argon2: models.DefaultArgon2Params,
			TOTPKey: []byte{1, 2, 3}, TOTPAlgorithm: "SHA256"}

		if err := repo.Upsert(ctx, u, a); err != nil {
			t.Fatal(err)
		}

		creds := authrepo.New(tx)
		if ok, _ := creds.UseTOTPStep(ctx, u.ID, 100); !ok {
			t.Fatal("UseTOTPStep")
		}

		// Reset: new name and password, TOTP off.
		u.DisplayName = "Seed 2"
		a.PasswordHash[0], a.TOTPKey, a.TOTPAlgorithm = 9, nil, ""
		if err := repo.Upsert(ctx, u, a); err != nil {
			t.Fatal(err)
		}

		got, _ := users.New(tx).GetByID(ctx, u.ID)
		gotAuth, _ := creds.Get(ctx, u.ID)
		if got.DisplayName != "Seed 2" || gotAuth.PasswordHash[0] != 9 || gotAuth.TOTPEnabled() || gotAuth.TOTPLastStep != nil {
			t.Fatalf("after reset: %+v %+v", got, gotAuth)
		}

		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM categories c JOIN household_members m ON m.household_id = c.household_id WHERE m.user_id = $1`, u.ID).Scan(&n); err != nil || n != len(categories.Defaults) {
			t.Fatalf("%d categories after two upserts, %v", n, err)
		}

		// Another user's email is refused.
		other := newUser(t, ctx, tx, "other")
		u.Email = other.Email
		if err := repo.Upsert(ctx, u, a); !errors.Is(err, users.ErrEmailTaken) {
			t.Fatalf("taken email: %v", err)
		}
	})
}

// Receipt expenses without items are pending; applying a receipt fills in
// the seller and replaces the items in one go.
func TestReceiptJobs(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u := newUser(t, ctx, tx, "rcpt")
		receipt, manual := models.NewID(), models.NewID()
		link := "https://suf.purs.gov.rs/v/?vl=TEST"

		if _, err := tx.Exec(ctx, `INSERT INTO expenses (id, owner_id, household_id, invoice_number, issued_at, total, merchant, url) VALUES ($1, $2, $2, 'INV-1', now(), 45000, 'Pending…', $3)`, receipt, u.ID, link); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO expenses (id, owner_id, household_id, issued_at, total, merchant) VALUES ($1, $2, $2, now(), 100, 'Pijaca')`, manual, u.ID); err != nil {
			t.Fatal(err)
		}

		pending, err := repo.PendingReceipts(ctx, 10000)
		if err != nil || !slices.ContainsFunc(pending, func(r models.ReceiptRef) bool { return r.ExpenseID == receipt && r.HouseholdID == u.ID }) ||
			slices.ContainsFunc(pending, func(r models.ReceiptRef) bool { return r.ExpenseID == manual }) {
			t.Fatalf("PendingReceipts = %v, %v", pending, err)
		}

		if st, err := repo.ReceiptState(ctx, u.ID, receipt); err != nil || st.Link != link || st.Fetched || st.Journal != nil {
			t.Fatalf("ReceiptState = %+v, %v", st, err)
		}

		if st, err := repo.ReceiptState(ctx, u.ID, manual); err != nil || st.Link != "" {
			t.Fatalf("manual ReceiptState = %+v, %v", st, err)
		}

		stranger := newUser(t, ctx, tx, "rcpt-other")
		if _, err := repo.ReceiptState(ctx, stranger.ID, receipt); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("another user's receipt: %v", err)
		}

		rc := models.Receipt{TaxID: "100000001", Merchant: "PRODAVNICA D.O.O.", Location: "Centar", Journal: "=== ФИСКАЛНИ РАЧУН ===\nХлеб", Items: []models.Item{
			{Name: " Hleb KOM", Quantity: 1000, Total: 8999},
			{Name: "Banane KG", Quantity: 1234, Total: 23323},
		}}
		for range 2 { // applying twice replaces, never duplicates
			if err := repo.ApplyReceipt(ctx, u.ID, receipt, rc); err != nil {
				t.Fatal(err)
			}
		}

		var merchant, taxID string
		var items int
		if err := tx.QueryRow(ctx, `SELECT merchant, tax_id, (SELECT count(*) FROM expense_items WHERE expense_id = $1) FROM expenses WHERE id = $1`, receipt).
			Scan(&merchant, &taxID, &items); err != nil || merchant != "PRODAVNICA D.O.O." || taxID != "100000001" || items != 2 {
			t.Fatalf("after apply: %q %q %d items, %v", merchant, taxID, items, err)
		}

		var name string
		var qty models.Quantity
		if err := tx.QueryRow(ctx, `SELECT name, quantity FROM expense_items WHERE expense_id = $1 AND total = 23323`, receipt).Scan(&name, &qty); err != nil || name != "Banane KG" || qty != 1234 {
			t.Fatalf("item %q %d, %v", name, qty, err)
		}

		if st, _ := repo.ReceiptState(ctx, u.ID, receipt); !st.Fetched || st.Journal == nil || *st.Journal != rc.Journal {
			t.Fatal("not marked fetched")
		}

		if pending, _ := repo.PendingReceipts(ctx, 10000); slices.ContainsFunc(pending, func(r models.ReceiptRef) bool { return r.ExpenseID == receipt }) {
			t.Fatal("still pending after apply")
		}

		if err := repo.ApplyReceipt(ctx, stranger.ID, receipt, rc); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("applied to another user's expense: %v", err)
		}

		// Fetched before journals were stored: pending again, after the
		// receipts still waiting for their items.
		waiting := models.NewID()
		if _, err := tx.Exec(ctx, `INSERT INTO expenses (id, owner_id, household_id, invoice_number, issued_at, total, merchant, url) VALUES ($1, $2, $2, 'INV-2', now(), 100, '', $3)`, waiting, u.ID, link); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `UPDATE expenses SET journal = NULL WHERE id = $1`, receipt); err != nil {
			t.Fatal(err)
		}

		pending, _ = repo.PendingReceipts(ctx, 10000)
		at := func(id pgtype.UUID) int {
			return slices.IndexFunc(pending, func(r models.ReceiptRef) bool { return r.ExpenseID == id })
		}
		if at(receipt) < 0 || at(waiting) < 0 || at(waiting) > at(receipt) {
			t.Fatalf("pending without a journal: receipt at %d, waiting at %d", at(receipt), at(waiting))
		}

		if err := repo.SetJournal(ctx, u.ID, receipt, ""); err != nil {
			t.Fatal(err)
		}

		if st, _ := repo.ReceiptState(ctx, u.ID, receipt); st.Journal == nil || *st.Journal != "" || !st.Fetched {
			t.Fatalf("after SetJournal: %+v", st)
		}

		if pending, _ := repo.PendingReceipts(ctx, 10000); slices.ContainsFunc(pending, func(r models.ReceiptRef) bool { return r.ExpenseID == receipt }) {
			t.Fatal("still pending with a journal")
		}

		if err := repo.SetJournal(ctx, stranger.ID, receipt, "x"); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("SetJournal on another user's expense: %v", err)
		}
	})
}

// A receipt's invoice type is stored on import and how it was paid with
// its details; a manual expense has neither.
func TestReceiptInvoiceTypeAndPayments(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u := newUser(t, ctx, tx, "paid")
		advance := models.VPInvoiceAdvance
		receipt := models.Expense{ID: models.NewID(), InvoiceNumber: "AB12CD34-EF56GH78-43", IssuedAt: time.Now(),
			Total: 1500000, Currency: "RSD", URL: "https://suf.purs.gov.rs/v/?vl=PAID", InvoiceType: &advance}
		manual := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 100, Currency: "RSD", Merchant: "Pijaca"}
		for _, e := range []models.Expense{receipt, manual} {
			if err := repo.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}
		}

		got, err := repo.Get(ctx, u.ID, receipt.ID)
		if err != nil || got.InvoiceType == nil || *got.InvoiceType != models.VPInvoiceAdvance || got.PaymentMethods != nil {
			t.Fatalf("imported: type %v, paid by %v, %v", got.InvoiceType, got.PaymentMethods, err)
		}

		rc := models.Receipt{Merchant: "Tehnika", PaymentMethods: []string{models.PaymentCard, models.PaymentCash},
			Items: []models.Item{{Name: "Frižider", Quantity: 1000, Total: 1500000}}}
		if err := repo.ApplyReceipt(ctx, u.ID, receipt.ID, rc); err != nil {
			t.Fatal(err)
		}

		got, err = repo.Get(ctx, u.ID, receipt.ID)
		if err != nil || got.InvoiceType == nil || *got.InvoiceType != models.VPInvoiceAdvance ||
			!slices.Equal(got.PaymentMethods, rc.PaymentMethods) {
			t.Fatalf("fetched: type %v, paid by %v, %v", got.InvoiceType, got.PaymentMethods, err)
		}

		list, _, err := repo.List(ctx, u.ID, models.ExpenseFilter{Limit: 10})
		if err != nil || len(list) != 2 {
			t.Fatalf("list %d, %v", len(list), err)
		}

		for _, e := range list {
			switch e.ID {
			case receipt.ID:
				if e.InvoiceType == nil || !slices.Equal(e.PaymentMethods, rc.PaymentMethods) {
					t.Fatalf("listed receipt: type %v, paid by %v", e.InvoiceType, e.PaymentMethods)
				}
			case manual.ID:
				if e.InvoiceType != nil || e.PaymentMethods != nil {
					t.Fatalf("listed manual: type %v, paid by %v", e.InvoiceType, e.PaymentMethods)
				}
			}
		}

		// The schema refuses a method it doesn't know.
		rc.PaymentMethods = []string{"barter"}
		if err := repo.ApplyReceipt(ctx, u.ID, receipt.ID, rc); err == nil {
			t.Fatal("stored an unknown payment method")
		}
	})
}

func TestExpenseInsert(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u := newUser(t, ctx, tx, "ins")
		issued := time.Date(2026, 11, 25, 18, 30, 52, 0, time.UTC)

		// An imported receipt: no merchant or items until they're fetched.
		receipt := models.Expense{ID: models.NewID(), InvoiceNumber: "AB12CD34-EF56GH78-42", IssuedAt: issued,
			Total: 45000, Currency: "RSD", URL: "https://suf.purs.gov.rs/v/?vl=TEST"}
		if err := repo.Insert(ctx, sc(u), receipt); err != nil {
			t.Fatal(err)
		}

		if pending, _ := repo.PendingReceipts(ctx, 10000); !slices.ContainsFunc(pending, func(r models.ReceiptRef) bool { return r.ExpenseID == receipt.ID }) {
			t.Fatal("an imported receipt is not pending")
		}

		// A retry with the same ID is a no-op.
		if err := repo.Insert(ctx, sc(u), receipt); err != nil {
			t.Fatalf("retry: %v", err)
		}

		// The same receipt as a new expense is a duplicate.
		again := receipt
		again.ID = models.NewID()
		if err := repo.Insert(ctx, sc(u), again); !errors.Is(err, expenses.ErrDuplicateInvoice) {
			t.Fatalf("duplicate invoice: %v", err)
		}

		// Another user may import the same receipt, but not reuse the ID.
		stranger := newUser(t, ctx, tx, "ins-other")
		if err := repo.Insert(ctx, sc(stranger), again); err != nil {
			t.Fatalf("another user's import: %v", err)
		}

		if err := repo.Insert(ctx, sc(stranger), receipt); !errors.Is(err, expenses.ErrIDTaken) {
			t.Fatalf("another user's ID: %v", err)
		}

		// A manual expense with items: empty optional fields are stored as NULL.
		manual := models.Expense{ID: models.NewID(), IssuedAt: issued, Total: 34322, Currency: "RSD", Merchant: "Pijaca",
			Items: []models.Item{{Name: " Hleb KOM", Quantity: 1000, Total: 8999}, {Name: "Banane KG", Quantity: 1234, Total: 25323}}}
		if err := repo.Insert(ctx, sc(u), manual); err != nil {
			t.Fatal(err)
		}

		var invoice, link *string
		var items int
		if err := tx.QueryRow(ctx, `SELECT invoice_number, url, (SELECT count(*) FROM expense_items WHERE expense_id = $1) FROM expenses WHERE id = $1`, manual.ID).
			Scan(&invoice, &link, &items); err != nil || invoice != nil || link != nil || items != 2 {
			t.Fatalf("manual expense: %v %v %d items, %v", invoice, link, items, err)
		}

		var qty models.Quantity
		if err := tx.QueryRow(ctx, `SELECT quantity FROM expense_items WHERE expense_id = $1 AND name = 'Banane KG'`, manual.ID).Scan(&qty); err != nil || qty != 1234 {
			t.Fatalf("quantity %d, %v", qty, err)
		}
	})
}

func TestExpenseCRUD(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u := newUser(t, ctx, tx, "crud")
		stranger := newUser(t, ctx, tx, "crud-other")
		day := func(d int) time.Time { return time.Date(2026, 11, d, 12, 0, 0, 0, time.UTC) }

		var food, strangers pgtype.UUID = models.NewID(), models.NewID()
		if _, err := tx.Exec(ctx, `INSERT INTO categories (id, household_id, name, group_id) VALUES ($1, $2, 'Hrana', (SELECT id FROM category_groups WHERE household_id = $2 AND code = 13)), ($3, $4, 'Hrana', (SELECT id FROM category_groups WHERE household_id = $4 AND code = 13))`, food, u.ID, strangers, stranger.ID); err != nil {
			t.Fatal(err)
		}

		manual := func(d int, total models.Amount) models.Expense {
			return models.Expense{ID: models.NewID(), IssuedAt: day(d), Total: total, Currency: "RSD", Merchant: "Pijaca",
				Items: []models.Item{{ID: models.NewID(), Name: "Jabuke KG", Quantity: 1500, Total: total}}}
		}

		older, newer := manual(24, 100), manual(26, 300)
		middle := models.Expense{ID: models.NewID(), InvoiceNumber: "AB12CD34-EF56GH78-42", IssuedAt: day(25), Total: 200,
			Currency: "RSD", URL: "https://suf.purs.gov.rs/v/?vl=TEST"}
		for _, e := range []models.Expense{older, middle, newer} {
			if err := repo.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}
		}

		if err := repo.Insert(ctx, sc(stranger), manual(25, 999)); err != nil {
			t.Fatal(err)
		}

		// Get: fields, items, NULLs as "".
		got, err := repo.Get(ctx, u.ID, older.ID)
		if err != nil || got.Merchant != "Pijaca" || got.Total != 100 || !got.IssuedAt.Equal(day(24)) || got.InvoiceNumber != "" ||
			got.URL != "" || got.OwnerID != u.ID || len(got.Items) != 1 || got.Items[0].Quantity != 1500 || got.Items[0].CategoryID.Valid {
			t.Fatalf("Get = %+v, %v", got, err)
		}

		if got, _ := repo.Get(ctx, u.ID, middle.ID); got.InvoiceNumber != middle.InvoiceNumber || got.URL != middle.URL || got.Items != nil {
			t.Fatalf("receipt = %+v", got)
		}

		if _, err := repo.Get(ctx, stranger.ID, older.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("another user's Get: %v", err)
		}

		// List: newest first, the owner's only, filtered and limited.
		ids := func(list []models.Expense) []pgtype.UUID {
			out := make([]pgtype.UUID, len(list))
			for i, e := range list {
				out[i] = e.ID
			}

			return out
		}

		for name, c := range map[string]struct {
			f    models.ExpenseFilter
			want []pgtype.UUID
		}{
			"all":       {models.ExpenseFilter{}, []pgtype.UUID{newer.ID, middle.ID, older.ID}},
			"limit":     {models.ExpenseFilter{Limit: 2}, []pgtype.UUID{newer.ID, middle.ID}},
			"from":      {models.ExpenseFilter{From: day(25)}, []pgtype.UUID{newer.ID, middle.ID}},
			"to":        {models.ExpenseFilter{To: day(25)}, []pgtype.UUID{older.ID}},
			"from + to": {models.ExpenseFilter{From: day(25), To: day(26)}, []pgtype.UUID{middle.ID}},
			"page 2":    {models.ExpenseFilter{Limit: 2, Offset: 2}, []pgtype.UUID{older.ID}},
			"past end":  {models.ExpenseFilter{Limit: 2, Offset: 3}, []pgtype.UUID{}},
			"owner":     {models.ExpenseFilter{OwnerID: u.ID}, []pgtype.UUID{newer.ID, middle.ID, older.ID}},
			"no owner":  {models.ExpenseFilter{OwnerID: models.NewID()}, []pgtype.UUID{}},
		} {
			list, totals, err := repo.List(ctx, u.ID, c.f)
			total := totals.Count
			if err != nil || !slices.Equal(ids(list), c.want) {
				t.Errorf("%s: List = %v, %v; want %v", name, ids(list), err, c.want)
			}

			// The total ignores the page.
			if want := map[string]int{"from": 2, "to": 1, "from + to": 1, "no owner": 0}; total != func() int {
				if n, ok := want[name]; ok {
					return n
				}
				return 3
			}() {
				t.Errorf("%s: total %d", name, total)
			}
		}

		if list, _, _ := repo.List(ctx, u.ID, models.ExpenseFilter{}); len(list[0].Items) != 1 || list[0].Items[0].ID != newer.Items[0].ID {
			t.Fatalf("listed items %+v", list[0].Items)
		}

		// Update replaces fields and items; kept IDs stay.
		edited := older
		edited.IssuedAt, edited.Total, edited.Currency, edited.Merchant = day(23), 350, "EUR", "Market"
		edited.Items = []models.Item{
			{ID: older.Items[0].ID, CategoryID: food, Name: "Jabuke KG", Quantity: 1500, Total: 100},
			{Name: "Kruške KG", Quantity: 500, Total: 250},
		}
		if err := repo.Update(ctx, u.ID, edited); err != nil {
			t.Fatal(err)
		}

		got, _ = repo.Get(ctx, u.ID, older.ID)
		if got.Total != 350 || got.Currency != "EUR" || got.Merchant != "Market" || !got.IssuedAt.Equal(day(23)) || len(got.Items) != 2 ||
			!slices.ContainsFunc(got.Items, func(it models.Item) bool {
				return it.ID == older.Items[0].ID && it.CategoryID == food && it.CategoryName == "Hrana"
			}) ||
			!slices.ContainsFunc(got.Items, func(it models.Item) bool { return !it.CategoryID.Valid && it.CategoryName == "" }) {
			t.Fatalf("after Update: %+v", got)
		}

		// The name read is the category's current one.
		if _, err := tx.Exec(ctx, `UPDATE categories SET name = 'Namirnice' WHERE id = $1`, food); err != nil {
			t.Fatal(err)
		}

		if list, _, _ := repo.List(ctx, u.ID, models.ExpenseFilter{}); !slices.ContainsFunc(list, func(e models.Expense) bool {
			return slices.ContainsFunc(e.Items, func(it models.Item) bool { return it.CategoryName == "Namirnice" })
		}) {
			t.Fatal("List doesn't carry the renamed category")
		}

		if err := repo.Update(ctx, u.ID, middle); !errors.Is(err, expenses.ErrReceiptReadOnly) {
			t.Fatalf("Update of a receipt: %v", err)
		}

		if err := repo.Update(ctx, stranger.ID, edited); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Update of another user's expense: %v", err)
		}

		// An item ID from another expense is refused, and nothing changes.
		clash := edited
		clash.Items = []models.Item{{ID: newer.Items[0].ID, Name: "x", Quantity: 1000, Total: 350}}
		if err := repo.Update(ctx, u.ID, clash); !errors.Is(err, expenses.ErrIDTaken) {
			t.Fatalf("item ID clash: %v", err)
		}

		if got, _ := repo.Get(ctx, u.ID, older.ID); len(got.Items) != 2 {
			t.Fatalf("a failed Update changed the items: %+v", got.Items)
		}

		// Categories work on receipts too; another user's category is refused.
		if err := repo.ReplaceItems(ctx, u.ID, middle.ID, []models.Item{{Name: "Hleb", Quantity: 1000, Total: 200}}); err != nil {
			t.Fatal(err)
		}

		item := func() models.Item { got, _ := repo.Get(ctx, u.ID, middle.ID); return got.Items[0] }
		if err := repo.SetItemCategory(ctx, u.ID, item().ID, food); err != nil || item().CategoryID != food {
			t.Fatalf("SetItemCategory: %v, %v", err, item().CategoryID)
		}

		if err := repo.SetItemCategory(ctx, u.ID, item().ID, pgtype.UUID{}); err != nil || item().CategoryID.Valid {
			t.Fatalf("clearing: %v", err)
		}

		if err := repo.SetItemCategory(ctx, stranger.ID, item().ID, strangers); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("another user's item: %v", err)
		}

		if err := repo.ReplaceItems(ctx, stranger.ID, middle.ID, nil); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("ReplaceItems on another user's expense: %v", err)
		}

		// Delete takes the items with it.
		if err := repo.Delete(ctx, stranger.ID, older.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("another user's Delete: %v", err)
		}

		if err := repo.Delete(ctx, u.ID, older.ID); err != nil {
			t.Fatal(err)
		}

		var left int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM expense_items WHERE expense_id = $1`, older.ID).Scan(&left); err != nil || left != 0 {
			t.Fatalf("%d items left, %v", left, err)
		}

		if err := repo.Delete(ctx, u.ID, older.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("second Delete: %v", err)
		}
	})
}

// A same-owner foreign key refuses another user's category, savepoint
// and all; the service checks first, this is the backstop.
func TestItemCategoryOwner(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u, stranger := newUser(t, ctx, tx, "fk"), newUser(t, ctx, tx, "fk-other")

		strangers := models.NewID()
		if _, err := tx.Exec(ctx, `INSERT INTO categories (id, household_id, name, group_id) VALUES ($1, $2, 'Hrana', (SELECT id FROM category_groups WHERE household_id = $2 AND code = 13))`, strangers, stranger.ID); err != nil {
			t.Fatal(err)
		}

		e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 100, Currency: "RSD", Merchant: "x",
			Items: []models.Item{{ID: models.NewID(), Name: "x", Quantity: 1000, Total: 100}}}
		if err := repo.Insert(ctx, sc(u), e); err != nil {
			t.Fatal(err)
		}

		// The check is deferred to commit; ask for it now.
		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetItemCategory(ctx, u.ID, e.Items[0].ID, strangers); err == nil {
			t.Fatal("another household's category was accepted")
		}
	})
}

func TestPriceListProducts(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := products.New(tx)
		// Unique keys per test run: the table is shared with real imports.
		k := func(name string) string { return name + " " + models.NewID().String() }
		gtin, tied := testGTIN(t), testGTIN(t)
		yogurt, juice, mixed := k("jogurt"), k("sok"), k("mix")

		a := []products.Product{
			{GTIN: gtin, NameKey: yogurt, Code: 1},
			{GTIN: gtin, NameKey: yogurt, Code: 1}, // duplicate, stored once
			{GTIN: tied, NameKey: juice, Code: 2},
			{NameKey: juice, Code: 2},
			{NameKey: mixed, Code: 2},
			{NameKey: ""}, // ignored
		}
		b := []products.Product{
			{GTIN: gtin, NameKey: yogurt, Code: 1},
			{GTIN: gtin, NameKey: k("other"), Code: 4},
			{GTIN: tied, NameKey: juice, Code: 4},
			{NameKey: mixed, Code: 3},
		}

		for range 2 { // importing again replaces, never duplicates
			if err := repo.ReplaceSource(ctx, "test-a", a); err != nil {
				t.Fatal(err)
			}
		}

		if err := repo.ReplaceSource(ctx, "test-b", b); err != nil {
			t.Fatal(err)
		}

		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM price_list_products WHERE source = 'test-a'`).Scan(&n); err != nil || n != 4 {
			t.Fatalf("%d rows for test-a, %v", n, err)
		}

		byGTIN, byName, err := repo.Codes(ctx, []string{gtin, tied, "00000000000000"}, []string{yogurt, juice, mixed, k("unknown")})
		if err != nil {
			t.Fatal(err)
		}

		// gtin: 1 has 2 votes of 3. tied: 2 and 4 have one each.
		if len(byGTIN) != 1 || byGTIN[gtin] != 1 {
			t.Fatalf("byGTIN %v", byGTIN)
		}

		// juice: 2 has 2 of 3 votes (two thirds, enough); mixed: 2 vs 3, a tie.
		if len(byName) != 2 || byName[yogurt] != 1 || byName[juice] != 2 {
			t.Fatalf("byName %v", byName)
		}
	})
}

// Names with no exact match take the category the most similar names
// agree on; disagreement or nothing similar gives none.
func TestSimilarCodes(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := products.New(tx)

		// Made-up words, so real imported products can't vote.
		if err := repo.ReplaceSource(ctx, "test-similar", []products.Product{
			{NameKey: "zxqv brand deo ultimate impact", Code: 21},
			{NameKey: "zxqv brand deo sprej ultimate", Code: 21},
			{NameKey: "qjwk mixed thing alpha", Code: 1},
			{NameKey: "qjwk mixed thing beta", Code: 19},
		}); err != nil {
			t.Fatal(err)
		}

		got, err := repo.SimilarCodes(ctx, []string{"zxqv brand deo ultimate", "qjwk mixed thing", "vvvvvvvv yyyyyyy"})
		if err != nil {
			t.Fatal(err)
		}

		if len(got) != 1 || got["zxqv brand deo ultimate"] != 21 {
			t.Fatalf("SimilarCodes = %v", got)
		}

		if got, err := repo.SimilarCodes(ctx, nil); err != nil || len(got) != 0 {
			t.Fatalf("no names: %v, %v", got, err)
		}
	})
}

func TestListCategories(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := categories.New(tx)
		u, other := newUser(t, ctx, tx, "list"), newUser(t, ctx, tx, "list-other")
		for _, id := range []pgtype.UUID{u.ID, other.ID} {
			if err := repo.InsertDefaults(ctx, id); err != nil {
				t.Fatal(err)
			}
		}

		if _, err := tx.Exec(ctx, `INSERT INTO categories (household_id, name, group_id) VALUES ($1, 'Auto', (SELECT id FROM category_groups WHERE household_id = $1 AND code = 13))`, u.ID); err != nil {
			t.Fatal(err)
		}

		list, err := repo.List(ctx, u.ID)
		if err != nil || len(list) != len(categories.Defaults)+1 {
			t.Fatalf("List = %d, %v", len(list), err)
		}

		// Coded first, in code order; then the household's own by name.
		if list[0].Code != 1 || list[len(taxonomy.All)-1].Code != len(taxonomy.All) ||
			list[len(list)-2].Name != "Auto" || list[len(list)-1].Name != "Ostalo" || list[len(list)-1].Code != 0 {
			t.Fatalf("order: first %+v, last %+v %+v", list[0], list[len(list)-2], list[len(list)-1])
		}

		for _, c := range list {
			if c.HouseholdID != u.ID {
				t.Fatalf("another household's category %+v", c)
			}
		}
	})
}

func TestManageCategories(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := categories.New(tx)
		u, other := newUser(t, ctx, tx, "manage"), newUser(t, ctx, tx, "manage-other")
		for _, id := range []pgtype.UUID{u.ID, other.ID} {
			if err := repo.InsertDefaults(ctx, id); err != nil {
				t.Fatal(err)
			}
		}

		pets, err := repo.Create(ctx, u.ID, "Ljubimci", pgtype.UUID{})
		if err != nil || pets.Code != 0 || pets.HouseholdID != u.ID {
			t.Fatalf("Create = %+v, %v", pets, err)
		}

		// Names are unique ignoring case, against the defaults too.
		for _, name := range []string{"ljubimci", "OSTALO"} {
			if _, err := repo.Create(ctx, u.ID, name, pgtype.UUID{}); !errors.Is(err, categories.ErrNameTaken) {
				t.Fatalf("Create(%q) = %v, want ErrNameTaken", name, err)
			}
		}

		// Another household may use the same name.
		if _, err := repo.Create(ctx, other.ID, "Ljubimci", pgtype.UUID{}); err != nil {
			t.Fatal(err)
		}

		// Renaming to its own name in another case is fine; to another's is not.
		if err := repo.Rename(ctx, u.ID, pets.ID, "LJUBIMCI"); err != nil {
			t.Fatal(err)
		}
		if err := repo.Rename(ctx, u.ID, pets.ID, "ostalo"); !errors.Is(err, categories.ErrNameTaken) {
			t.Fatalf("Rename to a taken name = %v", err)
		}
		if err := repo.Rename(ctx, other.ID, pets.ID, "Tuđe"); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Rename another household's = %v", err)
		}

		// A default can be renamed and keeps its code, but not deleted.
		byCode, _ := repo.ByCode(ctx, u.ID)
		dairy := byCode[1]
		if err := repo.Rename(ctx, u.ID, dairy, "Mlečno"); err != nil {
			t.Fatal(err)
		}
		if after, _ := repo.ByCode(ctx, u.ID); after[1] != dairy {
			t.Fatal("renaming lost the code")
		}
		if err := repo.Delete(ctx, u.ID, dairy); !errors.Is(err, categories.ErrDefault) {
			t.Fatalf("Delete default = %v", err)
		}

		// Items are counted, and left uncategorized when theirs is deleted.
		e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 300, Currency: "RSD", Merchant: "x", Items: []models.Item{
			{ID: models.NewID(), Name: "Granule", Quantity: 1000, Total: 100, CategoryID: pets.ID, CategorySource: models.CategoryByUser},
			{ID: models.NewID(), Name: "Pesak", Quantity: 1000, Total: 100, CategoryID: pets.ID, CategorySource: models.CategoryByUser},
			{ID: models.NewID(), Name: "Mleko", Quantity: 1000, Total: 100, CategoryID: dairy, CategorySource: models.CategoryByUser},
		}}
		if err := expenses.New(tx).Insert(ctx, sc(u), e); err != nil {
			t.Fatal(err)
		}

		list, err := repo.List(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{}
		for _, c := range list {
			counts[c.Name] = c.Items
		}
		if counts["LJUBIMCI"] != 2 || counts["Mlečno"] != 1 || counts["Ostalo"] != 0 {
			t.Fatalf("counts = %v", counts)
		}

		if err := repo.Delete(ctx, other.ID, pets.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Delete another household's = %v", err)
		}
		if err := repo.Delete(ctx, u.ID, pets.ID); err != nil {
			t.Fatal(err)
		}
		if err := repo.Delete(ctx, u.ID, pets.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Delete twice = %v", err)
		}

		var left int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM expense_items WHERE expense_id = $1 AND category_id IS NULL`, e.ID).Scan(&left); err != nil || left != 2 {
			t.Fatalf("uncategorized items = %d, %v", left, err)
		}
	})
}

func TestCategoryCodes(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := categories.New(tx)
		u := newUser(t, ctx, tx, "codes")
		if err := repo.InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		byCode, err := repo.ByCode(ctx, u.ID)
		if err != nil || len(byCode) != len(taxonomy.All) {
			t.Fatalf("ByCode = %d codes, %v", len(byCode), err)
		}

		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM categories WHERE id = $1`, byCode[24]).Scan(&name); err != nil || name != "Alkoholna pića" {
			t.Fatalf("code 24 is %q, %v", name, err)
		}

		var uncoded int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM categories WHERE household_id = $1 AND code IS NULL`, u.ID).Scan(&uncoded); err != nil || uncoded != 1 {
			t.Fatalf("%d categories without a code, %v", uncoded, err)
		}

		// A renamed category keeps its code; a second one with that code is refused.
		if _, err := tx.Exec(ctx, `UPDATE categories SET name = 'Pivo' WHERE id = $1`, byCode[24]); err != nil {
			t.Fatal(err)
		}

		if again, _ := repo.ByCode(ctx, u.ID); again[24] != byCode[24] {
			t.Fatal("renaming lost the code")
		}

		if _, err := tx.Exec(ctx, `SAVEPOINT dup`); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO categories (household_id, name, code, group_id) VALUES ($1, 'Pivo 2', 24, (SELECT id FROM category_groups WHERE household_id = $1 AND code = 13))`, u.ID); !repositories.IsUniqueViolation(err, "categories_household_id_code_key") {
			t.Fatalf("duplicate code: %v", err)
		}

		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT dup`); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAutomaticCategories(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		cats := categories.New(tx)
		u := newUser(t, ctx, tx, "auto")
		if err := cats.InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		byCode, _ := cats.ByCode(ctx, u.ID)
		beer, beerGTIN := "PIVO "+models.NewID().String(), testGTIN(t)
		if err := products.New(tx).ReplaceSource(ctx, "test-auto", []products.Product{
			{GTIN: beerGTIN, NameKey: productname.Normalize(beer).Key, Code: 24},
			{NameKey: "jogurt " + models.NewID().String(), Code: 1},
		}); err != nil {
			t.Fatal(err)
		}

		receipt := models.NewID()
		if _, err := tx.Exec(ctx, `INSERT INTO expenses (id, owner_id, household_id, invoice_number, issued_at, total, merchant, url) VALUES ($1, $2, $2, $3, now(), 300, '', 'https://suf.purs.gov.rs/v/?vl=T')`,
			receipt, u.ID, "INV-"+receipt.String()); err != nil {
			t.Fatal(err)
		}

		// Stored as fetched: barcode and category kept; the rest uncategorized.
		rc := models.Receipt{Merchant: "P", Items: []models.Item{
			{Name: "PIVO", Quantity: 1000, Total: 100, GTIN: beerGTIN, CategoryID: byCode[24], CategorySource: models.CategoryByPriceList},
			{Name: beer, Quantity: 1000, Total: 100},
			{Name: beer, Quantity: 1000, Total: 100},
		}}
		if err := repo.ApplyReceipt(ctx, u.ID, receipt, rc); err != nil {
			t.Fatal(err)
		}

		got, _ := repo.Get(ctx, u.ID, receipt)
		item := func(gtin string, source models.CategorySource) *models.Item {
			for i, it := range got.Items {
				if it.GTIN == gtin && it.CategorySource == source {
					return &got.Items[i]
				}
			}

			return nil
		}

		if it := item(beerGTIN, models.CategoryByPriceList); it == nil || it.CategoryID != byCode[24] {
			t.Fatalf("stored items %+v", got.Items)
		}

		// The user clears one plain item: their choice, left alone from now on.
		var plain []models.Item
		for _, it := range got.Items {
			if it.GTIN == "" {
				plain = append(plain, it)
			}
		}

		if err := repo.SetItemCategory(ctx, u.ID, plain[0].ID, pgtype.UUID{}); err != nil {
			t.Fatal(err)
		}

		// The sweep categorizes the other by name and leaves the user's alone.
		n, err := categorize.New(products.New(tx), nil, cats, repo, nil).Sweep(ctx)
		if err != nil || n < 1 {
			t.Fatalf("Sweep = %d, %v", n, err)
		}

		got, _ = repo.Get(ctx, u.ID, receipt)
		for _, it := range got.Items {
			switch it.ID {
			case plain[0].ID:
				if it.CategoryID.Valid || it.CategorySource != models.CategoryByUser {
					t.Fatalf("the user's cleared item: %+v", it)
				}
			case plain[1].ID:
				if it.CategoryID != byCode[24] || it.CategorySource != models.CategoryByPriceList {
					t.Fatalf("swept item: %+v", it)
				}
			}
		}

		// Automatic updates never overwrite a user's choice.
		user := plain[0]
		user.CategoryID = byCode[1]
		if err := repo.SetAutoCategories(ctx, []models.Item{user}); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, u.ID, receipt); slices.ContainsFunc(got.Items, func(it models.Item) bool { return it.ID == user.ID && it.CategoryID.Valid }) {
			t.Fatal("an automatic update overwrote the user's choice")
		}

		// ItemsToCategorize never lists the user's items.
		var after pgtype.UUID
		for {
			page, err := repo.ItemsToCategorize(ctx, pgtype.UUID{}, after, 1000)
			if err != nil {
				t.Fatal(err)
			}

			if slices.ContainsFunc(page, func(it models.ShopItem) bool { return it.ID == user.ID }) {
				t.Fatal("listed a user-categorized item")
			}

			if len(page) < 1000 {
				break
			}

			after = page[len(page)-1].ID
		}
	})
}

func TestPriceDownloads(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := pricedownloads.New(tx)
		source := "test-" + models.NewID().String()

		if _, err := repo.Get(ctx, source); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown source: %v", err)
		}

		checked := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
		d := pricedownloads.Download{Source: source, URL: "https://x/c.csv", ETag: `"v1"`, LastModified: "Tue, 01 Dec 2026 03:00:00 GMT",
			SHA256: strings.Repeat("a", 64), CheckedAt: checked, ImportedAt: checked}
		if err := repo.Save(ctx, d); err != nil {
			t.Fatal(err)
		}

		if got, err := repo.Get(ctx, source); err != nil || got.ETag != d.ETag || got.SHA256 != d.SHA256 || !got.ImportedAt.Equal(checked) || got.LastError != "" {
			t.Fatalf("Get = %+v, %v", got, err)
		}

		// Saving again replaces; an empty field is stored as NULL.
		d.ETag, d.LastError, d.CheckedAt = "", "connection reset", checked.Add(time.Hour)
		if err := repo.Save(ctx, d); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, source); got.ETag != "" || got.LastError != "connection reset" || !got.CheckedAt.Equal(d.CheckedAt) {
			t.Fatalf("after update %+v", got)
		}

		// Runs: the latest finished one counts; an unfinished one doesn't.
		far := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := repo.StartRun(ctx, far); err != nil {
			t.Fatal(err)
		}

		if err := repo.FinishRun(ctx, far, far.Add(time.Minute), pricedownloads.Run{Checked: 41, Imported: 3}); err != nil {
			t.Fatal(err)
		}

		if err := repo.StartRun(ctx, far.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}

		if last, err := repo.LastFinished(ctx); err != nil || !last.Equal(far.Add(time.Minute)) {
			t.Fatalf("LastFinished = %v, %v", last, err)
		}
	})
}

// The refresh lock is held by one server at a time.
func TestPriceRefreshLock(t *testing.T) {
	url := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	a, b := pricedownloads.NewLocker(pool), pricedownloads.NewLocker(pool)

	release, ok, err := a.TryLock(t.Context())
	if err != nil || !ok {
		t.Fatalf("first lock: %v, %v", ok, err)
	}

	if _, ok, err := b.TryLock(t.Context()); err != nil || ok {
		t.Fatalf("second lock while held: %v, %v", ok, err)
	}

	release()

	release, ok, err = b.TryLock(t.Context())
	if err != nil || !ok {
		t.Fatalf("lock after release: %v, %v", ok, err)
	}

	release()
}

// Only categories still called by a default's old name are renamed.
// The register replaces its companies and the seller matches made
// against them; candidates are found exactly or by similar names.
func TestCompanies(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := companies.New(tx)

		if err := repo.Cache(ctx, "999", "old", "4711"); err != nil {
			t.Fatal(err)
		}

		n, err := repo.Replace(ctx, []shops.Company{
			{MB: "20700181", Name: "CORTIX DOO, BEOGRAD (NOVI BEOGRAD)", Municipality: "НОВИ БЕОГРАД", Activity: "4771"},
			{MB: "1", Name: "ZXQV KONFEKCIJA DOO NIŠ", Activity: "4771"},
			{MB: "2", Name: "DOO BEOGRAD", Activity: "4711"}, // keys to nothing
		})
		if err != nil || n != 2 {
			t.Fatalf("Replace = %d, %v", n, err)
		}

		if _, found, _ := repo.Cached(ctx, "999"); found {
			t.Fatal("old seller matches survived the import")
		}

		exact, err := repo.Candidates(ctx, shops.NameKey("CORTIX DOO BEOGRAD"))
		if err != nil || len(exact) != 1 || exact[0].MB != "20700181" || exact[0].Activity != "4771" || exact[0].Similarity != 1 {
			t.Fatalf("exact = %+v, %v", exact, err)
		}

		similar, err := repo.Candidates(ctx, "zxqv konfekcija nis")
		if err != nil || len(similar) != 1 || similar[0].MB != "1" || similar[0].Similarity >= 1 {
			t.Fatalf("similar = %+v, %v", similar, err)
		}

		if none, err := repo.Candidates(ctx, "qqqqqqqq"); err != nil || len(none) != 0 {
			t.Fatalf("nothing similar = %+v, %v", none, err)
		}

		// The cache keeps misses as "" and updates on conflict.
		if err := repo.Cache(ctx, "106888660", "20700181", "4771"); err != nil {
			t.Fatal(err)
		}

		if err := repo.Cache(ctx, "5", "", ""); err != nil {
			t.Fatal(err)
		}

		if a, found, err := repo.Cached(ctx, "106888660"); err != nil || !found || a != "4771" {
			t.Fatalf("Cached = %q, %v, %v", a, found, err)
		}

		if a, found, _ := repo.Cached(ctx, "5"); !found || a != "" {
			t.Fatalf("cached miss = %q, %v", a, found)
		}

		if _, found, _ := repo.Cached(ctx, "never"); found {
			t.Fatal("found an unknown seller")
		}

		// Resolved end to end, with the real store.
		code, err := shops.NewResolver(repo).CodeFor(ctx, models.Shop{TaxID: "106888661", Name: "CORTIX DOO BEOGRAD"})
		if err != nil || code != 26 {
			t.Fatalf("CodeFor = %d, %v", code, err)
		}
	})
}

// Sweeps see each item's shop, and store shop categories as 'shop'.
func TestShopItems(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u := newUser(t, ctx, tx, "shopitems")
		if err := categories.New(tx).InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		byCode, _ := categories.New(tx).ByCode(ctx, u.ID)

		e := models.Expense{ID: models.NewID(), InvoiceNumber: "SHOP-" + models.NewID().String(), IssuedAt: time.Now(), Total: 100,
			Currency: "RSD", URL: "https://suf.purs.gov.rs/v/?vl=T"}
		if err := repo.Insert(ctx, sc(u), e); err != nil {
			t.Fatal(err)
		}

		if err := repo.ApplyReceipt(ctx, u.ID, e.ID, models.Receipt{TaxID: "106888660", Merchant: "CORTIX DOO BEOGRAD",
			Items: []models.Item{{Name: "ZENSKI GRUDNJAK", Quantity: 1000, Total: 100}}}); err != nil {
			t.Fatal(err)
		}

		find := func() models.ShopItem {
			var after pgtype.UUID
			for {
				page, err := repo.ItemsToCategorize(ctx, pgtype.UUID{}, after, 1000)
				if err != nil {
					t.Fatal(err)
				}

				for _, it := range page {
					if it.OwnerID == u.ID {
						return it
					}
				}

				if len(page) < 1000 {
					return models.ShopItem{}
				}

				after = page[len(page)-1].ID
			}
		}

		it := find()
		if it.Shop != (models.Shop{TaxID: "106888660", Name: "CORTIX DOO BEOGRAD"}) || it.Name != "ZENSKI GRUDNJAK" {
			t.Fatalf("item %+v", it)
		}

		it.CategoryID, it.CategorySource = byCode[26], models.CategoryByShop
		if err := repo.SetAutoCategories(ctx, []models.Item{it.Item}); err != nil {
			t.Fatal(err)
		}

		// Stored as 'shop', and still listed for later sweeps.
		if again := find(); again.CategoryID != byCode[26] || again.CategorySource != models.CategoryByShop {
			t.Fatalf("after update %+v", again)
		}
	})
}

func TestListItems(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u, stranger := newUser(t, ctx, tx, "items"), newUser(t, ctx, tx, "items-other")
		if err := categories.New(tx).InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		cat, _ := categories.New(tx).ByCode(ctx, u.ID)
		day := func(d int) time.Time { return time.Date(2026, 11, d, 10, 0, 0, 0, time.UTC) }

		// a < b < c: UUIDv7s made in the same millisecond aren't ordered,
		// so sort them (ties on the same date are broken by ID).
		abc := []pgtype.UUID{models.NewID(), models.NewID(), models.NewID()}
		slices.SortFunc(abc, func(x, y pgtype.UUID) int { return bytes.Compare(x.Bytes[:], y.Bytes[:]) })
		a, b, c, d, e := abc[0], abc[1], abc[2], models.NewID(), models.NewID()
		dm := models.Expense{ID: models.NewID(), InvoiceNumber: "INV-" + models.NewID().String(), IssuedAt: day(27), Total: 34500, Currency: "RSD",
			TaxID: "100049486", Merchant: "dm drogerie markt doo Beograd", Location: "1324981-J03D", URL: "https://suf.purs.gov.rs/v/?vl=A",
			Items: []models.Item{
				{ID: a, Name: "JOGURT 1L", Quantity: 1000, Total: 15000, CategoryID: cat[1], CategorySource: models.CategoryByPriceList},
				{ID: b, Name: "SOK 100% NARANDŽA", Quantity: 1000, Total: 20000},
				{ID: c, Name: "Popust", Quantity: 1000, Total: -500},
			}}
		market := models.Expense{ID: models.NewID(), IssuedAt: day(25), Total: 30000, Currency: "RSD", Merchant: "Pijaca",
			Items: []models.Item{{ID: d, Name: "Jabuke", Quantity: 1500, Total: 30000, CategoryID: cat[24], CategorySource: models.CategoryByUser}}}
		cortix := models.Expense{ID: models.NewID(), InvoiceNumber: "INV-" + models.NewID().String(), IssuedAt: day(28), Total: 349900, Currency: "EUR",
			TaxID: "106888660", Merchant: "CORTIX DOO BEOGRAD", URL: "https://suf.purs.gov.rs/v/?vl=B",
			Items: []models.Item{{ID: e, Name: "ZENSKI GRUDNJAK", Quantity: 1000, Total: 349900, CategoryID: cat[26], CategorySource: models.CategoryByShop}}}
		other := models.Expense{ID: models.NewID(), IssuedAt: day(27), Total: 100, Currency: "RSD", Merchant: "dm",
			Items: []models.Item{{Name: "JOGURT", Quantity: 1000, Total: 100}}}

		for _, x := range []struct {
			owner pgtype.UUID
			e     models.Expense
		}{{u.ID, dm}, {u.ID, market}, {u.ID, cortix}, {stranger.ID, other}} {
			if err := repo.Insert(ctx, models.Scope{UserID: x.owner, HouseholdID: x.owner}, x.e); err != nil {
				t.Fatal(err)
			}
		}

		amt := func(n models.Amount) *models.Amount { return &n }
		ids := func(list []models.ListedItem) []pgtype.UUID {
			out := make([]pgtype.UUID, len(list))
			for i, it := range list {
				out[i] = it.ID
			}

			return out
		}

		for name, c2 := range map[string]struct {
			f    models.ItemFilter
			want []pgtype.UUID
		}{
			"everything, newest first":     {models.ItemFilter{}, []pgtype.UUID{e, c, b, a, d}},
			"oldest first":                 {models.ItemFilter{Sort: models.ItemsOldest}, []pgtype.UUID{d, a, b, c, e}},
			"most expensive first":         {models.ItemFilter{Sort: models.ItemsTotalDesc}, []pgtype.UUID{e, d, b, a, c}},
			"cheapest first":               {models.ItemFilter{Sort: models.ItemsTotalAsc}, []pgtype.UUID{c, a, b, d, e}},
			"category":                     {models.ItemFilter{CategoryIDs: []pgtype.UUID{cat[1]}}, []pgtype.UUID{a}},
			"two categories":               {models.ItemFilter{CategoryIDs: []pgtype.UUID{cat[1], cat[26]}}, []pgtype.UUID{e, a}},
			"category or none":             {models.ItemFilter{CategoryIDs: []pgtype.UUID{cat[1]}, Uncategorized: true}, []pgtype.UUID{c, b, a}},
			"uncategorized":                {models.ItemFilter{Uncategorized: true}, []pgtype.UUID{c, b}},
			"set by the shop":              {models.ItemFilter{Sources: []models.CategorySource{models.CategoryByShop}}, []pgtype.UUID{e}},
			"set automatically":            {models.ItemFilter{Sources: []models.CategorySource{models.CategoryByShop, models.CategoryByPriceList}}, []pgtype.UUID{e, a}},
			"no discounts":                 {models.ItemFilter{MinTotal: amt(0)}, []pgtype.UUID{e, b, a, d}},
			"discounts only":               {models.ItemFilter{MaxTotal: amt(-1)}, []pgtype.UUID{c}},
			"between, inclusive":           {models.ItemFilter{MinTotal: amt(15000), MaxTotal: amt(30000)}, []pgtype.UUID{b, a, d}},
			"dates":                        {models.ItemFilter{From: day(26), To: day(28)}, []pgtype.UUID{c, b, a}},
			"name, case-insensitive":       {models.ItemFilter{Query: "jogurt"}, []pgtype.UUID{a}},
			"name with a literal %":        {models.ItemFilter{Query: "100%"}, []pgtype.UUID{b}},
			"a lone % matches nothing odd": {models.ItemFilter{Query: "%"}, []pgtype.UUID{b}},
			"merchant name":                {models.ItemFilter{Merchant: "DROGERIE"}, []pgtype.UUID{c, b, a}},
			"merchant PIB":                 {models.ItemFilter{TaxID: "106888660"}, []pgtype.UUID{e}},
			"currency":                     {models.ItemFilter{Currency: "EUR"}, []pgtype.UUID{e}},
			"one expense":                  {models.ItemFilter{ExpenseID: market.ID}, []pgtype.UUID{d}},
			"combined":                     {models.ItemFilter{Merchant: "dm", MinTotal: amt(0), Uncategorized: true}, []pgtype.UUID{b}},
		} {
			list, totals, err := repo.ListItems(ctx, u.ID, c2.f, 0, 0)
			total := totals.Count
			if err != nil || total != len(c2.want) || !slices.Equal(ids(list), c2.want) {
				t.Errorf("%s: %v (total %d), %v; want %v", name, ids(list), total, err, c2.want)
			}
		}

		// Paging: the total counts every match; past the end is empty.
		for _, p := range []struct {
			limit, offset int
			want          []pgtype.UUID
		}{{2, 0, []pgtype.UUID{e, c}}, {2, 2, []pgtype.UUID{b, a}}, {2, 4, []pgtype.UUID{d}}, {2, 10, nil}} {
			list, totals, err := repo.ListItems(ctx, u.ID, models.ItemFilter{}, p.limit, p.offset)
			total := totals.Count
			if err != nil || total != 5 || len(list) != len(p.want) || (len(p.want) > 0 && !slices.Equal(ids(list), p.want)) {
				t.Errorf("limit %d offset %d: %v (total %d), %v", p.limit, p.offset, ids(list), total, err)
			}
		}

		// The sums cover every match by currency, whatever the page.
		all, _, _ := repo.ListItems(ctx, u.ID, models.ItemFilter{}, 0, 0)
		want := map[string]models.CurrencySum{}
		for _, it := range all {
			w := want[it.Currency]
			w.Currency, w.Count, w.Total = it.Currency, w.Count+1, w.Total+it.Total
			want[it.Currency] = w
		}

		_, totals, err := repo.ListItems(ctx, u.ID, models.ItemFilter{}, 1, 0)
		if err != nil || len(totals.Sums) != len(want) || len(want) != 2 {
			t.Fatalf("sums %+v, %v; want %v", totals.Sums, err, want)
		}

		for _, got := range totals.Sums {
			w := want[got.Currency]
			if got.Count != w.Count || got.Total != w.Total || got.Matched != nil || got.Portion != nil || len(got.Days) == 0 {
				t.Errorf("sum %+v, want %+v", got, w)
			}
		}

		// What the expense says comes with each item.
		got, err := repo.GetItem(ctx, u.ID, a)
		if err != nil || got.ExpenseID != dm.ID || got.CategoryName == "" || got.CategorySource != models.CategoryByPriceList ||
			got.Currency != "RSD" || !got.IssuedAt.Equal(day(27)) || got.InvoiceNumber != dm.InvoiceNumber ||
			got.Merchant != (models.Merchant{Name: "dm drogerie markt doo Beograd", TaxID: "100049486", Location: "1324981-J03D"}) {
			t.Fatalf("GetItem = %+v, %v", got, err)
		}

		if got, _ := repo.GetItem(ctx, u.ID, d); got.Merchant != (models.Merchant{Name: "Pijaca"}) || got.InvoiceNumber != "" {
			t.Fatalf("manual item %+v", got)
		}

		strangers, _, _ := repo.ListItems(ctx, stranger.ID, models.ItemFilter{}, 0, 0)
		if len(strangers) != 1 {
			t.Fatalf("stranger sees %d items", len(strangers))
		}

		for _, id := range []pgtype.UUID{models.NewID(), strangers[0].ID} {
			if _, err := repo.GetItem(ctx, u.ID, id); !errors.Is(err, repositories.ErrNotFound) {
				t.Errorf("GetItem(%v): %v", id, err)
			}
		}
	})
}

func TestListExpensesFiltered(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u, stranger := newUser(t, ctx, tx, "exp-filter"), newUser(t, ctx, tx, "exp-filter-other")
		if err := categories.New(tx).InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		cat, _ := categories.New(tx).ByCode(ctx, u.ID)
		day := func(d int) time.Time { return time.Date(2026, 11, d, 10, 0, 0, 0, time.UTC) }

		dm := models.Expense{ID: models.NewID(), InvoiceNumber: "INV-" + models.NewID().String(), IssuedAt: day(27), Total: 34500, Currency: "RSD",
			Merchant: "dm drogerie markt doo Beograd", URL: "https://suf.purs.gov.rs/v/?vl=A",
			Items: []models.Item{
				{Name: "JOGURT 1L", Quantity: 1000, Total: 15000, CategoryID: cat[1], CategorySource: models.CategoryByPriceList},
				{Name: "JOGURT VOĆNI", Quantity: 1000, Total: 9000, CategoryID: cat[1], CategorySource: models.CategoryByPriceList},
				{Name: "SOK 100% NARANDŽA", Quantity: 1000, Total: 11000},
				{Name: "Popust", Quantity: 1000, Total: -500},
			}}
		market := models.Expense{ID: models.NewID(), IssuedAt: day(25), Total: 30000, Currency: "RSD", Merchant: "Pijaca",
			Items: []models.Item{{Name: "Jabuke", Quantity: 1500, Total: 30000, CategoryID: cat[24], CategorySource: models.CategoryByUser}}}
		cortix := models.Expense{ID: models.NewID(), InvoiceNumber: "INV-" + models.NewID().String(), IssuedAt: day(28), Total: 349900, Currency: "EUR",
			Merchant: "CORTIX DOO BEOGRAD", URL: "https://suf.purs.gov.rs/v/?vl=B",
			Items: []models.Item{{Name: "ZENSKI GRUDNJAK", Quantity: 1000, Total: 349900, CategoryID: cat[26], CategorySource: models.CategoryByShop}}}
		other := models.Expense{ID: models.NewID(), IssuedAt: day(27), Total: 100, Currency: "RSD", Merchant: "dm",
			Items: []models.Item{{Name: "JOGURT", Quantity: 1000, Total: 100}}}

		for _, x := range []struct {
			owner pgtype.UUID
			e     models.Expense
		}{{u.ID, dm}, {u.ID, market}, {u.ID, cortix}, {stranger.ID, other}} {
			for i := range x.e.Items {
				x.e.Items[i].ID = models.NewID()
			}

			if err := repo.Insert(ctx, models.Scope{UserID: x.owner, HouseholdID: x.owner}, x.e); err != nil {
				t.Fatal(err)
			}
		}

		amt := func(n models.Amount) *models.Amount { return &n }
		ids := func(list []models.Expense) []pgtype.UUID {
			out := make([]pgtype.UUID, len(list))
			for i, e := range list {
				out[i] = e.ID
			}

			return out
		}

		for name, c := range map[string]struct {
			f    models.ExpenseFilter
			want []pgtype.UUID
		}{
			"everything, newest first":   {models.ExpenseFilter{}, []pgtype.UUID{cortix.ID, dm.ID, market.ID}},
			"oldest first":               {models.ExpenseFilter{Sort: models.ItemsOldest}, []pgtype.UUID{market.ID, dm.ID, cortix.ID}},
			"largest total first":        {models.ExpenseFilter{Sort: models.ItemsTotalDesc}, []pgtype.UUID{cortix.ID, dm.ID, market.ID}},
			"smallest total first":       {models.ExpenseFilter{Sort: models.ItemsTotalAsc}, []pgtype.UUID{market.ID, dm.ID, cortix.ID}},
			"merchant, case-insensitive": {models.ExpenseFilter{Merchant: "DROGERIE"}, []pgtype.UUID{dm.ID}},
			"total between, inclusive":   {models.ExpenseFilter{MinTotal: amt(30000), MaxTotal: amt(34500)}, []pgtype.UUID{dm.ID, market.ID}},
			"dates":                      {models.ExpenseFilter{From: day(26), To: day(28)}, []pgtype.UUID{dm.ID}},
			"has an item named":          {models.ExpenseFilter{Query: "jogurt"}, []pgtype.UUID{dm.ID}},
			"has an item in a category":  {models.ExpenseFilter{CategoryIDs: []pgtype.UUID{cat[24], cat[26]}}, []pgtype.UUID{cortix.ID, market.ID}},
			"has an uncategorized item":  {models.ExpenseFilter{Uncategorized: true}, []pgtype.UUID{dm.ID}},
			"item filters on one item":   {models.ExpenseFilter{Query: "sok", CategoryIDs: []pgtype.UUID{cat[1]}}, nil},
			"combined":                   {models.ExpenseFilter{Merchant: "dm", MaxTotal: amt(40000), Query: "jogurt"}, []pgtype.UUID{dm.ID}},
		} {
			list, totals, err := repo.List(ctx, u.ID, c.f)
			total := totals.Count
			if err != nil || total != len(c.want) || !slices.Equal(ids(list), c.want) {
				t.Errorf("%s: %v (total %d), %v; want %v", name, ids(list), total, err, c.want)
			}

			// Matched is only there with item filters.
			for _, e := range list {
				if (e.Matched != nil) != c.f.ItemFilters() {
					t.Errorf("%s: %s matched %v", name, e.Merchant, e.Matched)
				}
			}
		}

		// Matched sums the items meeting every item filter: both yogurts
		// in the category, or the uncategorized juice and discount.
		for _, c := range []struct {
			f    models.ExpenseFilter
			want models.Amount
		}{
			{models.ExpenseFilter{Query: "jogurt"}, 24000},
			{models.ExpenseFilter{Query: "voćni", CategoryIDs: []pgtype.UUID{cat[1]}}, 9000},
			{models.ExpenseFilter{Uncategorized: true}, 10500},
			{models.ExpenseFilter{CategoryIDs: []pgtype.UUID{cat[1]}, Uncategorized: true}, 34500},
		} {
			list, totals, err := repo.List(ctx, u.ID, c.f)
			if err != nil || len(list) != 1 || list[0].Matched == nil || *list[0].Matched != c.want || len(list[0].Items) != 4 {
				t.Errorf("%+v: %v, %v", c.f, list, err)
			}

			// The sums add up the expense's total and its matching items.
			if len(totals.Sums) != 1 || totals.Sums[0].Count != 1 || totals.Sums[0].Total != list[0].Total ||
				totals.Sums[0].Matched == nil || *totals.Sums[0].Matched != c.want {
				t.Errorf("%+v: sums %+v", c.f, totals.Sums)
			}
		}

		// Paging with a filter: the total counts every match.
		list, totals, err := repo.List(ctx, u.ID, models.ExpenseFilter{MinTotal: amt(1), Sort: models.ItemsTotalAsc, Limit: 1, Offset: 1})
		total := totals.Count
		if err != nil || total != 3 || len(list) != 1 || list[0].ID != dm.ID {
			t.Fatalf("page: %v (total %d), %v", ids(list), total, err)
		}
	})
}

// testGTIN returns a random valid GTIN-14 in the 977 (ISSN) range, which
// no imported retail price list uses, so votes come from the test alone.
func testGTIN(t *testing.T) string {
	t.Helper()

	digits := fmt.Sprintf("0977%09d", rand.IntN(1_000_000_000))
	for check := range 10 {
		if g, ok := pricelists.NormalizeGTIN(digits + strconv.Itoa(check)); ok {
			return g
		}
	}

	t.Fatal("no check digit fits")

	return ""
}

// Registration writes three tables; a failure rolls all of them back.
func TestRegisterTransactionRollsBack(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u := models.User{ID: models.NewID(), DisplayName: "F"}
		u.Email = "f-" + u.ID.String() + "@example.com"
		boom := errors.New("boom")

		err := repositories.InTx(ctx, tx, func(inner pgx.Tx) error {
			if err := users.New(inner).Insert(ctx, u); err != nil {
				return err
			}

			if _, err := households.CreatePersonal(ctx, inner, u.ID, u.DisplayName); err != nil {
				return err
			}

			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("InTx = %v", err)
		}

		if _, err := users.New(tx).GetByID(ctx, u.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("user survived the rollback: %v", err)
		}

		// And a successful one keeps everything.
		err = repositories.InTx(ctx, tx, func(inner pgx.Tx) error {
			if err := users.New(inner).Insert(ctx, u); err != nil {
				return err
			}

			_, err := households.CreatePersonal(ctx, inner, u.ID, u.DisplayName)

			return err
		})
		if err != nil {
			t.Fatal(err)
		}

		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM categories c JOIN household_members m ON m.household_id = c.household_id WHERE m.user_id = $1`, u.ID).Scan(&n); err != nil || n != len(categories.Defaults) {
			t.Fatalf("%d default categories, %v", n, err)
		}
	})
}

func TestSettings(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := settings.New(tx)
		u := newUser(t, ctx, tx, "settings")
		phone, laptop := models.NewID(), models.NewID()

		n := byte(0)
		session := func(device pgtype.UUID) pgtype.UUID {
			n++
			h := make([]byte, 32)
			h[0], h[1] = 0xee, n
			sess := models.Session{ID: models.NewID(), UserID: u.ID, TokenHash: h, ExpiresAt: time.Now().Add(time.Hour), Verified: true, DeviceID: device}
			if err := sessions.New(tx).Insert(ctx, sess); err != nil {
				t.Fatal(err)
			}

			return sess.ID
		}

		onPhone, onLaptop := session(phone), session(laptop)

		if got, err := sessions.New(tx).Get(ctx, onPhone); err != nil || got.DeviceID != phone {
			t.Fatalf("session device: %v, %v", got.DeviceID, err)
		}

		got, err := repo.Get(ctx, onPhone)
		if err != nil || got != models.DefaultSettings() {
			t.Fatalf("defaults: %+v, %v", got, err)
		}

		tabs := [models.PhoneTabCount]string{"stats", "home", "obligations", "inbox"}
		saved, err := repo.Put(ctx, onPhone, models.Settings{FontSize: 19, ColorMode: "dark", Accent: "cyan", Theme: "ponoc", MenuIcons: true, PhoneTabs: tabs})
		if err != nil || saved.UpdatedAt.IsZero() || saved.PhoneTabs != tabs {
			t.Fatalf("Put: %+v, %v", saved, err)
		}

		// The laptop keeps its own.
		if got, _ := repo.Get(ctx, onLaptop); got != models.DefaultSettings() {
			t.Fatalf("laptop got the phone's settings: %+v", got)
		}

		// Saved without tabs (an older app): the defaults on a new device…
		if got, err := repo.Put(ctx, onLaptop, models.Settings{FontSize: 14, ColorMode: "light", Accent: "blue", Theme: "sitnis"}); err != nil || got.PhoneTabs != models.DefaultPhoneTabs {
			t.Fatalf("laptop without tabs: %+v, %v", got, err)
		}

		// Signing out and in again on the phone: a new session, same device.
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, onPhone); err != nil {
			t.Fatal(err)
		}

		again := session(phone)
		got, err = repo.Get(ctx, again)
		if err != nil || got.FontSize != 19 || got.ColorMode != "dark" || got.Accent != "cyan" || got.Theme != "ponoc" || !got.MenuIcons || got.PhoneTabs != tabs {
			t.Fatalf("same device, new session: %+v, %v", got, err)
		}

		// …and the stored ones kept on a device that has them.
		if got, err := repo.Put(ctx, again, models.Settings{FontSize: 18, ColorMode: "dark", Accent: "cyan", Theme: "ponoc"}); err != nil || got.PhoneTabs != tabs {
			t.Fatalf("phone without tabs: %+v, %v", got, err)
		}

		if got, _ := repo.Get(ctx, again); got.FontSize != 18 || got.PhoneTabs != tabs {
			t.Fatalf("phone without tabs, stored: %+v", got)
		}

		var rows int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_settings WHERE user_id = $1`, u.ID).Scan(&rows); err != nil || rows != 2 {
			t.Fatalf("rows: %d, %v", rows, err)
		}

		if _, err := repo.Put(ctx, models.NewID(), models.DefaultSettings()); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Put for an unknown session: %v", err)
		}

		// The database refuses values the API would.
		for _, bad := range []models.Settings{
			{FontSize: 30, ColorMode: "dark", Accent: "red", Theme: "sitnis"},
			{FontSize: 16, ColorMode: "sepia", Accent: "red", Theme: "sitnis"},
			{FontSize: 16, ColorMode: "dark", Accent: "gold", Theme: "sitnis"},
			{FontSize: 16, ColorMode: "dark", Accent: "red", Theme: "solarized"},
			{FontSize: 16, ColorMode: "dark", Accent: "red", Theme: "sitnis", PhoneTabs: [4]string{"home", "expenses", "search", "scan"}},
			{FontSize: 16, ColorMode: "dark", Accent: "red", Theme: "sitnis", PhoneTabs: [4]string{"home", "expenses", "search", ""}},
		} {
			_, _ = tx.Exec(ctx, "SAVEPOINT bad")
			if _, err := repo.Put(ctx, again, bad); err == nil {
				t.Fatalf("Put(%+v) succeeded", bad)
			}
			_, _ = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT bad")
		}

		// Deleting the user deletes their settings.
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.ID); err != nil {
			t.Fatal(err)
		}

		if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_settings WHERE user_id = $1`, u.ID).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("settings left behind: %d, %v", rows, err)
		}
	})
}

func TestInvites(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := invites.New(tx)
		u := newUser(t, ctx, tx, "inviter")
		code := func(i int) []byte {
			h := make([]byte, 32)
			h[0], h[1] = 0xab, byte(i)
			copy(h[2:], u.ID.Bytes[:])
			return h
		}

		var made []models.Invite
		for i := range models.InvitesPerUser {
			inv, err := repo.Create(ctx, u.ID, code(i))
			if err != nil {
				t.Fatalf("invite %d: %v", i, err)
			}
			made = append(made, inv)
		}

		if _, err := repo.Create(ctx, u.ID, code(50)); !errors.Is(err, invites.ErrExhausted) {
			t.Fatalf("11th invite: %v", err)
		}

		if left, _ := repo.Left(ctx, u.ID); left != 0 {
			t.Fatalf("left %d", left)
		}

		// Revoking an unused invite gives it back; its code stops working.
		if err := repo.Revoke(ctx, u.ID, made[0].ID); err != nil {
			t.Fatal(err)
		}

		if err := repo.Revoke(ctx, u.ID, made[0].ID); err != nil {
			t.Fatalf("revoking twice: %v", err)
		}

		if left, _ := repo.Left(ctx, u.ID); left != 1 {
			t.Fatalf("left after revoking %d", left)
		}

		if _, err := repo.Inviter(ctx, code(0)); !errors.Is(err, invites.ErrInvalid) {
			t.Fatalf("revoked code: %v", err)
		}

		if name, err := repo.Inviter(ctx, code(1)); err != nil || name != u.DisplayName {
			t.Fatalf("Inviter = %q, %v", name, err)
		}

		// Registering with code 1 uses it, in the account's transaction.
		newbie := models.User{ID: models.NewID(), DisplayName: "Novi"}
		newbie.Email = "novi-" + newbie.ID.String() + "@example.com"
		creds := models.Auth{UserID: newbie.ID, PasswordHash: make([]byte, 32), PasswordSalt: make([]byte, 16), Argon2: models.DefaultArgon2Params}
		if err := accounts.New(tx).Create(ctx, newbie, creds, code(1)); err != nil {
			t.Fatal(err)
		}

		if err := repo.Revoke(ctx, u.ID, made[1].ID); !errors.Is(err, invites.ErrUsed) {
			t.Fatalf("revoking a used invite: %v", err)
		}

		list, err := repo.List(ctx, u.ID)
		if err != nil || len(list) != models.InvitesPerUser {
			t.Fatalf("List: %d, %v", len(list), err)
		}

		statuses := map[string]int{}
		for _, i := range list {
			statuses[i.Status()]++
			if i.ID == made[1].ID && (i.UsedByName != "Novi" || i.UsedBy != newbie.ID) {
				t.Fatalf("used invite: %+v", i)
			}
		}

		if statuses["used"] != 1 || statuses["revoked"] != 1 || statuses["unused"] != 8 {
			t.Fatalf("statuses %v", statuses)
		}

		// A used, revoked or unknown code creates no account.
		for _, bad := range [][]byte{code(1), code(0), code(77)} {
			other := models.User{ID: models.NewID(), DisplayName: "X"}
			other.Email = "x-" + other.ID.String() + "@example.com"
			_, _ = tx.Exec(ctx, "SAVEPOINT bad")
			err := accounts.New(tx).Create(ctx, other, models.Auth{UserID: other.ID, PasswordHash: make([]byte, 32), PasswordSalt: make([]byte, 16), Argon2: models.DefaultArgon2Params}, bad)
			_, _ = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT bad")
			if !errors.Is(err, invites.ErrInvalid) {
				t.Fatalf("bad invite: %v", err)
			}

			if _, err := users.New(tx).GetByID(ctx, other.ID); !errors.Is(err, repositories.ErrNotFound) {
				t.Fatal("account created with a bad invite")
			}
		}

		// Someone else's invite can't be revoked; administrator invites
		// have no limit and no inviter name.
		stranger := newUser(t, ctx, tx, "stranger")
		if err := repo.Revoke(ctx, stranger.ID, made[2].ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("revoking another's invite: %v", err)
		}

		for i := range 12 {
			if _, err := repo.Create(ctx, pgtype.UUID{}, code(100+i)); err != nil {
				t.Fatalf("admin invite %d: %v", i, err)
			}
		}

		if name, err := repo.Inviter(ctx, code(100)); err != nil || name != "" {
			t.Fatalf("admin Inviter = %q, %v", name, err)
		}
	})
}

// Concurrent requests can't issue more than the limit together.
func TestInvitesConcurrent(t *testing.T) {
	url := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	u := models.User{ID: models.NewID(), DisplayName: "Concurrent"}
	u.Email = "concurrent-" + u.ID.String() + "@example.com"
	if err := users.New(pool).Insert(ctx, u); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM users WHERE id = $1`, u.ID) })

	repo := invites.New(pool)
	results := make(chan error, 25)
	for i := range 25 {
		go func() {
			h := make([]byte, 32)
			h[0], h[1] = 0xcc, byte(i)
			copy(h[2:], u.ID.Bytes[:])
			_, err := repo.Create(ctx, u.ID, h)
			results <- err
		}()
	}

	ok := 0
	for range 25 {
		switch err := <-results; {
		case err == nil:
			ok++
		case !errors.Is(err, invites.ErrExhausted):
			t.Fatal(err)
		}
	}

	if ok != models.InvitesPerUser {
		t.Fatalf("%d invites issued concurrently", ok)
	}
}

func TestDisplayNameAndPhotos(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := users.New(tx)
		u, mate, stranger := newUser(t, ctx, tx, "rename"), newUser(t, ctx, tx, "mate"), newUser(t, ctx, tx, "stranger")

		// newUser's households are named "Test <name>"; give u the default.
		if _, err := tx.Exec(ctx, `UPDATE households SET name = $2 WHERE id = $1`, u.ID, households.PersonalName("Ana")); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetDisplayName(ctx, u.ID, "Ana Marić"); err != nil {
			t.Fatal(err)
		}

		h, _ := households.New(tx).Get(ctx, u.ID)
		if h.Name != households.PersonalName("Ana Marić") {
			t.Fatalf("personal household name %q", h.Name)
		}

		// A name someone chose stays.
		if _, err := tx.Exec(ctx, `UPDATE households SET name = 'Kod kuće' WHERE id = $1`, u.ID); err != nil {
			t.Fatal(err)
		}

		if err := repo.SetDisplayName(ctx, u.ID, "Ana"); err != nil {
			t.Fatal(err)
		}

		if h, _ := households.New(tx).Get(ctx, u.ID); h.Name != "Kod kuće" {
			t.Fatalf("chosen name replaced: %q", h.Name)
		}

		if err := repo.SetDisplayName(ctx, models.NewID(), "X"); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown user: %v", err)
		}

		// Photos: visible to oneself and household members only.
		if _, err := repo.SetPhotoKey(ctx, u.ID, "users/x/photo-1.jpg"); err != nil {
			t.Fatal(err)
		}

		if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $2 WHERE user_id = $1`, mate.ID, u.ID); err != nil {
			t.Fatal(err)
		}

		for _, viewer := range []pgtype.UUID{u.ID, mate.ID} {
			if key, err := repo.VisiblePhotoKey(ctx, u.ID, viewer); err != nil || key != "users/x/photo-1.jpg" {
				t.Fatalf("visible to %v: %q, %v", viewer, key, err)
			}
		}

		if _, err := repo.VisiblePhotoKey(ctx, u.ID, stranger.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("stranger saw the photo: %v", err)
		}

		if key, err := repo.VisiblePhotoKey(ctx, mate.ID, u.ID); err != nil || key != "" {
			t.Fatalf("member without a photo: %q, %v", key, err)
		}

		h, _ = households.New(tx).Get(ctx, u.ID)
		for _, m := range h.Members {
			if m.UserID == u.ID && models.PhotoVersion(m.PhotoKey) != "1" {
				t.Fatalf("member photo %q", m.PhotoKey)
			}
		}
	})
}

func TestStats(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		u, mate, other := newUser(t, ctx, tx, "stats"), newUser(t, ctx, tx, "stats-mate"), newUser(t, ctx, tx, "stats-other")
		if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $2 WHERE user_id = $1`, mate.ID, u.ID); err != nil {
			t.Fatal(err)
		}

		food, drinks := models.NewID(), models.NewID()
		for id, name := range map[pgtype.UUID]string{food: "Hrana", drinks: "Piće"} {
			if _, err := tx.Exec(ctx, `INSERT INTO categories (id, household_id, name, group_id) VALUES ($1, $2, $3, (SELECT id FROM category_groups WHERE household_id = $2 AND code = 13))`, id, u.ID, name); err != nil {
				t.Fatal(err)
			}
		}

		at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
		expense := func(owner, household pgtype.UUID, when time.Time, total int64, cur, taxID, merchant string, items ...[2]any) {
			id := models.NewID()
			var tax any
			if taxID != "" {
				tax = taxID
			}
			if _, err := tx.Exec(ctx, `INSERT INTO expenses (id, owner_id, household_id, issued_at, total, currency, tax_id, merchant) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				id, owner, household, when, total, cur, tax, merchant); err != nil {
				t.Fatal(err)
			}
			for i, it := range items {
				var cat any
				if c, ok := it[0].(pgtype.UUID); ok {
					cat = c
				}
				if _, err := tx.Exec(ctx, `INSERT INTO expense_items (expense_id, owner_id, household_id, category_id, name, quantity, total) VALUES ($1, $2, $3, $4, $5, 1000, $6)`,
					id, owner, household, cat, fmt.Sprint("item ", i), it[1]); err != nil {
					t.Fatal(err)
				}
			}
		}

		// In the household, in December:
		expense(u.ID, u.ID, at(1, 10), 50000, "RSD", "100", "Maxi", [2]any{food, int64(30000)}, [2]any{drinks, int64(20000)})
		expense(mate.ID, u.ID, at(1, 20), 20000, "RSD", "100", "MAXI DOO", [2]any{nil, int64(20000)}) // same PIB, uncategorized item
		expense(u.ID, u.ID, at(8, 9), 1500, "EUR", "", "Kiosk", [2]any{food, int64(1000)})            // items cover 10 of 15 EUR
		expense(u.ID, u.ID, at(9, 9), 7000, "RSD", "", "pijaca")                                      // no items yet
		expense(u.ID, u.ID, at(10, 9), -5000, "RSD", "100", "Maxi", [2]any{food, int64(-5000)})       // a refund
		expense(u.ID, u.ID, at(1, 9), 99900, "RSD", "", "Pijaca")                                     // same name as pijaca, other case
		// Outside: November, and another household.
		expense(u.ID, u.ID, time.Date(2026, 11, 30, 22, 59, 0, 0, time.UTC), 1, "RSD", "", "late")
		expense(other.ID, other.ID, at(2, 9), 77777, "RSD", "", "Other")

		repo := stats.New(tx)
		f := stats.Filter{HouseholdID: u.ID, From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}

		days, err := repo.Totals(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		// Per currency and day (in Belgrade), the count on the first day.
		var totals []stats.CurrencyTotal
		for _, d := range days {
			if n := len(totals); n > 0 && totals[n-1].Currency == d.Currency {
				totals[n-1].Total += d.Total
				totals[n-1].Count += d.Count
				continue
			}
			if d.Count == 0 {
				t.Fatalf("no count on the first day: %+v", days)
			}
			totals = append(totals, stats.CurrencyTotal{Currency: d.Currency, Total: d.Total, Count: d.Count})
		}
		if len(totals) != 2 || totals[0] != (stats.CurrencyTotal{Currency: "EUR", Total: 1500, Count: 1}) ||
			totals[1] != (stats.CurrencyTotal{Currency: "RSD", Total: 50000 + 20000 + 7000 - 5000 + 99900, Count: 5}) {
			t.Fatalf("totals %+v", totals)
		}
		if d := days[0].Day; !d.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("EUR spent on %v", d)
		}

		cats, err := repo.Categories(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		sum := map[string]int64{}
		for _, c := range cats {
			key := c.Currency + ":" + c.Name
			got[key] += c.Total
			sum[c.Currency] += c.Total
		}
		want := map[string]int64{
			"RSD:Hrana": 30000 - 5000, "RSD:Piće": 20000, "RSD:": 20000 + 7000 + 99900,
			"EUR:Hrana": 1000, "EUR:": 500,
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("category %s = %d, want %d (all %v)", k, got[k], v, got)
			}
		}
		if sum["RSD"] != totals[1].Total || sum["EUR"] != totals[0].Total {
			t.Fatalf("categories don't add up to totals: %v", sum)
		}

		// Each category comes with its group; uncategorized spending with none.
		for _, c := range cats {
			if c.Category.Valid != c.Group.Valid || (c.Group.Valid && c.GroupName != "Ostalo") {
				t.Fatalf("group of %+v", c)
			}
		}

		buckets, err := repo.Buckets(ctx, f, "week", "Europe/Belgrade")
		if err != nil {
			t.Fatal(err)
		}
		weeks := map[string]int64{}
		for _, b := range buckets {
			weeks[b.Start.Format(time.DateOnly)+":"+b.Currency] += b.Total
		}
		if weeks["2026-11-30:RSD"] != 50000+20000+99900 || weeks["2026-12-07:RSD"] != 7000-5000 || weeks["2026-12-07:EUR"] != 1500 {
			t.Fatalf("weeks %v", weeks)
		}

		if _, err := repo.Buckets(ctx, f, "year; DROP TABLE users", "Europe/Belgrade"); err == nil {
			t.Fatal("unknown bucket accepted")
		}

		perDay, err := repo.Merchants(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		// Per day; added up per merchant, the count is the first day's.
		byKey := map[string]stats.MerchantTotal{}
		for _, m := range perDay {
			k := m.TaxID + "|" + strings.ToLower(m.Name) + "|" + m.Currency
			x := byKey[k]
			x.TaxID, x.Name, x.Currency, x.Total, x.Count = m.TaxID, m.Name, m.Currency, x.Total+m.Total, x.Count+m.Count
			byKey[k] = x
		}
		var merchants []stats.MerchantTotal
		for _, m := range byKey {
			merchants = append(merchants, m)
		}
		if len(merchants) != 3 {
			t.Fatalf("merchants %+v", merchants)
		}
		for _, m := range merchants {
			switch {
			case m.TaxID == "100":
				if m.Total != 50000+20000-5000 || m.Count != 3 {
					t.Fatalf("by PIB: %+v", m)
				}
			case strings.EqualFold(m.Name, "pijaca"):
				if m.Total != 7000+99900 || m.Count != 2 {
					t.Fatalf("by name: %+v", m)
				}
			}
		}

		members, err := repo.Members(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		byMember := map[pgtype.UUID]int64{}
		for _, m := range members {
			if m.Currency == "RSD" {
				byMember[m.Owner] += m.Total
			}
		}
		if byMember[mate.ID] != 20000 || byMember[u.ID] != 50000+7000-5000+99900 {
			t.Fatalf("members %v", byMember)
		}

		// The top 2 item lines per currency; refunds aren't purchases.
		top, err := repo.TopItems(ctx, f, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(top) != 3 || top[0].Currency != "EUR" || top[0].Total != 1000 || top[0].Merchant != "Kiosk" || top[0].Quantity != 1000*1000 ||
			top[1].Currency != "RSD" || top[1].Total != 30000 || top[1].Name != "item 0" || !top[1].ExpenseID.Valid ||
			top[2].Total != 20000 {
			t.Fatalf("top items %+v", top)
		}

		// One member only.
		f.Owner = mate.ID
		if totals, _ := repo.Totals(ctx, f); len(totals) != 1 || totals[0].Total != 20000 || totals[0].Count != 1 {
			t.Fatalf("owner filter %+v", totals)
		}

		if top, _ := repo.TopItems(ctx, f, 5); len(top) != 1 || top[0].Total != 20000 || top[0].Merchant != "MAXI DOO" {
			t.Fatalf("owner's top items %+v", top)
		}

		if n, _ := repo.MemberCount(ctx, u.ID); n != 2 {
			t.Fatalf("members %d", n)
		}
	})
}

func TestRates(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := ratesrepo.New(tx)
		day := func(d int) time.Time { return time.Date(2099, 1, d, 0, 0, 0, 0, time.UTC) }
		list := func(no, d int, eur string) models.RateList {
			r, _ := new(big.Rat).SetString(eur)
			return models.RateList{No: no, Date: day(d), Rates: map[string]models.Rate{"EUR": {Unit: 1, Middle: r}, "HUF": {Unit: 100, Middle: big.NewRat(318671, 10000)}}}
		}

		if err := repo.Save(ctx, list(1, 5, "117.65"), time.Time{}, true); err != nil {
			t.Fatal(err)
		}
		// The same date again replaces it.
		if err := repo.Save(ctx, list(2, 5, "117.123456"), time.Time{}, true); err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, list(3, 8, "118"), time.Time{}, true); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Latest(ctx, day(7)) // a weekend: the 5th is in effect
		if err != nil || got.No != 2 || got.Rates["EUR"].Middle.FloatString(6) != "117.123456" || got.Rates["HUF"].Unit != 100 {
			t.Fatalf("Latest(7) = %d %v %v", got.No, got.Rates["EUR"].Middle, err)
		}

		if got, _ := repo.Latest(ctx, day(9)); got.No != 3 {
			t.Fatalf("Latest(9) = %d", got.No)
		}

		// Saving records when: a restart doesn't fetch again that day.
		if at, err := repo.LastFetched(ctx); err != nil || time.Since(at) > time.Minute || time.Since(at) < -time.Minute {
			t.Fatalf("LastFetched = %v, %v", at, err)
		}

		if got, err := repo.Earliest(ctx); err != nil || got.Date.After(day(5)) {
			t.Fatalf("Earliest = %v, %v", got.Date, err)
		}

		// Days with spending whose list isn't known: an expense on the 6th
		// and an installment due on the 10th (Belgrade days); the 8th has
		// its own list, and today and later wait.
		u := newUser(t, ctx, tx, "rates-days")
		e := models.Expense{ID: models.NewID(), IssuedAt: time.Date(2099, 1, 5, 23, 30, 0, 0, time.UTC), Currency: "USD", Merchant: "x", Total: 1000}
		xs := expenses.New(tx)
		if err := xs.Insert(ctx, sc(u), e); err != nil {
			t.Fatal(err)
		}
		if err := xs.SetPlan(ctx, u.ID, e.ID, models.Plan{Method: plan.MethodCard, Installments: installments(day(8), day(10), day(20))}); err != nil {
			t.Fatal(err)
		}

		uncovered := func() []time.Time {
			t.Helper()
			all, err := repo.Uncovered(ctx, day(15), 10000)
			if err != nil {
				t.Fatal(err)
			}
			var out []time.Time
			for _, d := range all {
				if d.Year() == 2099 {
					out = append(out, d)
				}
			}
			return out
		}
		if got := uncovered(); !slices.Equal(got, []time.Time{day(10), day(6)}) {
			t.Fatalf("Uncovered = %v", got)
		}

		// The 10th asked for, a past day (a backfill): the NBS answered
		// with the 8th's list. It isn't the daily fetch: LastFetched stays.
		before, _ := repo.LastFetched(ctx)
		if err := repo.Save(ctx, list(3, 8, "118"), day(10), false); err != nil {
			t.Fatal(err)
		}
		if err := repo.Save(ctx, list(4, 9, "119"), day(9), false); err != nil {
			t.Fatal(err)
		}
		if after, err := repo.LastFetched(ctx); err != nil || !after.Equal(before) {
			t.Fatalf("LastFetched after a backfill = %v, was %v (%v)", after, before, err)
		}
		if got := uncovered(); !slices.Equal(got, []time.Time{day(6)}) {
			t.Fatalf("Uncovered after the 10th = %v", got)
		}
	})
}

func TestDeleteExpiredSessions(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := sessions.New(tx)
		u := newUser(t, ctx, tx, "purge")
		hash := func(b byte) []byte { h := make([]byte, 32); h[0], h[1] = 0xdd, b; copy(h[2:], u.ID.Bytes[:]); return h }

		live := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(1), ExpiresAt: time.Now().Add(time.Hour), Verified: true}
		gone := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(2), ExpiresAt: time.Now().Add(-time.Minute), Verified: true}
		pending := models.Session{ID: models.NewID(), DeviceID: models.NewID(), UserID: u.ID, TokenHash: hash(3), ExpiresAt: time.Now().Add(-time.Second)}
		for _, s := range []models.Session{live, gone, pending} {
			if err := repo.Insert(ctx, s); err != nil {
				t.Fatal(err)
			}
		}

		var before int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE expires_at <= now()`).Scan(&before); err != nil {
			t.Fatal(err)
		}

		n, err := repo.DeleteExpired(ctx)
		if err != nil || n != before || n < 2 {
			t.Fatalf("DeleteExpired = %d, %v (expired before: %d)", n, err, before)
		}

		if _, err := repo.Get(ctx, live.ID); err != nil {
			t.Fatalf("live session deleted: %v", err)
		}

		for _, id := range []pgtype.UUID{gone.ID, pending.ID} {
			if _, err := repo.Get(ctx, id); !errors.Is(err, repositories.ErrNotFound) {
				t.Fatalf("expired session kept: %v", err)
			}
		}
	})
}

func TestCategoryGroups(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := categories.New(tx)
		u, other := newUser(t, ctx, tx, "groups"), newUser(t, ctx, tx, "groups-other")
		for _, id := range []pgtype.UUID{u.ID, other.ID} {
			if err := repo.InsertDefaults(ctx, id); err != nil {
				t.Fatal(err)
			}
		}

		groups, err := repo.Groups(ctx, u.ID)
		if err != nil || len(groups) != len(taxonomy.Groups) || groups[0].Code != 1 || groups[len(groups)-1].Code != taxonomy.Other {
			t.Fatalf("Groups = %+v, %v", groups, err)
		}
		byCode := map[int]models.CategoryGroup{}
		for _, g := range groups {
			byCode[g.Code] = g
		}

		// The defaults are in their groups.
		list, _ := repo.List(ctx, u.ID)
		find := func(name string) models.Category {
			list, _ := repo.List(ctx, u.ID)
			for _, c := range list {
				if c.Name == name {
					return c
				}
			}
			t.Fatalf("no category %q", name)
			return models.Category{}
		}
		for _, c := range list {
			if want := byCode[taxonomy.GroupOf(c.Code)].ID; c.GroupID != want {
				t.Fatalf("%q (code %d) is in %v, want group %d", c.Name, c.Code, c.GroupID, taxonomy.GroupOf(c.Code))
			}
		}

		// A new category goes in Ostalo, or the group asked for.
		pets, err := repo.Create(ctx, u.ID, "Mačke", pgtype.UUID{})
		if err != nil || pets.GroupID != byCode[taxonomy.Other].ID {
			t.Fatalf("Create = %+v, %v", pets, err)
		}
		car, err := repo.Create(ctx, u.ID, "Auto", byCode[10].ID)
		if err != nil || car.GroupID != byCode[10].ID {
			t.Fatalf("Create in Prevoz = %+v, %v", car, err)
		}
		theirs, _ := repo.Groups(ctx, other.ID)
		if _, err := repo.Create(ctx, u.ID, "Tuđe", theirs[0].ID); !errors.Is(err, categories.ErrGroupNotFound) {
			t.Fatalf("Create in another household's group = %v", err)
		}

		// Groups: added, unique ignoring case, renamed.
		mine, err := repo.CreateGroup(ctx, u.ID, "Vozila")
		if err != nil || mine.Code != 0 {
			t.Fatalf("CreateGroup = %+v, %v", mine, err)
		}
		for _, name := range []string{"vozila", "PREVOZ"} {
			if _, err := repo.CreateGroup(ctx, u.ID, name); !errors.Is(err, categories.ErrGroupNameTaken) {
				t.Fatalf("CreateGroup(%q) = %v", name, err)
			}
		}
		if _, err := repo.CreateGroup(ctx, other.ID, "Vozila"); err != nil {
			t.Fatal(err)
		}
		if err := repo.RenameGroup(ctx, u.ID, byCode[5].ID, "Životinje"); err != nil {
			t.Fatal(err)
		}
		if err := repo.RenameGroup(ctx, u.ID, mine.ID, "prevoz"); !errors.Is(err, categories.ErrGroupNameTaken) {
			t.Fatalf("RenameGroup to a taken name = %v", err)
		}
		if err := repo.RenameGroup(ctx, other.ID, mine.ID, "Tuđe"); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("RenameGroup another household's = %v", err)
		}

		// Any category moves, defaults included; only into the household's groups.
		dairy := find("Mleko, mlečni i mešoviti proizvodi, jaja")
		for _, c := range []models.Category{car, dairy, pets} {
			if err := repo.Move(ctx, u.ID, c.ID, mine.ID); err != nil {
				t.Fatal(err)
			}
		}
		if err := repo.Move(ctx, u.ID, car.ID, theirs[0].ID); !errors.Is(err, categories.ErrGroupNotFound) {
			t.Fatalf("Move into another household's group = %v", err)
		}
		if err := repo.Move(ctx, other.ID, car.ID, theirs[0].ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("Move another household's category = %v", err)
		}
		if find("Auto").GroupID != mine.ID || find(dairy.Name).GroupID != mine.ID {
			t.Fatal("not moved")
		}

		// Deleting a group moves its categories to Ostalo; Ostalo stays.
		if err := repo.DeleteGroup(ctx, u.ID, byCode[taxonomy.Other].ID); !errors.Is(err, categories.ErrGroupDefault) {
			t.Fatalf("DeleteGroup(Ostalo) = %v", err)
		}
		if err := repo.DeleteGroup(ctx, other.ID, mine.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("DeleteGroup another household's = %v", err)
		}
		if err := repo.DeleteGroup(ctx, u.ID, mine.ID); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Auto", "Mačke", dairy.Name} {
			if find(name).GroupID != byCode[taxonomy.Other].ID {
				t.Fatalf("%q isn't in Ostalo", name)
			}
		}

		// A default group can be deleted too.
		if err := repo.DeleteGroup(ctx, u.ID, byCode[1].ID); err != nil {
			t.Fatal(err)
		}
		if groups, _ := repo.Groups(ctx, u.ID); len(groups) != len(taxonomy.Groups)-1 {
			t.Fatalf("%d groups left", len(groups))
		}
	})
}

// Joining a household takes the categories' groups along: by code, else
// by name, else Ostalo.
func TestJoinKeepsGroups(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		cats := categories.New(tx)
		host, guest := newUser(t, ctx, tx, "join-host"), newUser(t, ctx, tx, "join-guest")
		for _, id := range []pgtype.UUID{host.ID, guest.ID} {
			if err := cats.InsertDefaults(ctx, id); err != nil {
				t.Fatal(err)
			}
		}

		groupsOf := func(h pgtype.UUID) map[string]pgtype.UUID {
			list, _ := cats.Groups(ctx, h)
			out := map[string]pgtype.UUID{}
			for _, g := range list {
				out[g.Name] = g.ID
			}
			return out
		}

		// The host has "Vozila" and "Životinje" groups; the guest has
		// "Vozila" and "Sport", and calls Ljubimci "Životinje" (the code
		// wins over the name).
		for _, name := range []string{"Vozila", "Životinje"} {
			if _, err := cats.CreateGroup(ctx, host.ID, name); err != nil {
				t.Fatal(err)
			}
		}
		vozila, _ := cats.CreateGroup(ctx, guest.ID, "Vozila")
		sport, _ := cats.CreateGroup(ctx, guest.ID, "Sport")
		gg := groupsOf(guest.ID)
		if err := cats.RenameGroup(ctx, guest.ID, gg["Ljubimci"], "Životinje"); err != nil {
			t.Fatal(err)
		}
		auto, _ := cats.Create(ctx, guest.ID, "Auto", vozila.ID)
		bike, _ := cats.Create(ctx, guest.ID, "Bicikl", sport.ID)
		cat, _ := cats.Create(ctx, guest.ID, "Mačke", gg["Ljubimci"]) // now Životinje

		e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 300, Currency: "RSD", Merchant: "x"}
		for _, c := range []models.Category{auto, bike, cat} {
			e.Items = append(e.Items, models.Item{ID: models.NewID(), Name: c.Name, Quantity: 1000, Total: 100, CategoryID: c.ID, CategorySource: models.CategoryByUser})
		}
		if err := expenses.New(tx).Insert(ctx, sc(guest), e); err != nil {
			t.Fatal(err)
		}

		// Receipts without items, one in each of those groups.
		lost := map[string]pgtype.UUID{}
		for name, g := range map[string]pgtype.UUID{"Vozila": vozila.ID, "Sport": sport.ID, "Životinje": gg["Ljubimci"]} {
			x := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 100, Currency: "RSD", Merchant: name, GroupID: g}
			if err := expenses.New(tx).Insert(ctx, sc(guest), x); err != nil {
				t.Fatal(err)
			}
			lost[name] = x.ID
		}

		code := []byte("join-keeps-groups-0123456789abcd")
		hh := households.New(tx)
		if err := hh.CreateInvite(ctx, host.ID, host.ID, code, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := hh.Join(ctx, guest.ID, code); err != nil {
			t.Fatal(err)
		}

		hg := groupsOf(host.ID)
		list, _ := cats.List(ctx, host.ID)
		got := map[string]pgtype.UUID{}
		for _, c := range list {
			got[c.Name] = c.GroupID
		}
		if got["Auto"] != hg["Vozila"] || got["Bicikl"] != hg["Ostalo"] || got["Mačke"] != hg["Ljubimci"] {
			t.Fatalf("groups after joining: Auto %v, Bicikl %v, Mačke %v; host's %v", got["Auto"], got["Bicikl"], got["Mačke"], hg)
		}

		// The same code, else the same name, else Ostalo.
		for name, want := range map[string]string{"Vozila": "Vozila", "Sport": "Ostalo", "Životinje": "Ljubimci"} {
			if x, _ := expenses.New(tx).Get(ctx, host.ID, lost[name]); x.GroupID != hg[want] {
				t.Errorf("receipt in %s after joining: group %v, want %s %v", name, x.GroupID, want, hg[want])
			}
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatalf("constraints after joining: %v", err)
		}
	})
}

// A product put in the same category on two receipt items is learned;
// the latest choice decides, a cleared or deleted category stops
// counting, and households don't share what they learned.
func TestLearnedChoices(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		cats, items, repo := categories.New(tx), expenses.New(tx), choices.New(tx)
		u, other := newUser(t, ctx, tx, "learn"), newUser(t, ctx, tx, "learn-other")
		for _, id := range []pgtype.UUID{u.ID, other.ID} {
			if err := cats.InsertDefaults(ctx, id); err != nil {
				t.Fatal(err)
			}
		}

		byCode, _ := cats.ByCode(ctx, u.ID)
		dairy := byCode[1]
		sweets, err := cats.Create(ctx, u.ID, "Slatkiši", pgtype.UUID{})
		if err != nil {
			t.Fatal(err)
		}

		n := 0
		key := func(name string) string { return productname.Normalize(name).Key }
		// item stores a receipt with one item, categorized by the member
		// when category is valid, its choice recorded.
		item := func(owner models.User, name, gtin string, category pgtype.UUID) pgtype.UUID {
			n++
			it := models.Item{ID: models.NewID(), Name: name, GTIN: gtin, Quantity: 1000, Total: 100}
			e := models.Expense{ID: models.NewID(), InvoiceNumber: fmt.Sprint("LEARN-", n), IssuedAt: time.Now(), Total: 100,
				Currency: "RSD", Merchant: "Maxi", Items: []models.Item{it}}
			if err := items.Insert(ctx, sc(owner), e); err != nil {
				t.Fatal(err)
			}
			if category.Valid {
				if err := items.SetItemCategory(ctx, owner.ID, it.ID, category); err != nil {
					t.Fatal(err)
				}
				if err := repo.Record(ctx, it.ID, key(name)); err != nil {
					t.Fatal(err)
				}
			}
			return it.ID
		}

		learned := func(h pgtype.UUID, gtin, name string) (pgtype.UUID, pgtype.UUID) {
			t.Helper()
			byGTIN, byName, err := repo.Learned(ctx, h, []string{gtin}, []string{key(name)})
			if err != nil {
				t.Fatal(err)
			}
			return byGTIN[gtin], byName[key(name)]
		}

		const gtin = "08600000000017"
		first := item(u, "JOGURT MOJA KRAVICA 1L", gtin, sweets.ID)
		if g, n := learned(u.ID, gtin, "jogurt moja kravica"); g.Valid || n.Valid {
			t.Fatal("learned from one choice")
		}

		// Choosing again on the same item counts once.
		if err := repo.Record(ctx, first, key("JOGURT MOJA KRAVICA 1L")); err != nil {
			t.Fatal(err)
		}
		if g, _ := learned(u.ID, gtin, "jogurt moja kravica"); g.Valid {
			t.Fatal("one item counted twice")
		}

		item(u, "Jogurt Moja Kravica", gtin, sweets.ID)
		if g, n := learned(u.ID, gtin, "jogurt moja kravica"); g != sweets.ID || n != sweets.ID {
			t.Fatalf("after two choices: %v %v", g, n)
		}

		// Another household learned nothing.
		if g, n := learned(other.ID, gtin, "jogurt moja kravica"); g.Valid || n.Valid {
			t.Fatal("another household's choices counted")
		}

		// A contrary choice cancels the rule until it is repeated.
		third := item(u, "JOGURT MOJA KRAVICA", gtin, dairy)
		if g, n := learned(u.ID, gtin, "jogurt moja kravica"); g.Valid || n.Valid {
			t.Fatalf("still learned after a contrary choice: %v %v", g, n)
		}
		fourth := item(u, "JOGURT MOJA KRAVICA", "", dairy)
		if g, n := learned(u.ID, gtin, "jogurt moja kravica"); g.Valid || n != dairy {
			t.Fatalf("after two contrary choices: barcode %v, name %v", g, n)
		}

		// Clearing an item's category withdraws its choice.
		if err := items.SetItemCategory(ctx, u.ID, fourth, pgtype.UUID{}); err != nil {
			t.Fatal(err)
		}
		if err := repo.Forget(ctx, fourth); err != nil {
			t.Fatal(err)
		}
		if _, n := learned(u.ID, gtin, "jogurt moja kravica"); n.Valid {
			t.Fatalf("a cleared choice counted: %v", n)
		}
		_ = third

		// Similar names: two choices on near names teach a third.
		item(u, "COKOLADA MILKA ALPINE MILK 100G", "", sweets.ID)
		item(u, "COKOLADA MILKA ALPINE MILK 80G", "", sweets.ID)
		similar, err := repo.LearnedSimilar(ctx, u.ID, []string{key("COKOLADA MILKA ALPINE MILK LESNIK")})
		if err != nil || similar[key("COKOLADA MILKA ALPINE MILK LESNIK")] != sweets.ID {
			t.Fatalf("similar: %v, %v", similar, err)
		}
		if other, _ := repo.LearnedSimilar(ctx, other.ID, []string{key("COKOLADA MILKA ALPINE MILK LESNIK")}); len(other) != 0 {
			t.Fatalf("another household's similar: %v", other)
		}

		// A deleted category's choices stop counting.
		if err := cats.Delete(ctx, u.ID, sweets.ID); err != nil {
			t.Fatal(err)
		}
		if similar, _ := repo.LearnedSimilar(ctx, u.ID, []string{key("COKOLADA MILKA ALPINE MILK LESNIK")}); len(similar) != 0 {
			t.Fatalf("a deleted category is learned: %v", similar)
		}

		// Choices made before they were kept are filled in, once.
		a, b := item(u, "KEKS PLAZMA 300G", "", pgtype.UUID{}), item(u, "KEKS PLAZMA", "", pgtype.UUID{})
		for _, id := range []pgtype.UUID{a, b} {
			if err := items.SetItemCategory(ctx, u.ID, id, dairy); err != nil {
				t.Fatal(err)
			}
		}
		normalize := func(name string) string { return productname.Normalize(name).Key }
		if n, err := repo.Backfill(ctx, normalize); err != nil || n < 2 {
			t.Fatalf("Backfill = %d, %v", n, err)
		}
		if n, err := repo.Backfill(ctx, normalize); err != nil || n != 0 {
			t.Fatalf("Backfill again = %d, %v", n, err)
		}
		if _, n := learned(u.ID, "", "keks plazma"); n != dairy {
			t.Fatalf("not learned after the backfill: %v", n)
		}
	})
}

// The household sweep after a choice moves its matching automatic items
// to the learned category, and back when the choices change.
func TestRelearn(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		cats, items, repo := categories.New(tx), expenses.New(tx), choices.New(tx)
		u := newUser(t, ctx, tx, "relearn")
		if err := cats.InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		byCode, _ := cats.ByCode(ctx, u.ID)
		sweets, _ := cats.Create(ctx, u.ID, "Slatkiši", pgtype.UUID{})

		var ids []pgtype.UUID
		for i := range 3 {
			it := models.Item{ID: models.NewID(), Name: "JOGURT MOJA KRAVICA", Quantity: 1000, Total: 100,
				CategoryID: byCode[1], CategorySource: models.CategoryByPriceList}
			e := models.Expense{ID: models.NewID(), InvoiceNumber: fmt.Sprint("RELEARN-", i), IssuedAt: time.Now(), Total: 100,
				Currency: "RSD", Merchant: "Maxi", Items: []models.Item{it}}
			if err := items.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, it.ID)
		}

		c := categorize.New(fakePriceList{"jogurt moja kravica": 1}, repo, cats, items, nil)
		source := func(id pgtype.UUID) (pgtype.UUID, string) {
			var cat pgtype.UUID
			var src string
			if err := tx.QueryRow(ctx, `SELECT category_id, COALESCE(category_source, '') FROM expense_items WHERE id = $1`, id).Scan(&cat, &src); err != nil {
				t.Fatal(err)
			}
			return cat, src
		}

		for _, id := range ids[:2] {
			if err := items.SetItemCategory(ctx, u.ID, id, sweets.ID); err != nil {
				t.Fatal(err)
			}
			if err := repo.Record(ctx, id, "jogurt moja kravica"); err != nil {
				t.Fatal(err)
			}
		}

		if n, err := c.SweepHousehold(ctx, u.ID); err != nil || n != 1 {
			t.Fatalf("SweepHousehold = %d, %v", n, err)
		}
		if cat, src := source(ids[2]); cat != sweets.ID || src != "learned" {
			t.Fatalf("third item: %v %q", cat, src)
		}

		// A contrary choice: the learned item goes back to the price list.
		if err := items.SetItemCategory(ctx, u.ID, ids[1], byCode[1]); err != nil {
			t.Fatal(err)
		}
		if err := repo.Record(ctx, ids[1], "jogurt moja kravica"); err != nil {
			t.Fatal(err)
		}
		if _, err := c.SweepHousehold(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		if cat, src := source(ids[2]); cat != byCode[1] || src != "price_list" {
			t.Fatalf("third item after a contrary choice: %v %q", cat, src)
		}
	})
}

// fakePriceList knows product codes by exact name.
type fakePriceList map[string]int

func (f fakePriceList) Codes(_ context.Context, _, names []string) (map[string]int, map[string]int, error) {
	out := map[string]int{}
	for _, n := range names {
		if c, ok := f[n]; ok {
			out[n] = c
		}
	}
	return map[string]int{}, out, nil
}

func (f fakePriceList) SimilarCodes(context.Context, []string) (map[string]int, error) {
	return map[string]int{}, nil
}

// A receipt without items (a lost one, entered by its total) is listed as
// one item row, counts in its group, and moves with group changes.
func TestWholeBills(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		cats, repo := categories.New(tx), expenses.New(tx)
		u := newUser(t, ctx, tx, "whole-bills")
		if err := cats.InsertDefaults(ctx, u.ID); err != nil {
			t.Fatal(err)
		}

		byCode, _ := cats.ByCode(ctx, u.ID)
		list, _ := cats.List(ctx, u.ID)
		groupOf := map[pgtype.UUID]pgtype.UUID{}
		for _, c := range list {
			groupOf[c.ID] = c.GroupID
		}

		dairy := byCode[1]
		food := groupOf[dairy]
		day := func(d int) time.Time { return time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC) }

		shop := models.Expense{ID: models.NewID(), IssuedAt: day(2), Total: 30000, Currency: "RSD", Merchant: "Maxi",
			Items: []models.Item{
				{ID: models.NewID(), Name: "Jogurt", Quantity: 1000, Total: 20000, CategoryID: dairy, CategorySource: models.CategoryByUser},
				{ID: models.NewID(), Name: "Kesa", Quantity: 1000, Total: 10000},
			}}
		lost := models.Expense{ID: models.NewID(), IssuedAt: day(3), Total: 50000, Currency: "RSD", Merchant: "Lidl", GroupID: food}
		unsorted := models.Expense{ID: models.NewID(), IssuedAt: day(4), Total: 7000, Currency: "RSD", Merchant: "Pijaca"}
		pending := models.Expense{ID: models.NewID(), InvoiceNumber: "INV-" + models.NewID().String(), IssuedAt: day(5), Total: 9900,
			Currency: "RSD", Merchant: "", URL: "https://suf.purs.gov.rs/v/?vl=W"}
		// A group with items is dropped: the items say what it was.
		withItems := models.Expense{ID: models.NewID(), IssuedAt: day(6), Total: 100, Currency: "RSD", Merchant: "x", GroupID: food,
			Items: []models.Item{{ID: models.NewID(), Name: "x", Quantity: 1000, Total: 100}}}
		for _, e := range []models.Expense{shop, lost, unsorted, pending, withItems} {
			if err := repo.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}
		}

		if got, _ := repo.Get(ctx, u.ID, lost.ID); got.GroupID != food {
			t.Fatalf("lost receipt's group %v, want %v", got.GroupID, food)
		}
		if got, _ := repo.Get(ctx, u.ID, withItems.ID); got.GroupID.Valid {
			t.Fatalf("an expense with items has group %v", got.GroupID)
		}

		// Items: one row for each receipt without items, its whole total.
		items := func(f models.ItemFilter) map[string]models.ListedItem {
			t.Helper()
			list, totals, err := repo.ListItems(ctx, u.ID, f, 0, 0)
			if err != nil || totals.Count != len(list) {
				t.Fatalf("%+v: %v (count %d), %v", f, list, totals.Count, err)
			}

			out := map[string]models.ListedItem{}
			for _, it := range list {
				key := it.Name
				if it.Missing {
					key = "missing " + it.Merchant.Name
				}
				out[key] = it
			}

			return out
		}

		all := items(models.ItemFilter{})
		if len(all) != 6 {
			t.Fatalf("all rows: %v", slices.Collect(maps.Keys(all)))
		}
		if m := all["missing Lidl"]; m.ExpenseID != lost.ID || m.ID != lost.ID || m.Total != 50000 || m.GroupID != food ||
			m.GroupName != "Namirnice" || m.CategoryID.Valid || m.Name != "" {
			t.Fatalf("lost receipt's row %+v", m)
		}
		if _, err := repo.GetItem(ctx, u.ID, lost.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("GetItem(receipt without items) = %v", err)
		}

		keys := func(m map[string]models.ListedItem) []string {
			out := slices.Collect(maps.Keys(m))
			slices.Sort(out)
			return out
		}
		for name, c := range map[string]struct {
			f    models.ItemFilter
			want []string
		}{
			"group":         {models.ItemFilter{GroupIDs: []pgtype.UUID{food}}, []string{"Jogurt", "missing Lidl"}},
			"category":      {models.ItemFilter{CategoryIDs: []pgtype.UUID{dairy}}, []string{"Jogurt"}},
			"uncategorized": {models.ItemFilter{Uncategorized: true}, []string{"Kesa", "missing ", "missing Pijaca", "x"}},
			"group or none": {models.ItemFilter{GroupIDs: []pgtype.UUID{food}, Uncategorized: true}, []string{"Jogurt", "Kesa", "missing ", "missing Lidl", "missing Pijaca", "x"}},
			"name":          {models.ItemFilter{Query: "i"}, []string{}},
			"merchant":      {models.ItemFilter{Merchant: "lidl"}, []string{"missing Lidl"}},
			"amount":        {models.ItemFilter{MinTotal: &[]models.Amount{40000}[0]}, []string{"missing Lidl"}},
			"one receipt":   {models.ItemFilter{ExpenseID: unsorted.ID}, []string{"missing Pijaca"}},
		} {
			if got := keys(items(c.f)); !slices.Equal(got, c.want) {
				t.Errorf("%s: %v, want %v", name, got, c.want)
			}
		}

		// Receipts: a whole receipt matches as one item of its total.
		receipts := func(f models.ExpenseFilter) map[string]models.Amount {
			t.Helper()
			list, _, err := repo.List(ctx, u.ID, f)
			if err != nil {
				t.Fatal(err)
			}

			out := map[string]models.Amount{}
			for _, e := range list {
				out[e.Merchant] = *e.Matched
			}

			return out
		}
		if got := receipts(models.ExpenseFilter{GroupIDs: []pgtype.UUID{food}}); !maps.Equal(got, map[string]models.Amount{"Maxi": 20000, "Lidl": 50000}) {
			t.Errorf("receipts in the group: %v", got)
		}
		if got := receipts(models.ExpenseFilter{Uncategorized: true}); !maps.Equal(got, map[string]models.Amount{"Maxi": 10000, "Pijaca": 7000, "": 9900, "x": 100}) {
			t.Errorf("uncategorized receipts: %v", got)
		}

		// Statistics: the lost receipt in its group, the rest uncategorized.
		f := stats.Filter{HouseholdID: u.ID, From: day(1), To: day(10)}
		lines, err := stats.New(tx).Categories(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var whole, none int64
		for _, l := range lines {
			switch {
			case l.WholeBill:
				if l.Group != food || l.GroupName != "Namirnice" || l.Category.Valid {
					t.Errorf("whole receipts' line %+v", l)
				}
				whole += l.Total
			case !l.Category.Valid:
				none += l.Total
			}
		}
		if whole != 50000 || none != 10000+7000+9900+100 {
			t.Errorf("whole receipts %d, uncategorized %d", whole, none)
		}

		// The group of a receipt without items can change; with items, not.
		if err := repo.SetGroup(ctx, u.ID, shop.ID, food); !errors.Is(err, expenses.ErrHasItems) {
			t.Fatalf("SetGroup(with items) = %v", err)
		}
		if err := repo.SetGroup(ctx, u.ID, models.NewID(), food); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("SetGroup(unknown) = %v", err)
		}
		gifts, err := cats.CreateGroup(ctx, u.ID, "Pokloni")
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []pgtype.UUID{unsorted.ID, pending.ID} {
			if err := repo.SetGroup(ctx, u.ID, id, gifts.ID); err != nil {
				t.Fatal(err)
			}
		}

		// Deleting the group moves its receipts to Ostalo.
		if err := cats.DeleteGroup(ctx, u.ID, gifts.ID); err != nil {
			t.Fatal(err)
		}
		var other pgtype.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM category_groups WHERE household_id = $1 AND code = 13`, u.ID).Scan(&other); err != nil {
			t.Fatal(err)
		}
		if got, _ := repo.Get(ctx, u.ID, unsorted.ID); got.GroupID != other {
			t.Fatalf("after deleting its group: %v, want Ostalo %v", got.GroupID, other)
		}

		// Items arriving take over from the group: from the portal, or
		// typed in.
		if err := repo.ApplyReceipt(ctx, u.ID, pending.ID, models.Receipt{Merchant: "Maxi", Items: []models.Item{{Name: "Hleb", Quantity: 1000, Total: 9900}}}); err != nil {
			t.Fatal(err)
		}
		if err := repo.ReplaceItems(ctx, u.ID, lost.ID, []models.Item{{Name: "Mleko", Quantity: 1000, Total: 50000}}); err != nil {
			t.Fatal(err)
		}
		for _, id := range []pgtype.UUID{pending.ID, lost.ID} {
			if got, _ := repo.Get(ctx, u.ID, id); got.GroupID.Valid {
				t.Errorf("%v still in group %v after getting items", id, got.GroupID)
			}
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatalf("constraints: %v", err)
		}
	})
}

// A member can add an expense for another: it's the owner's, with its
// items, and leaves the household with them; who added it is kept until
// they delete their account.
func TestExpenseForAnotherMember(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo, hh := expenses.New(tx), households.New(tx)
		host, guest, outsider := newUser(t, ctx, tx, "for-host"), newUser(t, ctx, tx, "for-guest"), newUser(t, ctx, tx, "for-outsider")

		code := []byte("expense-for-member-0123456789abc")
		if err := hh.CreateInvite(ctx, host.ID, host.ID, code, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := hh.Join(ctx, guest.ID, code); err != nil {
			t.Fatal(err)
		}

		home := models.Scope{UserID: host.ID, HouseholdID: host.ID}
		item := func() []models.Item {
			return []models.Item{{ID: models.NewID(), Name: "Hleb", Quantity: 1000, Total: 100}}
		}

		// The host adds one for the guest.
		forGuest := models.Expense{ID: models.NewID(), OwnerID: guest.ID, IssuedAt: time.Now(), Total: 100, Currency: "RSD",
			Merchant: "Pekara", Items: item()}
		if err := repo.Insert(ctx, home, forGuest); err != nil {
			t.Fatal(err)
		}

		got, err := repo.Get(ctx, host.ID, forGuest.ID)
		if err != nil || got.OwnerID != guest.ID || got.AddedBy != host.ID || got.Items[0].OwnerID != guest.ID {
			t.Fatalf("Get = %+v, %v", got, err)
		}

		if list, _, _ := repo.ListItems(ctx, host.ID, models.ItemFilter{ExpenseID: forGuest.ID}, 0, 0); len(list) != 1 || list[0].AddedBy != host.ID {
			t.Fatalf("listed %+v", list)
		}

		// Nobody outside the household.
		bad := models.Expense{ID: models.NewID(), OwnerID: outsider.ID, IssuedAt: time.Now(), Total: 100, Currency: "RSD", Merchant: "x"}
		if err := repo.Insert(ctx, home, bad); !errors.Is(err, expenses.ErrNotMember) {
			t.Fatalf("insert for an outsider: %v", err)
		}

		// Given back to the host, its items follow; and to the guest again
		// by an edit.
		if prev, err := repo.SetOwner(ctx, host.ID, forGuest.ID, host.ID); err != nil || prev != guest.ID {
			t.Fatalf("SetOwner = %v, %v", prev, err)
		}

		if got, _ := repo.Get(ctx, host.ID, forGuest.ID); got.OwnerID != host.ID || got.Items[0].OwnerID != host.ID || got.AddedBy != host.ID {
			t.Fatalf("after SetOwner %+v", got)
		}

		if _, err := repo.SetOwner(ctx, host.ID, forGuest.ID, outsider.ID); !errors.Is(err, expenses.ErrNotMember) {
			t.Fatalf("SetOwner to an outsider: %v", err)
		}

		if _, err := repo.SetOwner(ctx, host.ID, models.NewID(), guest.ID); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("SetOwner of an unknown expense: %v", err)
		}

		edit := forGuest
		edit.OwnerID, edit.Items = guest.ID, item()
		if err := repo.Update(ctx, host.ID, edit); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.Get(ctx, host.ID, forGuest.ID); got.OwnerID != guest.ID || got.Items[0].OwnerID != guest.ID {
			t.Fatalf("after Update %+v", got)
		}

		edit.OwnerID = outsider.ID
		if err := repo.Update(ctx, host.ID, edit); !errors.Is(err, expenses.ErrNotMember) {
			t.Fatalf("Update to an outsider: %v", err)
		}

		// The guest adds one for the host, then leaves: the guest's own
		// expense goes with them, the host's stays.
		forHost := models.Expense{ID: models.NewID(), OwnerID: host.ID, IssuedAt: time.Now(), Total: 100, Currency: "RSD",
			Merchant: "Mesara", Items: item()}
		if err := repo.Insert(ctx, models.Scope{UserID: guest.ID, HouseholdID: host.ID}, forHost); err != nil {
			t.Fatal(err)
		}

		left, err := hh.Leave(ctx, guest.ID)
		if err != nil {
			t.Fatal(err)
		}

		if got, err := repo.Get(ctx, left, forGuest.ID); err != nil || got.OwnerID != guest.ID || got.AddedBy != host.ID {
			t.Fatalf("the guest's expense after leaving: %+v, %v", got, err)
		}

		if got, err := repo.Get(ctx, host.ID, forHost.ID); err != nil || got.OwnerID != host.ID || got.AddedBy != guest.ID {
			t.Fatalf("the host's expense after the guest left: %+v, %v", got, err)
		}

		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			t.Fatalf("constraints after leaving: %v", err)
		}

		// The guest deletes their account: the host's expense stays, with
		// nobody as its adder.
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, guest.ID); err != nil {
			t.Fatal(err)
		}

		if got, err := repo.Get(ctx, host.ID, forHost.ID); err != nil || got.AddedBy.Valid {
			t.Fatalf("after the guest deleted their account: %+v, %v", got, err)
		}
	})
}

// The member foreign key refuses an owner outside the household, even
// when written around the repository.
func TestExpenseOwnerMustBeMember(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b := newUser(t, ctx, tx, "fk-a"), newUser(t, ctx, tx, "fk-b")
		if _, err := tx.Exec(ctx, `
			INSERT INTO expenses (id, owner_id, household_id, issued_at, total, currency, merchant)
			VALUES ($1, $2, $3, now(), 100, 'RSD', 'x')`, models.NewID(), b.ID, a.ID); err != nil {
			t.Fatal(err)
		}

		_, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`)
		if !repositories.IsForeignKeyViolation(err, "expenses_owner_member_fkey") {
			t.Fatalf("an outsider's expense: %v", err)
		}
	})
}
