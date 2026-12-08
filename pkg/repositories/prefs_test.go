package repositories_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/users"
)

func TestEmailPrefs(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := users.New(tx)
		u := newUser(t, ctx, tx, "Prefs")
		other := newUser(t, ctx, tx, "PrefsOther")

		got, err := repo.GetByID(ctx, u.ID)
		if err != nil || got.EmailPrefs != (models.EmailPrefs{}) {
			t.Fatalf("new user's prefs %+v, %v", got.EmailPrefs, err)
		}

		if err := repo.SetEmailPrefs(ctx, other.ID, models.AllEmailPrefs()); err != nil {
			t.Fatal(err)
		}

		want := models.EmailPrefs{Reports: false, Security: true, Household: false}
		if err := repo.SetEmailPrefs(ctx, u.ID, want); err != nil {
			t.Fatal(err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.EmailPrefs != want {
			t.Fatalf("prefs %+v, want %+v", got.EmailPrefs, want)
		}

		if err := repo.SetEmailPrefs(ctx, models.NewID(), want); !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("unknown user: %v", err)
		}

		token := "tok-" + u.ID.String()
		if _, err := tx.Exec(ctx, `UPDATE users SET email_unsubscribe_token = $2 WHERE id = $1`, u.ID, token); err != nil {
			t.Fatal(err)
		}

		if email, err := repo.EmailByToken(ctx, token); err != nil || email != u.Email {
			t.Fatalf("EmailByToken = %q, %v", email, err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.EmailPrefs != want {
			t.Fatal("EmailByToken changed the prefs")
		}

		email, err := repo.UnsubscribeByToken(ctx, token)
		if err != nil || email != u.Email {
			t.Fatalf("UnsubscribeByToken = %q, %v", email, err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.EmailPrefs != (models.EmailPrefs{}) {
			t.Fatalf("after unsubscribing %+v", got.EmailPrefs)
		}

		// Other users keep theirs.
		if got, _ := repo.GetByID(ctx, other.ID); got.EmailPrefs != models.AllEmailPrefs() {
			t.Fatalf("other user's prefs %+v", got.EmailPrefs)
		}

		if email, err := repo.ResubscribeByToken(ctx, token); err != nil || email != u.Email {
			t.Fatalf("ResubscribeByToken = %q, %v", email, err)
		}

		if got, _ := repo.GetByID(ctx, u.ID); got.EmailPrefs != models.AllEmailPrefs() {
			t.Fatalf("after resubscribing %+v", got.EmailPrefs)
		}

		for _, tok := range []string{"", "unknown-" + token} {
			if _, err := repo.UnsubscribeByToken(ctx, tok); !errors.Is(err, repositories.ErrNotFound) {
				t.Fatalf("unsubscribe %q: %v", tok, err)
			}

			if _, err := repo.ResubscribeByToken(ctx, tok); !errors.Is(err, repositories.ErrNotFound) {
				t.Fatalf("resubscribe %q: %v", tok, err)
			}

			if _, err := repo.EmailByToken(ctx, tok); !errors.Is(err, repositories.ErrNotFound) {
				t.Fatalf("email by %q: %v", tok, err)
			}
		}
	})
}
