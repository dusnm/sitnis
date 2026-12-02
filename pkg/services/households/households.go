// Package households lets users share expenses: a household's members
// read and change all of its expenses. Every user is in exactly one
// household, a personal one until they join another with an invite code;
// joining brings their expenses in, leaving (or being removed) takes them
// out to a new personal household.
package households

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/households"
)

var (
	// ErrNotFound means the household (or the member) wasn't found.
	ErrNotFound = errors.New("household not found")
	// ErrInviteNotFound means the code is unknown, used or expired.
	ErrInviteNotFound = errors.New("invite code not found or expired")
	// ErrAlreadyMember means the user is already in the code's household.
	ErrAlreadyMember = errors.New("already a member of this household")
	// ErrLastMember means the only member can't leave.
	ErrLastMember = errors.New("the only member can't leave the household")
	// ErrNotMember means the user to remove isn't in the household.
	ErrNotMember = errors.New("not a member of this household")
	// ErrRemoveSelf means a member tried to remove themselves; they leave
	// instead.
	ErrRemoveSelf = errors.New("leave the household instead of removing yourself")
	// ErrInvalidName means the name is empty or longer than 100
	// characters.
	ErrInvalidName = errors.New("household name must be 1 to 100 characters")
)

// Invite codes: 8 characters from an alphabet without look-alikes (no 0,
// O, 1, I, L), valid for a week, single use.
const (
	codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	codeLength   = 8
	inviteTTL    = 7 * 24 * time.Hour
)

// Store reads and writes households; *repositories/households.Repository
// implements it.
type Store interface {
	Get(ctx context.Context, id pgtype.UUID) (models.Household, error)
	Rename(ctx context.Context, id pgtype.UUID, name string) error
	CreateInvite(ctx context.Context, householdID, createdBy pgtype.UUID, codeHash []byte, expiresAt time.Time) error
	Join(ctx context.Context, userID pgtype.UUID, codeHash []byte) (pgtype.UUID, error)
	Leave(ctx context.Context, userID pgtype.UUID) (pgtype.UUID, error)
	Remove(ctx context.Context, householdID, memberID pgtype.UUID) (pgtype.UUID, error)
}

// Invite is a new invite code, shown once.
type Invite struct {
	Code      string
	ExpiresAt time.Time
}

// Service manages the acting member's household. Every member can do
// everything: rename it, invite, and remove other members.
type Service struct {
	store Store
	now   func() time.Time
}

// New creates the service.
func New(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

// Get returns the member's household with its members.
func (s *Service) Get(ctx context.Context, sc models.Scope) (models.Household, error) {
	h, err := s.store.Get(ctx, sc.HouseholdID)

	return h, translate(err)
}

// Rename replaces the household's name.
func (s *Service) Rename(ctx context.Context, sc models.Scope, name string) (models.Household, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return models.Household{}, ErrInvalidName
	}

	if err := s.store.Rename(ctx, sc.HouseholdID, name); err != nil {
		return models.Household{}, translate(err)
	}

	return s.Get(ctx, sc)
}

// CreateInvite makes a single-use code for joining the member's
// household. Only its hash is stored, so it is shown once.
func (s *Service) CreateInvite(ctx context.Context, sc models.Scope) (Invite, error) {
	code := NewCode()
	inv := Invite{Code: code, ExpiresAt: s.now().Add(inviteTTL).UTC().Truncate(time.Second)}

	if err := s.store.CreateInvite(ctx, sc.HouseholdID, sc.UserID, HashCode(code), inv.ExpiresAt); err != nil {
		return Invite{}, err
	}

	return inv, nil
}

// Join moves the user into the code's household, with their expenses,
// and returns it.
func (s *Service) Join(ctx context.Context, sc models.Scope, code string) (models.Household, error) {
	id, err := s.store.Join(ctx, sc.UserID, HashCode(code))
	if err != nil {
		return models.Household{}, translate(err)
	}

	h, err := s.store.Get(ctx, id)

	return h, translate(err)
}

// Leave moves the user out to a new personal household, with their
// expenses, and returns it.
func (s *Service) Leave(ctx context.Context, sc models.Scope) (models.Household, error) {
	id, err := s.store.Leave(ctx, sc.UserID)
	if err != nil {
		return models.Household{}, translate(err)
	}

	h, err := s.store.Get(ctx, id)

	return h, translate(err)
}

// Remove moves another member out of the household to a personal one,
// with their expenses.
func (s *Service) Remove(ctx context.Context, sc models.Scope, memberID pgtype.UUID) error {
	if memberID == sc.UserID {
		return ErrRemoveSelf
	}

	_, err := s.store.Remove(ctx, sc.HouseholdID, memberID)

	return translate(err)
}

// NewCode returns a random invite code.
func NewCode() string {
	b := make([]byte, codeLength)
	for i := range b {
		// rand.Text-like: uniform over the alphabet by rejection.
		for {
			var one [1]byte
			_, _ = rand.Read(one[:])
			if int(one[0]) < 256-256%len(codeAlphabet) {
				b[i] = codeAlphabet[int(one[0])%len(codeAlphabet)]
				break
			}
		}
	}

	return string(b)
}

// NormalizeCode reads a code as typed: case, spaces and dashes don't
// matter.
func NormalizeCode(code string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\t' {
			return -1
		}

		return r
	}, strings.ToUpper(strings.TrimSpace(code)))
}

// HashCode is the stored form of a code (SHA-256 of its normalized form).
func HashCode(code string) []byte {
	sum := sha256.Sum256([]byte(NormalizeCode(code)))
	return sum[:]
}

func translate(err error) error {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, repo.ErrInviteNotFound):
		return ErrInviteNotFound
	case errors.Is(err, repo.ErrAlreadyMember):
		return ErrAlreadyMember
	case errors.Is(err, repo.ErrLastMember):
		return ErrLastMember
	case errors.Is(err, repo.ErrNotMember):
		return ErrNotMember
	}

	return err
}
