package users

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// store keeps one user; only what the currency methods need.
type store struct {
	Store
	user       models.User
	token      string
	prefWrites int
}

func (s *store) GetByID(context.Context, pgtype.UUID) (models.User, error) { return s.user, nil }

func (s *store) SetSecondaryCurrency(_ context.Context, _ pgtype.UUID, c string) error {
	s.user.SecondaryCurrency = c
	return nil
}

func TestSetSecondaryCurrency(t *testing.T) {
	st := &store{user: models.User{ID: models.NewID(), Currency: "RSD"}}
	svc := New(Deps{Users: st})
	ctx := context.Background()

	if err := svc.SetSecondaryCurrency(ctx, st.user.ID, "EUR"); err != nil || st.user.SecondaryCurrency != "EUR" {
		t.Fatalf("EUR: %v, %q", err, st.user.SecondaryCurrency)
	}

	if err := svc.SetSecondaryCurrency(ctx, st.user.ID, "RSD"); !errors.Is(err, ErrSameCurrency) {
		t.Fatalf("the display currency: %v", err)
	}

	if err := svc.SetSecondaryCurrency(ctx, st.user.ID, ""); err != nil || st.user.SecondaryCurrency != "" {
		t.Fatalf("clear: %v, %q", err, st.user.SecondaryCurrency)
	}
}

func (s *store) SetAppPrefs(_ context.Context, _ pgtype.UUID, p models.AppPrefs) error {
	s.user.AppPrefs = p
	s.prefWrites++

	return nil
}

func (s *store) SetEmailPrefs(_ context.Context, _ pgtype.UUID, p models.EmailPrefs) error {
	s.user.EmailPrefs = p
	s.prefWrites++

	return nil
}

func (s *store) byToken(token string, set *bool) (string, error) {
	if token == "" || token != s.token {
		return "", repositories.ErrNotFound
	}

	if set != nil {
		s.user.EmailPrefs = models.EmailPrefs{Reports: *set, Security: *set, Household: *set}
	}

	return s.user.Email, nil
}

func (s *store) EmailByToken(_ context.Context, token string) (string, error) {
	return s.byToken(token, nil)
}

func (s *store) UnsubscribeByToken(_ context.Context, token string) (string, error) {
	off := false
	return s.byToken(token, &off)
}

func (s *store) ResubscribeByToken(_ context.Context, token string) (string, error) {
	on := true
	return s.byToken(token, &on)
}

func TestEmailPrefs(t *testing.T) {
	st := &store{user: models.User{ID: models.NewID(), Email: "ana@example.com", EmailPrefs: models.AllEmailPrefs()}, token: "tok"}
	svc := New(Deps{Users: st})
	ctx := context.Background()

	off := func(p models.EmailPrefs) models.EmailPrefs { p.Security = false; return p }
	if err := svc.SetEmailPrefs(ctx, st.user.ID, off); err != nil {
		t.Fatal(err)
	}

	if want := (models.EmailPrefs{Reports: true, Household: true}); st.user.EmailPrefs != want || st.prefWrites != 1 {
		t.Fatalf("prefs %+v (%d writes)", st.user.EmailPrefs, st.prefWrites)
	}

	// No change, no write.
	if err := svc.SetEmailPrefs(ctx, st.user.ID, off); err != nil || st.prefWrites != 1 {
		t.Fatalf("unchanged: %v, %d writes", err, st.prefWrites)
	}

	if email, err := svc.UnsubscribeAddress(ctx, "tok"); err != nil || email != st.user.Email || !st.user.EmailPrefs.Reports {
		t.Fatalf("UnsubscribeAddress = %q, %v, %+v", email, err, st.user.EmailPrefs)
	}

	if email, err := svc.Unsubscribe(ctx, "tok"); err != nil || email != st.user.Email || st.user.EmailPrefs != (models.EmailPrefs{}) {
		t.Fatalf("Unsubscribe = %q, %v, %+v", email, err, st.user.EmailPrefs)
	}

	if _, err := svc.Resubscribe(ctx, "tok"); err != nil || st.user.EmailPrefs != models.AllEmailPrefs() {
		t.Fatalf("Resubscribe: %v, %+v", err, st.user.EmailPrefs)
	}

	for _, f := range []func(context.Context, string) (string, error){svc.UnsubscribeAddress, svc.Unsubscribe, svc.Resubscribe} {
		if _, err := f(ctx, "other"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown token: %v", err)
		}
	}
}
