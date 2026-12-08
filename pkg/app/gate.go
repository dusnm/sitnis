package app

import (
	"net/http"
	"strings"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	"sitnis/pkg/handlers/handlererrors"
	authsvc "sitnis/pkg/services/auth"
)

// apiPrefix is where the API is mounted.
const apiPrefix = "/api/v1"

// EmailVerifier is a principal that knows whether its address is verified;
// identity.User implements it.
type EmailVerifier interface {
	IsEmailVerified() bool
}

// Gate keeps signed-in users whose email address is unverified out of the
// API while the server sends email (enabled): any API request outside
// GateAllows answers 403 with code email_unverified. Anonymous requests
// pass (routes requiring sign-in still refuse them), as does everything
// when enabled is false. A principal that can't say whether its address
// is verified counts as unverified. Use it after auth.Identify.
func Gate(enabled bool) sienna.Middleware {
	return func(next sienna.HandlerFunc) sienna.HandlerFunc {
		if !enabled {
			return next
		}

		return func(w http.ResponseWriter, r *http.Request) error {
			p := auth.Current(r.Context())
			if p == nil || GateAllows(r.Method, r.URL.Path) {
				return next(w, r)
			}

			if v, ok := p.(EmailVerifier); ok && v.IsEmailVerified() {
				return next(w, r)
			}

			return handlererrors.Map(authsvc.ErrEmailUnverified)
		}
	}
}

// GateAllows reports whether a user with an unverified address may make a
// request: what verifying needs (reading the account, changing a mistyped
// address, resending the link, signing out, managing sessions, interface
// settings), the routes that need no sign-in, and anything outside the API.
func GateAllows(method, path string) bool {
	rest, ok := strings.CutPrefix(path, apiPrefix)
	if !ok || (rest != "" && rest[0] != '/') {
		return true
	}

	rest = strings.TrimSuffix(rest, "/")
	if method == http.MethodHead {
		method = http.MethodGet
	}

	switch method + " " + rest {
	case "GET /me",
		"GET /profile",
		"GET /settings", "PUT /settings",
		"PUT /profile/email",
		"POST /auth/logout",
		"POST /auth/refresh",
		"GET /auth/sessions", "DELETE /auth/sessions",
		// Deleting the account is open to everyone, address confirmed or not.
		"POST /me/delete",
		// No sign-in needed.
		"GET /privacy",
		"GET /auth/options",
		"POST /auth/register", "POST /auth/login", "POST /auth/login/totp",
		"POST /auth/password/forgot", "POST /auth/password/reset":
		return true
	}

	switch method {
	case http.MethodPost:
		return oneSegmentAfter(rest, "/auth/email/")
	case http.MethodDelete:
		return oneSegmentAfter(rest, "/auth/sessions/")
	case http.MethodGet:
		if id, ok := strings.CutPrefix(rest, "/users/"); ok {
			id, ok = strings.CutSuffix(id, "/photo")
			return ok && id != "" && !strings.Contains(id, "/")
		}

		return oneSegmentAfter(rest, "/auth/invites/")
	}

	return false
}

// oneSegmentAfter reports whether path is prefix followed by one
// non-empty path segment.
func oneSegmentAfter(path, prefix string) bool {
	seg, ok := strings.CutPrefix(path, prefix)
	return ok && seg != "" && !strings.Contains(seg, "/")
}
