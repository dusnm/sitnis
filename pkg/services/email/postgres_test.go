package email

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	emailrepo "sitnis/pkg/repositories/email"
	"sitnis/pkg/repositories/users"
)

// testDB connects to SITNIS_TEST_DATABASE_URL with email_outbox and
// email_tokens replaced by empty copies in a schema of the test's own
// (first on the search_path), so the workers neither see nor send other
// rows; users stay the real table. Everything is dropped afterwards.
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

// dbUser inserts a throwaway verified user, deleted after the test.
func dbUser(t *testing.T, pool *pgxpool.Pool) models.User {
	t.Helper()

	u := models.User{ID: models.NewID(), DisplayName: "Ana", EmailPrefs: models.AllEmailPrefs(), EmailVerifiedAt: time.Now()}
	u.Email = "email-test-" + u.ID.String() + "@example.com"
	if err := users.New(pool).Insert(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(t.Context()), `DELETE FROM users WHERE id = $1`, u.ID)
	})

	return u
}

// clock is a settable time for the service.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

func dbService(t *testing.T, pool *pgxpool.Pool, sender mailer.Sender, clk *clock) *Service {
	t.Helper()

	s := testService(t, emailrepo.New(pool), sender)
	s.d.Now = clk.Now

	return s
}

func TestPostgresRetryAndGiveUp(t *testing.T) {
	pool := testDB(t)
	repo := emailrepo.New(pool)
	clk := &clock{now: time.Now().Add(time.Second)}
	sender := &fakeSender{}
	s := dbService(t, pool, sender, clk)
	w := NewWorker(s, fastConfig(), nil)
	u := dbUser(t, pool)
	ctx := t.Context()

	var mu sync.Mutex
	down := true
	sender.fail = func(to string) error {
		mu.Lock()
		defer mu.Unlock()

		switch {
		case strings.HasPrefix(to, "gone"):
			return fmt.Errorf("550 5.1.1 no such user: %w", mailer.ErrPermanent)
		case down:
			return errors.New("421 4.7.0 try again later")
		}

		return nil
	}

	for _, to := range []string{"later@example.com", "gone@example.com", "never@example.com"} {
		if err := s.Enqueue(ctx, u, Mail{Kind: models.EmailReset, Data: &mailer.ResetData{}, To: to}); err != nil {
			t.Fatal(err)
		}
	}

	rows := func() map[string]emailrepo.Queued {
		t.Helper()

		out := map[string]emailrepo.Queued{}
		r, err := pool.Query(ctx, `SELECT id FROM email_outbox`)
		if err != nil {
			t.Fatal(err)
		}

		var ids []pgtype.UUID
		for r.Next() {
			var id pgtype.UUID
			_ = r.Scan(&id)
			ids = append(ids, id)
		}
		r.Close()

		for _, id := range ids {
			q, err := repo.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			out[strings.Split(q.To, "@")[0]] = q
		}

		return out
	}

	w.RunOnce()

	got := rows()
	if q := got["later"]; q.Attempts != 1 || !q.SentAt.IsZero() || !q.FailedAt.IsZero() || q.Text == "" ||
		!strings.Contains(q.LastError, "421") {
		t.Fatalf("temporary failure: %+v", q)
	}

	// Given up on, it keeps its bodies, so an administrator can queue it
	// again.
	if q := got["gone"]; q.Attempts != 1 || q.FailedAt.IsZero() || q.Text == "" || q.HTML == "" ||
		!strings.Contains(q.LastError, "550") {
		t.Fatalf("permanent failure: %+v", q)
	}

	// Second attempt, a minute later, fails again; the third is past the
	// last backoff (fastConfig has two) and gives up.
	clk.Add(time.Minute)
	w.RunOnce()
	clk.Add(time.Hour)

	// "later" recovers in time for its third attempt; "never" doesn't.
	mu.Lock()
	down = false
	mu.Unlock()
	sender.fail = func(to string) error {
		if strings.HasPrefix(to, "never") {
			return errors.New("421 still down")
		}

		return nil
	}

	w.RunOnce()

	got = rows()
	if q := got["later"]; q.SentAt.IsZero() || q.Text != "" || q.HTML != "" || q.Attempts != 2 {
		t.Fatalf("sent after retries: %+v", q)
	}

	if q := got["never"]; q.FailedAt.IsZero() || q.Attempts != 3 || q.Text == "" {
		t.Fatalf("given up after the last backoff: %+v", q)
	}

	if q := got["gone"]; q.Attempts != 1 {
		t.Fatalf("permanent failure retried: %+v", q)
	}

	if n := len(sender.messages()); n != 1 {
		t.Fatalf("%d messages sent, want 1", n)
	}
}

