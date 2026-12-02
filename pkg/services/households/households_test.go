package households

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/households"
)

func TestCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c := NewCode()
		if len(c) != codeLength || strings.Trim(c, codeAlphabet) != "" || seen[c] {
			t.Fatalf("code %q", c)
		}

		seen[c] = true
	}

	// Typed loosely, the same code.
	if string(HashCode("k7mq-2xwa")) != string(HashCode(" K7MQ 2XWA ")) || string(HashCode("K7MQ2XWA")) == string(HashCode("K7MQ2XWB")) {
		t.Fatal("code hashing")
	}
}

type fakeStore struct {
	joinErr, leaveErr, removeErr error
	renamed                      string
	invite                       []byte
	expires                      time.Time
	removed                      pgtype.UUID
}

func (f *fakeStore) Get(_ context.Context, id pgtype.UUID) (models.Household, error) {
	if !id.Valid {
		return models.Household{}, repositories.ErrNotFound
	}

	return models.Household{ID: id, Name: f.renamed}, nil
}

func (f *fakeStore) Rename(_ context.Context, _ pgtype.UUID, name string) error {
	f.renamed = name
	return nil
}

func (f *fakeStore) CreateInvite(_ context.Context, _, _ pgtype.UUID, hash []byte, expires time.Time) error {
	f.invite, f.expires = hash, expires
	return nil
}

func (f *fakeStore) Join(context.Context, pgtype.UUID, []byte) (pgtype.UUID, error) {
	return models.NewID(), f.joinErr
}

func (f *fakeStore) Leave(context.Context, pgtype.UUID) (pgtype.UUID, error) {
	return models.NewID(), f.leaveErr
}

func (f *fakeStore) Remove(_ context.Context, _, member pgtype.UUID) (pgtype.UUID, error) {
	f.removed = member
	return models.NewID(), f.removeErr
}

var me = models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}

func TestService(t *testing.T) {
	store := &fakeStore{}
	s := New(store)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	ctx := t.Context()

	if h, err := s.Rename(ctx, me, "  Kod Petrovića  "); err != nil || h.Name != "Kod Petrovića" {
		t.Fatalf("Rename = %+v, %v", h, err)
	}

	for _, bad := range []string{"", "   ", strings.Repeat("ž", 101)} {
		if _, err := s.Rename(ctx, me, bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("Rename(%q): %v", bad, err)
		}
	}

	inv, err := s.CreateInvite(ctx, me)
	if err != nil || len(inv.Code) != codeLength || !inv.ExpiresAt.Equal(now.Add(7*24*time.Hour)) ||
		string(store.invite) != string(HashCode(inv.Code)) || !store.expires.Equal(inv.ExpiresAt) {
		t.Fatalf("CreateInvite = %+v, %v", inv, err)
	}

	if err := s.Remove(ctx, me, me.UserID); !errors.Is(err, ErrRemoveSelf) || store.removed.Valid {
		t.Fatalf("removing yourself: %v", err)
	}

	other := models.NewID()
	if err := s.Remove(ctx, me, other); err != nil || store.removed != other {
		t.Fatalf("Remove: %v", err)
	}

	for name, c := range map[string]struct {
		store *fakeStore
		call  func(*Service) error
		want  error
	}{
		"unknown code": {&fakeStore{joinErr: repo.ErrInviteNotFound}, func(s *Service) error { _, err := s.Join(ctx, me, "X"); return err }, ErrInviteNotFound},
		"already in":   {&fakeStore{joinErr: repo.ErrAlreadyMember}, func(s *Service) error { _, err := s.Join(ctx, me, "X"); return err }, ErrAlreadyMember},
		"alone":        {&fakeStore{leaveErr: repo.ErrLastMember}, func(s *Service) error { _, err := s.Leave(ctx, me); return err }, ErrLastMember},
		"not a member": {&fakeStore{removeErr: repo.ErrNotMember}, func(s *Service) error { return s.Remove(ctx, me, other) }, ErrNotMember},
		"no household": {&fakeStore{}, func(s *Service) error { _, err := s.Get(ctx, models.Scope{}); return err }, ErrNotFound},
	} {
		if err := c.call(New(c.store)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
