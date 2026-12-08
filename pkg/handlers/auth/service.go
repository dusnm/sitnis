// Package auth implements the authentication endpoints.
package auth

import (
	"context"
	"net/http"
	"net/netip"
	"strings"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	authsvc "sitnis/pkg/services/auth"
)

// Service is what the handlers need from *services/auth.Service.
type Service interface {
	Register(ctx context.Context, email, displayName, password, invite string, c authsvc.Client) (authsvc.Session, error)
	Login(ctx context.Context, email, password string, c authsvc.Client) (authsvc.Session, error)
	VerifyTOTP(ctx context.Context, pendingToken, code string, ip netip.Addr) (authsvc.Session, error)
	Refresh(ctx context.Context, token string, ip netip.Addr) (authsvc.Session, error)
	Logout(ctx context.Context, p authsvc.Principal) error
	Sessions(ctx context.Context, userID pgtype.UUID) ([]models.Session, error)
	RevokeSession(ctx context.Context, userID, sessionID pgtype.UUID) error
	RevokeOtherSessions(ctx context.Context, p authsvc.Principal) (int64, error)
	ChangePassword(ctx context.Context, p authsvc.Principal, current, next, code string) error
	StartTOTP(ctx context.Context, userID pgtype.UUID, algorithm string) (authsvc.TOTPSetup, error)
	ConfirmTOTP(ctx context.Context, p authsvc.Principal, secret, algorithm, code string) error
	DisableTOTP(ctx context.Context, p authsvc.Principal, password, code string) error
	DeleteAccount(ctx context.Context, p authsvc.Principal, password, code, confirm string, giveTo pgtype.UUID) error
}

const maxBody = 16 << 10

// Devices: each browser gets a random ID in a long-lived cookie the first
// time it signs in; apps send their own in a header. Sessions record it,
// and interface settings are kept per user and device. It is not a
// credential: it only picks which of the user's own settings apply.
const (
	DeviceCookie = "sitnis_device"
	DeviceHeader = "X-Device-ID"
	// deviceMaxAge is 400 days, the longest browsers keep a cookie.
	deviceMaxAge = 400 * 24 * 60 * 60
)

// device is the request's device ID: from DeviceHeader, else
// DeviceCookie, else a new one. fromHeader tells rememberDevice to leave
// cookies alone (an app keeps its own ID).
type device struct {
	id         pgtype.UUID
	fromHeader bool
}

func deviceOf(r *http.Request) device {
	parse := func(s string) (pgtype.UUID, bool) {
		var id pgtype.UUID
		return id, id.Scan(strings.TrimSpace(s)) == nil && id.Valid
	}

	if id, ok := parse(r.Header.Get(DeviceHeader)); ok {
		return device{id: id, fromHeader: true}
	}

	if c, err := r.Cookie(DeviceCookie); err == nil {
		if id, ok := parse(c.Value); ok {
			return device{id: id}
		}
	}

	return device{id: models.NewID()}
}

// rememberDevice sets (or renews) the device cookie after a successful
// sign-in, so an active browser keeps its ID.
func rememberDevice(w http.ResponseWriter, r *http.Request, d device) {
	if d.fromHeader {
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     DeviceCookie,
		Value:    d.id.String(),
		Path:     "/",
		MaxAge:   deviceMaxAge,
		HttpOnly: true,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	})
}

// client describes where the request comes from: its User-Agent header
// as sent, the client address and the device.
func client(r *http.Request, d device) authsvc.Client {
	return authsvc.Client{UserAgent: r.UserAgent(), IP: sienna.ClientIP(r.Context()), DeviceID: d.id}
}

// currentUser returns the signed-in user; routes using it require
// authentication, so a missing user is an internal error.
func currentUser(r *http.Request) (identity.User, error) {
	u, ok := identity.CurrentUser(r.Context())
	if !ok {
		return identity.User{}, sienna.Unauthorized("Authentication is required.")
	}

	return u, nil
}
