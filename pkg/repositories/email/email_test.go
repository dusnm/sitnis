package email_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/models"
	emailrepo "sitnis/pkg/repositories/email"
	"sitnis/pkg/repositories/users"
)

// testDB connects to SITNIS_TEST_DATABASE_URL with email_outbox and
// email_tokens replaced by empty copies in a schema of the test's own
// (first on the search_path), so it neither sees nor touches other rows;
// users stay the real table. Everything is dropped afterwards.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	schema := "email_test_" + strings.ReplaceAll(models.NewID().String(), "-", "")

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	_, err = admin.Exec(ctx, fmt.Sprintf(`
		CREATE SCHEMA %[1]s;
		CREATE TABLE %[1]s.email_tokens (LIKE public.email_tokens INCLUDING ALL);
		CREATE TABLE %[1]s.email_outbox (LIKE public.email_outbox INCLUDING ALL);`, schema))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.WithoutCancel(ctx), `DROP SCHEMA `+schema+` CASCADE`)
	})

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	return pool
}

// newUser inserts a throwaway user, deleted after the test.
func newUser(t *testing.T, pool *pgxpool.Pool) models.User {
	t.Helper()

	u := models.User{ID: models.NewID(), DisplayName: "Ana"}
	u.Email = "email-test-" + u.ID.String() + "@example.com"
	if err := users.New(pool).Insert(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(t.Context()), `DELETE FROM users WHERE id = $1`, u.ID)
	})

	return u
}

func newToken(t *testing.T, pool *pgxpool.Pool, u models.User, expires time.Time, used bool) pgtype.UUID {
	t.Helper()

	var id pgtype.UUID
	hash := make([]byte, 32)
	_, _ = rand.Read(hash)
	err := pool.QueryRow(t.Context(), `
		INSERT INTO email_tokens (user_id, purpose, token_hash, email, expires_at, used_at)
		VALUES ($1, 'verify', $2, $3, $4, CASE WHEN $5 THEN now() END) RETURNING id`,
		u.ID, hash, u.Email, expires, used).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

func TestOutbox(t *testing.T) {
	pool := testDB(t)
	repo := emailrepo.New(pool)
	ctx := t.Context()
	u := newUser(t, pool)
	now := time.Now()

	id, err := repo.Insert(ctx, emailrepo.Queued{
		UserID: u.ID, Kind: models.EmailReport, To: u.Email, Subject: "Izveštaj", Text: "tekst", HTML: "<p>",
		UnsubscribeURL: "https://x/email/unsubscribe/t", AttachmentKey: "r.pdf", AttachmentName: "sitnis.pdf",
	})
	if err != nil {
		t.Fatal(err)
	}

	claimed, err := repo.Claim(ctx, now.Add(time.Second), 5*time.Minute, 10)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("Claim = %+v, %v", claimed, err)
	}

	q := claimed[0]
	if q.ID != id || q.Text != "tekst" || q.HTML != "<p>" || q.AttachmentName != "sitnis.pdf" ||
		q.UnsubscribeURL == "" || q.TokenID.Valid || q.Attempts != 0 {
		t.Fatalf("claimed %+v", q)
	}

	// Leased: not claimed again until the lease runs out.
	if again, _ := repo.Claim(ctx, now.Add(time.Minute), 5*time.Minute, 10); len(again) != 0 {
		t.Fatalf("claimed while leased: %+v", again)
	}

	if err := repo.Release(ctx, []pgtype.UUID{id}, now); err != nil {
		t.Fatal(err)
	}

	if again, _ := repo.Claim(ctx, now.Add(time.Second), 5*time.Minute, 10); len(again) != 1 {
		t.Fatalf("released mail not claimed: %+v", again)
	}

	next := now.Add(time.Hour)
	if err := repo.MarkRetry(ctx, id, 1, next, "421"); err != nil {
		t.Fatal(err)
	}

	if got, _ := repo.Get(ctx, id); got.Attempts != 1 || !got.NextAttemptAt.Equal(next.Truncate(time.Microsecond)) ||
		got.LastError != "421" || got.Text == "" {
		t.Fatalf("after MarkRetry %+v", got)
	}

	if err := repo.MarkSent(ctx, id, now); err != nil {
		t.Fatal(err)
	}

	got, _ := repo.Get(ctx, id)
	if got.SentAt.IsZero() || got.Text != "" || got.HTML != "" || got.LastError != "" || got.Subject != "Izveštaj" {
		t.Fatalf("after MarkSent %+v", got)
	}

	if again, _ := repo.Claim(ctx, now.Add(48*time.Hour), time.Minute, 10); len(again) != 0 {
		t.Fatalf("sent mail claimed: %+v", again)
	}

	id2, _ := repo.Insert(ctx, emailrepo.Queued{UserID: u.ID, Kind: models.EmailReset, To: u.Email, Text: "a", HTML: "b"})
	if err := repo.MarkFailed(ctx, id2, 3, now, "550"); err != nil {
		t.Fatal(err)
	}

	if got, _ := repo.Get(ctx, id2); got.FailedAt.IsZero() || got.Attempts != 3 || got.Text != "a" || got.LastError != "550" {
		t.Fatalf("after MarkFailed %+v", got)
	}
}