func TestPostgresExpiredLink(t *testing.T) {
	pool := testDB(t)
	clk := &clock{now: time.Now().Add(time.Second)}
	sender := &fakeSender{}
	s := dbService(t, pool, sender, clk)
	w := NewWorker(s, fastConfig(), nil)
	u := dbUser(t, pool)
	ctx := t.Context()

	token := func(expires time.Time) pgtype.UUID {
		t.Helper()

		hash := make([]byte, 32)
		_, _ = rand.Read(hash)

		var id pgtype.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO email_tokens (user_id, purpose, token_hash, email, expires_at)
			VALUES ($1, 'verify', $2, $3, $4) RETURNING id`, u.ID, hash, u.Email, expires).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}

		return id
	}

	live := token(clk.Now().Add(time.Hour))
	expired := token(clk.Now().Add(-time.Minute))

	for _, id := range []pgtype.UUID{live, expired} {
		if err := s.Enqueue(ctx, u, Mail{Kind: models.EmailVerify, Data: &mailer.VerifyData{}, TokenID: id}); err != nil {
			t.Fatal(err)
		}
	}

	w.RunOnce()

	if n := len(sender.messages()); n != 1 {
		t.Fatalf("%d sent, want 1", n)
	}

	var sent, failed int
	var lastErr string
	err := pool.QueryRow(ctx, `
		SELECT count(sent_at), count(failed_at), max(last_error) FILTER (WHERE token_id = $1)
		FROM email_outbox WHERE text_body IS NULL`, expired).Scan(&sent, &failed, &lastErr)
	if err != nil || sent != 1 || failed != 1 || lastErr != "link expired" {
		t.Fatalf("sent %d, failed %d (%q), %v", sent, failed, lastErr, err)
	}
}

// slowSender takes a while per message, so concurrent workers overlap.
type slowSender struct {
	mu    sync.Mutex
	count map[string]int
}

func (s *slowSender) Send(_ context.Context, _, to string, _ []byte) error {
	time.Sleep(2 * time.Millisecond)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.count[to]++

	return nil
}

func TestPostgresConcurrentWorkers(t *testing.T) {
	pool := testDB(t)
	clk := &clock{now: time.Now().Add(time.Second)}
	sender := &slowSender{count: map[string]int{}}
	u := dbUser(t, pool)
	ctx := t.Context()

	const mails = 60

	enq := dbService(t, pool, sender, clk)
	for i := range mails {
		to := fmt.Sprintf("r%d@example.com", i)
		if err := enq.Enqueue(ctx, u, Mail{Kind: models.EmailReset, Data: &mailer.ResetData{}, To: to}); err != nil {
			t.Fatal(err)
		}
	}

	cfg := fastConfig()
	cfg.Batch = 3

	// Two servers: separate services and pools' connections, one outbox.
	var wg sync.WaitGroup
	for range 4 {
		w := NewWorker(dbService(t, pool, sender, clk), cfg, nil)
		wg.Go(w.RunOnce)
	}
	wg.Wait()

	sender.mu.Lock()
	defer sender.mu.Unlock()

	if len(sender.count) != mails {
		t.Fatalf("%d of %d sent", len(sender.count), mails)
	}

	for to, n := range sender.count {
		if n != 1 {
			t.Fatalf("%s sent %d times", to, n)
		}
	}

	var unsent int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE sent_at IS NULL`).Scan(&unsent); err != nil || unsent != 0 {
		t.Fatalf("%d unsent, %v", unsent, err)
	}
}

func TestPostgresUnsubscribeTokenStable(t *testing.T) {
	pool := testDB(t)
	clk := &clock{now: time.Now()}
	s := dbService(t, pool, &fakeSender{}, clk)
	u := dbUser(t, pool)
	ctx := t.Context()

	var links []string
	for range 3 {
		data := &mailer.SecurityData{}
		if err := s.Enqueue(ctx, u, Mail{Kind: models.EmailSecurity, Data: data}); err != nil {
			t.Fatal(err)
		}
		links = append(links, data.UnsubscribeURL)
	}

	var stored string
	if err := pool.QueryRow(ctx, `SELECT email_unsubscribe_token FROM users WHERE id = $1`, u.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}

	want := "https://sitnis.example/email/unsubscribe/" + stored
	for _, l := range links {
		if l != want {
			t.Fatalf("links %q, want %q", links, want)
		}
	}
}
