package dataexport

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/models"
	repo "sitnis/pkg/repositories/dataexports"
	usersrepo "sitnis/pkg/repositories/users"
)

// TestNoSecrets builds an export from the database for a user with every
// kind of secret stored, and looks for each in the ZIP's files. It needs
// SITNIS_TEST_DATABASE_URL; everything is rolled back.
func TestNoSecrets(t *testing.T) {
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

	u := models.User{ID: models.NewID(), DisplayName: "Ana"}
	u.Email = "export-secrets-" + u.ID.String() + "@example.com"
	if err := usersrepo.New(tx).Insert(ctx, u); err != nil {
		t.Fatal(err)
	}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(`INSERT INTO households (id, name) VALUES ($1, 'Tajna kuća')`, u.ID)
	exec(`INSERT INTO household_members (user_id, household_id) VALUES ($1, $1)`, u.ID)
	exec(`UPDATE users SET email_unsubscribe_token = 'unsubscribe-token-c0ffee' WHERE id = $1`, u.ID)

	// Hex values long enough not to turn up by chance.
	const hash, salt, totp, token, invite = "a1b2c3d4e5f60718293a4b5c6d7e8f90", "0f1e2d3c4b5a69788796a5b4c3d2e1f0",
		"deadbeefcafebabe0011223344556677", "1111222233334444555566667777888899990000aaaabbbbccccddddeeeeffff",
		"9999888877776666555544443333222211110000ffffeeeeddddccccbbbbaaaa"
	exec(`INSERT INTO auth (user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads, totp_key, totp_algorithm)
		VALUES ($1, decode($2, 'hex'), decode($3, 'hex'), 1, 8, 1, decode($4, 'hex'), 'SHA1')`, u.ID, hash, salt, totp)

	session := models.NewID()
	exec(`INSERT INTO sessions (id, user_id, token_hash, user_agent, ip, expires_at, verified, device_id)
		VALUES ($1, $2, decode($3, 'hex'), 'Firefox', '192.0.2.7', now() + interval '1 day', true, $4)`, session, u.ID, token, models.NewID())
	exec(`INSERT INTO push_subscriptions (user_id, session_id, endpoint, p256dh, auth)
		VALUES ($1, $2, 'https://fcm.googleapis.com/fcm/send/endpoint-secret', 'p256dh-key-secret', 'auth-secret-value')`, u.ID, session)
	exec(`INSERT INTO registration_invites (code_hash, created_by) VALUES (decode($1, 'hex'), $2)`, invite, u.ID)
	exec(`INSERT INTO subscriptions (household_id, owner_id, added_by, name, amount, period, months, anchor_on, next_due_on, website, icon_status)
		VALUES ($1, $1, $1, 'Teretana', 400000, 'months', 3, '2027-01-15', '2027-01-15', 'https://gym.example', 'pending')`, u.ID)

	svc := New(Deps{Store: repo.New(tx), Files: &files{m: map[string][]byte{}}, Logger: slog.New(slog.DiscardHandler)})

	b, err := svc.build(ctx, models.DataExport{ID: models.NewID(), UserID: u.ID})
	if err != nil {
		t.Fatal(err)
	}

	stored, _, err := svc.d.Files.Get(ctx, b.StorageKey)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(stored)
	z := unzip(t, buf.Bytes())

	if !strings.Contains(string(z[FileProfile]), u.Email) || !strings.Contains(string(z[FileSessions]), "192.0.2.7") ||
		!strings.Contains(string(z[FileDevices]), "fcm.googleapis.com") || !strings.Contains(string(z[FileInvites]), `"created"`) ||
		!strings.Contains(string(z[FileSubscriptions]), `"amount_text": "4000.00"`) || !strings.Contains(string(z[FileSubscriptions]), `"months": 3`) {
		t.Fatalf("data missing:\n%s\n%s\n%s\n%s", z[FileProfile], z[FileSessions], z[FileDevices], z[FileSubscriptions])
	}

	secrets := []string{
		hash, salt, totp, token, invite, "unsubscribe-token-c0ffee", "endpoint-secret", "p256dh-key-secret", "auth-secret-value",
	}
	for name, data := range z {
		for _, s := range secrets {
			if strings.Contains(strings.ToLower(string(data)), s) {
				t.Errorf("%s holds %q", name, s)
			}
		}
	}
}
