package users

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// store keeps one user; only what the currency methods need.
type store struct {
	Store
	user models.User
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