func TestTokenUsable(t *testing.T) {
	pool := testDB(t)
	repo := emailrepo.New(pool)
	u := newUser(t, pool)
	now := time.Now()

	cases := []struct {
		name string
		id   pgtype.UUID
		want bool
	}{
		{"live", newToken(t, pool, u, now.Add(time.Hour), false), true},
		{"expired", newToken(t, pool, u, now.Add(-time.Second), false), false},
		{"used", newToken(t, pool, u, now.Add(time.Hour), true), false},
		{"missing", models.NewID(), false},
	}

	for _, tc := range cases {
		if got, err := repo.TokenUsable(t.Context(), tc.id, now); err != nil || got != tc.want {
			t.Errorf("%s: TokenUsable = %v, %v", tc.name, got, err)
		}
	}
}

func TestPurge(t *testing.T) {
	pool := testDB(t)
	repo := emailrepo.New(pool)
	ctx := t.Context()
	u := newUser(t, pool)
	now := time.Now()

	insert := func(set string, args ...any) pgtype.UUID {
		t.Helper()

		id, err := repo.Insert(ctx, emailrepo.Queued{UserID: u.ID, Kind: models.EmailReset, To: u.Email, Text: "a", HTML: "b"})
		if err != nil {
			t.Fatal(err)
		}

		if set != "" {
			if _, err := pool.Exec(ctx, `UPDATE email_outbox SET `+set+` WHERE id = $1`, append([]any{id}, args...)...); err != nil {
				t.Fatal(err)
			}
		}

		return id
	}

	month := now.AddDate(0, 0, -31)
	oldSent := insert("sent_at = $2", month)
	oldFailed := insert("failed_at = $2", month)
	recentSent := insert("sent_at = $2", now.AddDate(0, 0, -29))
	pending := insert("created_at = $2", month)

	oldExpired := newToken(t, pool, u, now.AddDate(0, 0, -8), false)
	recentExpired := newToken(t, pool, u, now.AddDate(0, 0, -6), false)
	live := newToken(t, pool, u, now.Add(time.Hour), false)
	oldUsed := newToken(t, pool, u, now.Add(time.Hour), true)
	if _, err := pool.Exec(ctx, `UPDATE email_tokens SET used_at = $2 WHERE id = $1`, oldUsed, now.AddDate(0, 0, -8)); err != nil {
		t.Fatal(err)
	}

	mails, tokens, err := repo.Purge(ctx, now)
	if err != nil || mails != 2 || tokens != 2 {
		t.Fatalf("Purge = %d, %d, %v", mails, tokens, err)
	}

	for id, want := range map[pgtype.UUID]bool{oldSent: false, oldFailed: false, recentSent: true, pending: true} {
		if _, err := repo.Get(ctx, id); (err == nil) != want {
			t.Errorf("mail %s kept = %v, want %v", id, err == nil, want)
		}
	}

	for id, want := range map[pgtype.UUID]bool{oldExpired: false, oldUsed: false, recentExpired: true, live: true} {
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM email_tokens WHERE id = $1`, id).Scan(&n)
		if (n == 1) != want {
			t.Errorf("token %s kept = %v, want %v", id, n == 1, want)
		}
	}
}

func TestEnsureUnsubscribeToken(t *testing.T) {
	pool := testDB(t)
	repo := emailrepo.New(pool)
	u := newUser(t, pool)

	// Concurrent first calls agree on one token.
	var wg sync.WaitGroup
	got := make([]string, 8)
	for i := range got {
		wg.Go(func() {
			tok, err := repo.EnsureUnsubscribeToken(t.Context(), u.ID, fmt.Sprintf("candidate-%d-%s", i, u.ID))
			if err != nil {
				t.Error(err)
			}
			got[i] = tok
		})
	}
	wg.Wait()

	for _, tok := range got {
		if tok != got[0] || tok == "" {
			t.Fatalf("tokens differ: %q", got)
		}
	}

	if tok, err := repo.EnsureUnsubscribeToken(t.Context(), u.ID, "another"); err != nil || tok != got[0] {
		t.Fatalf("later call = %q, %v", tok, err)
	}

	if _, err := repo.EnsureUnsubscribeToken(t.Context(), models.NewID(), "x"); err == nil {
		t.Fatal("unknown user: no error")
	}
}
