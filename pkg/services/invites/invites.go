// Package invites issues registration invites: links with a random code
// that let someone create an account. Each user may issue
// models.InvitesPerUser; `sitnis invite` makes ones without a creator.
package invites

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	invitesrepo "sitnis/pkg/repositories/invites"
)

// ErrNotFound means a code is unknown, used or revoked.
var ErrNotFound = errors.New("invite not found")

// codeBytes of randomness: 22 base64url characters.
const codeBytes = 16

// NewCode returns a fresh random code.
func NewCode() string {
	b := make([]byte, codeBytes)
	_, _ = rand.Read(b) // never fails (Go 1.24+)

	return base64.RawURLEncoding.EncodeToString(b)
}

// Hash is what the database keeps of a code.
func Hash(code string) []byte {
	h := sha256.Sum256([]byte(strings.TrimSpace(code)))
	return h[:]
}

// Path is the registration link's path for a code.
func Path(code string) string {
	return "/register?invite=" + code
}

// Store persists invites; *repositories/invites.Repository implements it.
type Store interface {
	Create(ctx context.Context, createdBy pgtype.UUID, codeHash []byte) (models.Invite, error)
	Left(ctx context.Context, userID pgtype.UUID) (int, error)
	List(ctx context.Context, userID pgtype.UUID) ([]models.Invite, error)
	Revoke(ctx context.Context, userID, id pgtype.UUID) error
	Inviter(ctx context.Context, codeHash []byte) (string, error)
}

// Service issues and revokes invites.
type Service struct {
	store Store
}

// New creates the service.
func New(store Store) *Service {
	return &Service{store: store}
}

// Create issues an invite by userID (invalid: one without a creator and
// outside any limit). The code is only known now; the database keeps its
// hash. invitesrepo.ErrExhausted when the user has none left.
func (s *Service) Create(ctx context.Context, userID pgtype.UUID) (string, models.Invite, error) {
	code := NewCode()
	inv, err := s.store.Create(ctx, userID, Hash(code))

	return code, inv, err
}

// List returns the user's invites and how many they may still issue.
func (s *Service) List(ctx context.Context, userID pgtype.UUID) ([]models.Invite, int, error) {
	list, err := s.store.List(ctx, userID)
	if err != nil {
		return nil, 0, err
	}

	left, err := s.store.Left(ctx, userID)

	return list, left, err
}

// Revoke revokes one of the user's unused invites.
func (s *Service) Revoke(ctx context.Context, userID, id pgtype.UUID) error {
	return s.store.Revoke(ctx, userID, id)
}

// Inviter returns who made a usable invite ("" for `sitnis invite`), or
// ErrNotFound.
func (s *Service) Inviter(ctx context.Context, code string) (string, error) {
	if strings.TrimSpace(code) == "" {
		return "", ErrNotFound
	}

	name, err := s.store.Inviter(ctx, Hash(code))
	if errors.Is(err, invitesrepo.ErrInvalid) {
		return "", ErrNotFound
	}

	return name, err
}
