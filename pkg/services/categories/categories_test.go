package categories

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

type store struct{ name string }

func (s *store) List(context.Context, pgtype.UUID) ([]models.Category, error) { return nil, nil }

func (s *store) Create(_ context.Context, _ pgtype.UUID, name string, _ pgtype.UUID) (models.Category, error) {
	s.name = name
	return models.Category{Name: name}, nil
}

func (s *store) Rename(_ context.Context, _, _ pgtype.UUID, name string) error {
	s.name = name
	return nil
}

func (s *store) Delete(context.Context, pgtype.UUID, pgtype.UUID) error { return nil }

func (s *store) Move(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) error { return nil }

func (s *store) Groups(context.Context, pgtype.UUID) ([]models.CategoryGroup, error) { return nil, nil }

func (s *store) CreateGroup(_ context.Context, _ pgtype.UUID, name string) (models.CategoryGroup, error) {
	s.name = name
	return models.CategoryGroup{Name: name}, nil
}

func (s *store) RenameGroup(_ context.Context, _, _ pgtype.UUID, name string) error {
	s.name = name
	return nil
}

func (s *store) DeleteGroup(context.Context, pgtype.UUID, pgtype.UUID) error { return nil }

func TestNames(t *testing.T) {
	ctx, sc := context.Background(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	for _, c := range []struct{ in, want string }{
		{"Ljubimci", "Ljubimci"},
		{"  Kućni   ljubimci \t", "Kućni ljubimci"},
		{strings.Repeat("ž", MaxName), strings.Repeat("ž", MaxName)},
	} {
		st := &store{}
		if _, err := New(st).Create(ctx, sc, c.in, pgtype.UUID{}); err != nil || st.name != c.want {
			t.Fatalf("Create(%q) stored %q, %v", c.in, st.name, err)
		}
		if err := New(st).Rename(ctx, sc, models.NewID(), c.in); err != nil || st.name != c.want {
			t.Fatalf("Rename(%q) stored %q, %v", c.in, st.name, err)
		}
	}

	for _, bad := range []string{"", "   ", strings.Repeat("ž", MaxName+1)} {
		st := &store{}
		if _, err := New(st).Create(ctx, sc, bad, pgtype.UUID{}); !errors.Is(err, ErrInvalidName) || st.name != "" {
			t.Fatalf("Create(%q) = %v", bad, err)
		}
		if err := New(st).Rename(ctx, sc, models.NewID(), bad); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("Rename(%q) = %v", bad, err)
		}
	}
}

func TestGroupNames(t *testing.T) {
	ctx, sc := context.Background(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	st := &store{}
	if _, err := New(st).CreateGroup(ctx, sc, "  Moja   grupa "); err != nil || st.name != "Moja grupa" {
		t.Fatalf("CreateGroup stored %q, %v", st.name, err)
	}

	for _, bad := range []string{" ", strings.Repeat("ž", MaxName+1)} {
		if _, err := New(st).CreateGroup(ctx, sc, bad); !errors.Is(err, ErrInvalidGroupName) {
			t.Fatalf("CreateGroup(%q) = %v", bad, err)
		}
		if err := New(st).RenameGroup(ctx, sc, models.NewID(), bad); !errors.Is(err, ErrInvalidGroupName) {
			t.Fatalf("RenameGroup(%q) = %v", bad, err)
		}
	}
}
