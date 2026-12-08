package auth_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	authrepo "sitnis/pkg/repositories/auth"
	"sitnis/pkg/repositories/sessions"
	"sitnis/pkg/repositories/users"
)

// withTx runs fn in a transaction that is rolled back, against
// SITNIS_TEST_DATABASE_URL; without it the test is skipped.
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

func newUser(t *testing.T, ctx context.Context, tx pgx.Tx, name string) models.User {
	t.Helper()

	u := models.User{ID: models.NewID(), DisplayName: "Ana"}
	u.Email = name + "-" + u.ID.String() + "@example.com"
	if err := users.New(tx).Insert(ctx, u); err != nil {
		t.Fatal(err)
	}

	return u
}

func hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func TestEmailTokens(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := authrepo.NewEmailTokens(tx)
		u := newUser(t, ctx, tx, "tokens")
		issue := func(token string, purpose models.EmailTokenPurpose, expires time.Time) {
			t.Helper()

			id, err := repo.Issue(ctx, authrepo.EmailToken{UserID: u.ID, Purpose: purpose, Hash: hash(token), Email: u.Email, ExpiresAt: expires})
			if err != nil || !id.Valid {
				t.Fatalf("Issue = %v, %v", id, err)
			}
		}

		later := time.Now().Add(time.Hour)
		issue("first", models.TokenVerify, later)
		issue("reset", models.TokenReset, later)

		if got, err := repo.Find(ctx, hash("first"), models.TokenVerify); err != nil || got.UserID != u.ID || got.Email != u.Email {
			t.Fatalf("Find = %+v, %v", got, err)
		}

		// Another purpose doesn't match.
		if _, err := repo.Find(ctx, hash("first"), models.TokenReset); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("wrong purpose: %v", err)
		}

		// A new verify token revokes the first, not the reset one.
		issue("second", models.TokenVerify, later)
		if _, err := repo.Use(ctx, hash("first"), models.TokenVerify); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("revoked token: %v", err)
		}

		if _, err := repo.Find(ctx, hash("reset"), models.TokenReset); err != nil {
			t.Fatalf("other purpose revoked: %v", err)
		}

		if got, err := repo.Use(ctx, hash("second"), models.TokenVerify); err != nil || got.Purpose != models.TokenVerify {
			t.Fatalf("Use = %+v, %v", got, err)
		}

		if _, err := repo.Use(ctx, hash("second"), models.TokenVerify); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("used twice: %v", err)
		}

		issue("expired", models.TokenChange, time.Now().Add(-time.Second))
		if _, err := repo.Use(ctx, hash("expired"), models.TokenChange); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("expired token: %v", err)
		}
	})
}

func TestUserEmail(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := users.New(tx)
		ana := newUser(t, ctx, tx, "ana")
		bob := newUser(t, ctx, tx, "bob")

		if err := repo.MarkVerified(ctx, ana.ID, "drugo@example.com"); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("stale address: %v", err)
		}

		if err := repo.MarkVerified(ctx, ana.ID, ana.Email); err != nil {
			t.Fatal(err)
		}

		if u, _ := repo.GetByID(ctx, ana.ID); !u.EmailVerified() {
			t.Fatal("not verified")
		}

		// In a savepoint: the violation aborts its transaction.
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if err := users.New(sp).SetEmail(ctx, bob.ID, ana.Email); !errors.Is(err, users.ErrEmailTaken) {
			t.Fatalf("taken: %v", err)
		}

		_ = sp.Rollback(ctx)

		renamed := "nova-" + bob.ID.String() + "@example.com"
		if err := repo.SetEmail(ctx, bob.ID, renamed); err != nil {
			t.Fatal(err)
		}

		if u, _ := repo.GetByID(ctx, bob.ID); u.Email != renamed || !u.EmailVerified() {
			t.Fatalf("user %+v", u)
		}
	})
}

func TestSessionEmailAndDevice(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := sessions.New(tx)
		u := newUser(t, ctx, tx, "sessions")
		device := models.NewID()

		s := models.Session{ID: models.NewID(), UserID: u.ID, TokenHash: hash("t"), ExpiresAt: time.Now().Add(time.Hour), Verified: true, DeviceID: device}
		if err := repo.Insert(ctx, s); err != nil {
			t.Fatal(err)
		}

		got, verified, err := repo.GetWithEmail(ctx, s.ID)
		if err != nil || got.ID != s.ID || verified {
			t.Fatalf("GetWithEmail = %+v, %v, %v", got, verified, err)
		}

		if err := users.New(tx).MarkVerified(ctx, u.ID, u.Email); err != nil {
			t.Fatal(err)
		}

		if _, verified, _ := repo.GetWithEmail(ctx, s.ID); !verified {
			t.Fatal("verified address not reported")
		}

		if _, _, err := repo.GetWithEmail(ctx, models.NewID()); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown session: %v", err)
		}

		// Its own session doesn't make a device known.
		if known, err := repo.KnownDevice(ctx, u.ID, device, s.ID); err != nil || known {
			t.Fatalf("own session: %v, %v", known, err)
		}

		if known, _ := repo.KnownDevice(ctx, u.ID, device, models.NewID()); !known {
			t.Fatal("device of another session unknown")
		}

		// Interface settings outlive sessions.
		other := models.NewID()
		if _, err := tx.Exec(ctx, `INSERT INTO user_settings (user_id, device_id) VALUES ($1, $2)`, u.ID, other); err != nil {
			t.Fatal(err)
		}

		if known, _ := repo.KnownDevice(ctx, u.ID, other, s.ID); !known {
			t.Fatal("device with settings unknown")
		}
	})
}
