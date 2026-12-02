package models_test

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// TestPostgresRoundTrip checks that model types map to the schema's
// column types. It needs a provisioned database:
//
//	SITNIS_TEST_DATABASE_URL=postgres://sitnis:sitnis@localhost:5432/sitnis go test ./pkg/models
//
// Everything runs in a transaction that is rolled back.
func TestPostgresRoundTrip(t *testing.T) {
	url := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	owner, expense, item := models.NewID(), models.NewID(), models.NewID()

	if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'Ana Anić')`, owner, owner.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}

	// The owner's personal household has the owner's ID, so owner works
	// as household_id below.
	for _, q := range []string{
		`INSERT INTO households (id, name) VALUES ($1, 'Test')`,
		`INSERT INTO household_members (user_id, household_id) VALUES ($1, $1)`,
	} {
		if _, err := tx.Exec(ctx, q, owner); err != nil {
			t.Fatal(err)
		}
	}

	var user models.User
	var photoKey pgtype.Text
	err = tx.QueryRow(ctx, `SELECT id, email, display_name, photo_key FROM users WHERE id = $1`, owner).
		Scan(&user.ID, &user.Email, &user.DisplayName, &photoKey)
	user.PhotoKey = photoKey.String
	if err != nil || user.DisplayName != "Ana Anić" || user.PhotoKey != "" {
		t.Fatalf("user round trip: %+v, %v", user, err)
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET photo_key = 'users/x/photo-1.jpg' WHERE id = $1`, owner); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(ctx, `SAVEPOINT bad_user`); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		`INSERT INTO users (email, display_name) VALUES ('y@example.com', '   ')`,
		`INSERT INTO users (email) VALUES ('y@example.com')`,
		`UPDATE users SET photo_key = '' WHERE id = '` + owner.String() + `'`,
	} {
		if _, err := tx.Exec(ctx, bad); err == nil {
			t.Fatalf("accepted: %s", bad)
		}

		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT bad_user`); err != nil {
			t.Fatal(err)
		}
	}

	auth := models.Auth{
		UserID:       owner,
		PasswordHash: make([]byte, 32),
		PasswordSalt: make([]byte, 16),
		Argon2:       models.DefaultArgon2Params,
		TOTPKey:      []byte{1, 2, 3},
	}
	_, err = tx.Exec(ctx, `INSERT INTO auth (user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads, totp_key, totp_algorithm)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'SHA1')`,
		auth.UserID, auth.PasswordHash, auth.PasswordSalt, auth.Argon2.Time, auth.Argon2.Memory, auth.Argon2.Threads, auth.TOTPKey)
	if err != nil {
		t.Fatal(err)
	}

	var gotAuth models.Auth
	err = tx.QueryRow(ctx, `SELECT user_id, password_hash, password_salt, argon2_time, argon2_memory, argon2_threads, totp_key FROM auth WHERE user_id = $1`, owner).
		Scan(&gotAuth.UserID, &gotAuth.PasswordHash, &gotAuth.PasswordSalt, &gotAuth.Argon2.Time, &gotAuth.Argon2.Memory, &gotAuth.Argon2.Threads, &gotAuth.TOTPKey)
	if err != nil {
		t.Fatal(err)
	}

	if gotAuth.UserID != owner || len(gotAuth.PasswordHash) != 32 || len(gotAuth.PasswordSalt) != 16 ||
		gotAuth.NeedsRehash(models.DefaultArgon2Params) || !gotAuth.TOTPEnabled() {
		t.Fatalf("auth round trip mismatch: %+v", gotAuth)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO expenses (id, owner_id, household_id, issued_at, total, merchant) VALUES ($1, $2, $2, now(), $3, 'NIS')`,
		expense, owner, models.Amount(45000)); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO expense_items (id, expense_id, owner_id, household_id, name, quantity, total) VALUES ($1, $2, $3, $3, 'Banane', $4, $5)`,
		item, expense, owner, models.Quantity(1234), models.Amount(-500)); err != nil {
		t.Fatal(err)
	}

	var currency string
	if err := tx.QueryRow(ctx, `SELECT currency FROM expenses WHERE id = $1`, expense).Scan(&currency); err != nil || currency != models.DefaultCurrency {
		t.Fatalf("default currency %q, %v; want %s", currency, err, models.DefaultCurrency)
	}

	if _, err := tx.Exec(ctx, `SAVEPOINT bad_currency`); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"eur", "E1R", "EU"} {
		_, err := tx.Exec(ctx, `INSERT INTO expenses (owner_id, household_id, issued_at, total, currency, merchant) VALUES ($1, $1, now(), 1, $2, 'x')`, owner, bad)
		if err == nil {
			t.Fatalf("currency %q accepted", bad)
		}

		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT bad_currency`); err != nil {
			t.Fatal(err)
		}
	}

	var eur models.Expense
	err = tx.QueryRow(ctx, `INSERT INTO expenses (owner_id, household_id, issued_at, total, currency, merchant) VALUES ($1, $1, now(), 1250, 'EUR', 'Café') RETURNING total, currency`, owner).
		Scan(&eur.Total, &eur.Currency)
	if err != nil || eur.Total != 1250 || eur.Currency != "EUR" {
		t.Fatalf("EUR expense: %+v, %v", eur, err)
	}

	// Names are stored exactly as printed: case, script, spaces and sizes.
	for _, printed := range []string{" Karelia Slims KOM", "ЋЕВАПИ 400Г", "Čokolada MILKA 100g"} {
		var stored string
		err := tx.QueryRow(ctx, `INSERT INTO expense_items (expense_id, owner_id, household_id, name, quantity, total) VALUES ($1, $2, $2, $3, $4, 1) RETURNING name`,
			expense, owner, printed, models.QuantityOne).Scan(&stored)
		if err != nil || stored != printed {
			t.Fatalf("stored %q as %q, %v", printed, stored, err)
		}
	}

	var got models.Item
	err = tx.QueryRow(ctx, `SELECT id, expense_id, owner_id, category_id, name, quantity, total FROM expense_items WHERE id = $1`, item).
		Scan(&got.ID, &got.ExpenseID, &got.OwnerID, &got.CategoryID, &got.Name, &got.Quantity, &got.Total)
	if err != nil {
		t.Fatal(err)
	}

	if got.ID != item || got.ExpenseID != expense || got.OwnerID != owner || got.CategoryID.Valid ||
		got.Quantity != 1234 || got.Total != -500 {
		t.Fatalf("round trip mismatch: %+v", got)
	}

	var text string
	if err := tx.QueryRow(ctx, `SELECT quantity::text FROM expense_items WHERE id = $1`, item).Scan(&text); err != nil || text != "1.234" {
		t.Fatalf("stored quantity %q, %v; want 1.234", text, err)
	}

	var version int
	if err := tx.QueryRow(ctx, `SELECT uuid_extract_version($1)`, item).Scan(&version); err != nil || version != 7 {
		t.Fatalf("Postgres sees version %d, %v; want 7", version, err)
	}
}
