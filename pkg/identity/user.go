// Package identity holds the application's authenticator and principal.
package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	authsvc "sitnis/pkg/services/auth"
)

// Member is a principal acting on a household's data: a signed-in user
// and their household.
type Member interface {
	auth.Principal
	Scope() models.Scope
}

// User is a signed-in user, authenticated by a session token.
type User struct {
	ID pgtype.UUID
	// SessionID is the session the request's token belongs to.
	SessionID pgtype.UUID
	// HouseholdID is the household the user is in (every user is in
	// one), read when the request is authenticated.
	HouseholdID pgtype.UUID
	// EmailVerified is whether the user's address is confirmed, read
	// when the request is authenticated (see app.Gate).
	EmailVerified bool
	// IsAdmin is whether the user administers the instance
	// (users.is_admin), read when the request is authenticated, so a
	// revoke takes effect on the next request.
	IsAdmin bool
}

// IsEmailVerified reports whether the user's address is confirmed.
func (u User) IsEmailVerified() bool { return u.EmailVerified }

// IsAdministrator reports whether the user administers the instance.
func (u User) IsAdministrator() bool { return u.IsAdmin }

// PrincipalID implements auth.Principal.
func (u User) PrincipalID() string { return "user:" + u.ID.String() }

// Scope implements Member.
func (u User) Scope() models.Scope { return models.Scope{UserID: u.ID, HouseholdID: u.HouseholdID} }

// Principal is the auth service's view of the user.
func (u User) Principal() authsvc.Principal {
	return authsvc.Principal{UserID: u.ID, SessionID: u.SessionID, EmailVerified: u.EmailVerified}
}

// Scope returns the user making the request and their household, if a
// user is signed in. Members can read and change all of the household's
// expenses; what they add is theirs.
func Scope(ctx context.Context) (models.Scope, bool) {
	m, ok := auth.Current(ctx).(Member)
	if !ok {
		return models.Scope{}, false
	}

	s := m.Scope()
	if !s.UserID.Valid || !s.HouseholdID.Valid {
		return models.Scope{}, false
	}

	return s, true
}

// CurrentUser returns the signed-in user making the request, if any.
func CurrentUser(ctx context.Context) (User, bool) {
	return auth.From[User](ctx)
}

// Authenticator checks session tokens; *services/auth.Service implements
// it.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (authsvc.Principal, error)
}

// Households finds a user's household and whether they are an
// administrator; *repositories/households.Repository implements it.
type Households interface {
	Membership(ctx context.Context, userID pgtype.UUID) (pgtype.UUID, bool, error)
}

// Sessions authenticates "Authorization: Bearer <session token>". It
// implements auth.Authenticator and auth.Challenger.
type Sessions struct {
	auth       Authenticator
	households Households
}

// NewSessions creates the authenticator.
func NewSessions(a Authenticator, households Households) *Sessions {
	return &Sessions{auth: a, households: households}
}

var errMalformedHeader = errors.New("malformed authorization header")

// BearerToken returns the token from an "Authorization: Bearer" header.
func BearerToken(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", auth.ErrNoCredentials
	}

	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || strings.TrimSpace(tok) == "" {
		return "", errMalformedHeader
	}

	return strings.TrimSpace(tok), nil
}

// Authenticate implements auth.Authenticator.
func (s *Sessions) Authenticate(r *http.Request) (auth.Principal, error) {
	tok, err := BearerToken(r)
	if err != nil {
		return nil, err
	}

	p, err := s.auth.Authenticate(r.Context(), tok)
	if errors.Is(err, authsvc.ErrPendingToken) {
		// A pending token (login waiting for TOTP) authenticates nothing
		// but the TOTP step, which reads it itself; it is not an invalid
		// credential to log.
		return nil, auth.ErrNoCredentials
	}

	if err != nil {
		return nil, err
	}

	// Read on every request: a join or leave, or a grant or revoke of
	// admin, takes effect at once.
	household, admin, err := s.households.Membership(r.Context(), p.UserID)
	if err != nil {
		return nil, fmt.Errorf("finding the user's household: %w", err)
	}

	return User{ID: p.UserID, SessionID: p.SessionID, HouseholdID: household, EmailVerified: p.EmailVerified, IsAdmin: admin}, nil
}

// Challenge implements auth.Challenger.
func (s *Sessions) Challenge() string { return `Bearer realm="sitnis"` }
