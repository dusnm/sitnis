package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	handlers "sitnis/pkg/handlers/auth"
	"sitnis/pkg/identity"
	authsvc "sitnis/pkg/services/auth"
)

// mailService is a fake EmailService: tokens "good", "taken" and anything else
// (invalid); the reset password "totp" needs a code.
type mailService struct {
	enabled  bool
	verified bool
	err      error
	current  *authsvc.Principal
}

func (m *mailService) EmailEnabled() bool { return m.enabled }

func (m *mailService) VerifyEmail(_ context.Context, token string) (string, error) {
	if token != "good" {
		return "", authsvc.ErrInvalidEmailToken
	}

	return "ana@example.com", nil
}

func (m *mailService) ResendVerification(context.Context, pgtype.UUID) (bool, error) {
	if m.err != nil {
		return false, m.err
	}

	return !m.verified, nil
}

func (m *mailService) ConfirmEmailChange(_ context.Context, token string, current *authsvc.Principal) (string, error) {
	m.current = current

	switch token {
	case "good":
		return "nova@example.com", nil
	case "taken":
		return "", authsvc.ErrEmailTaken
	}

	return "", authsvc.ErrInvalidEmailToken
}

func (m *mailService) ForgotPassword(context.Context, string) error { return m.err }

func (m *mailService) ResetPassword(_ context.Context, token, _, code string, _ netip.Addr) error {
	switch {
	case token != "good":
		return authsvc.ErrInvalidEmailToken
	case code == "":
		return authsvc.ErrTOTPRequired
	case code != "123456":
		return authsvc.ErrInvalidCredentials
	}

	return nil
}

// verifiedUser is a principal that knows whether its address is verified,
// as identity.User does once Phase 3 adds it.
type verifiedUser struct {
	identity.User
	verified bool
}

func (u verifiedUser) IsEmailVerified() bool { return u.verified }

func emailRouter(svc handlers.EmailService) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		switch r.Header.Get("Authorization") {
		case "Bearer good":
			return user, nil
		case "Bearer verified":
			return verifiedUser{User: user, verified: true}, nil
		}

		return nil, auth.ErrNoCredentials
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/me", handlers.Me(svc), auth.Require())
		api.Get("/auth/options", handlers.Options(svc))
		api.Post("/auth/email/verify", handlers.VerifyEmail(svc))
		api.Post("/auth/email/resend", handlers.ResendVerification(svc), auth.Require())
		api.Post("/auth/email/confirm", handlers.ConfirmEmail(svc))
		api.Post("/auth/password/forgot", handlers.ForgotPassword(svc))
		api.Post("/auth/password/reset", handlers.ResetPassword(svc))
	})

	return r
}

type result struct {
	status int
	code   string
	data   map[string]any
}

func call(t *testing.T, svc handlers.EmailService, method, path, bearer, body string) result {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	rec := httptest.NewRecorder()
	emailRouter(svc).ServeHTTP(rec, req)

	var out struct {
		Code string         `json:"code"`
		Data map[string]any `json:"data"`
	}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, rec.Body.String())
		}
	}

	return result{status: rec.Code, code: out.Code, data: out.Data}
}

func TestEmailEndpoints(t *testing.T) {
	on := func() *mailService { return &mailService{enabled: true} }
	withErr := func(err error) *mailService { return &mailService{enabled: true, err: err} }

	cases := []struct {
		name         string
		svc          *mailService
		method, path string
		bearer, body string
		status       int
		code         string
	}{
		{"options", on(), http.MethodGet, "/api/v1/auth/options", "", "", http.StatusOK, ""},
		{"verify", on(), http.MethodPost, "/api/v1/auth/email/verify", "", `{"token":"good"}`, http.StatusOK, ""},
		{"verify bad link", on(), http.MethodPost, "/api/v1/auth/email/verify", "", `{"token":"bad"}`, http.StatusUnprocessableEntity, "invalid_link"},
		{"verify no token", on(), http.MethodPost, "/api/v1/auth/email/verify", "", `{}`, http.StatusUnprocessableEntity, "validation_error"},
		{"resend", on(), http.MethodPost, "/api/v1/auth/email/resend", "good", "", http.StatusAccepted, ""},
		{"resend verified", &mailService{enabled: true, verified: true}, http.MethodPost, "/api/v1/auth/email/resend", "good", "", http.StatusNoContent, ""},
		{"resend anonymous", on(), http.MethodPost, "/api/v1/auth/email/resend", "", "", http.StatusUnauthorized, ""},
		{"resend too often", withErr(authsvc.ErrEmailRateLimited), http.MethodPost, "/api/v1/auth/email/resend", "good", "", http.StatusTooManyRequests, "rate_limited"},
		{"resend email off", withErr(authsvc.ErrEmailDisabled), http.MethodPost, "/api/v1/auth/email/resend", "good", "", http.StatusConflict, "email_disabled"},
		{"confirm", on(), http.MethodPost, "/api/v1/auth/email/confirm", "", `{"token":"good"}`, http.StatusOK, ""},
		{"confirm taken", on(), http.MethodPost, "/api/v1/auth/email/confirm", "", `{"token":"taken"}`, http.StatusConflict, "email_taken"},
		{"confirm bad link", on(), http.MethodPost, "/api/v1/auth/email/confirm", "", `{"token":"bad"}`, http.StatusUnprocessableEntity, "invalid_link"},
		{"forgot", on(), http.MethodPost, "/api/v1/auth/password/forgot", "", `{"email":"ana@example.com"}`, http.StatusAccepted, ""},
		{"forgot bad address", on(), http.MethodPost, "/api/v1/auth/password/forgot", "", `{"email":"ana"}`, http.StatusUnprocessableEntity, "validation_error"},
		{"forgot too often", withErr(authsvc.ErrEmailRateLimited), http.MethodPost, "/api/v1/auth/password/forgot", "", `{"email":"ana@example.com"}`, http.StatusTooManyRequests, "rate_limited"},
		{"forgot email off", withErr(authsvc.ErrEmailDisabled), http.MethodPost, "/api/v1/auth/password/forgot", "", `{"email":"ana@example.com"}`, http.StatusConflict, "email_disabled"},
		{"reset", on(), http.MethodPost, "/api/v1/auth/password/reset", "", `{"token":"good","password":"nova lozinka","totp_code":"123456"}`, http.StatusNoContent, ""},
		{"reset needs code", on(), http.MethodPost, "/api/v1/auth/password/reset", "", `{"token":"good","password":"nova lozinka"}`, http.StatusUnprocessableEntity, "totp_required"},
		{"reset wrong code", on(), http.MethodPost, "/api/v1/auth/password/reset", "", `{"token":"good","password":"nova lozinka","totp_code":"000000"}`, http.StatusUnauthorized, "invalid_credentials"},
		{"reset bad link", on(), http.MethodPost, "/api/v1/auth/password/reset", "", `{"token":"bad","password":"nova lozinka"}`, http.StatusUnprocessableEntity, "invalid_link"},
		{"reset short password", on(), http.MethodPost, "/api/v1/auth/password/reset", "", `{"token":"good","password":"short"}`, http.StatusUnprocessableEntity, "validation_error"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := call(t, c.svc, c.method, c.path, c.bearer, c.body)
			if got.status != c.status || (c.code != "" && got.code != c.code) {
				t.Fatalf("got %d %q, want %d %q", got.status, got.code, c.status, c.code)
			}
		})
	}
}

func TestOptionsAndVerifyBodies(t *testing.T) {
	if got := call(t, &mailService{enabled: true}, http.MethodGet, "/api/v1/auth/options", "", ""); got.data["email"] != true {
		t.Fatalf("options %+v", got.data)
	}

	if got := call(t, &mailService{}, http.MethodGet, "/api/v1/auth/options", "", ""); got.data["email"] != false {
		t.Fatalf("options %+v", got.data)
	}

	if got := call(t, &mailService{}, http.MethodPost, "/api/v1/auth/email/verify", "", `{"token":"good"}`); got.data["email"] != "ana@example.com" {
		t.Fatalf("verify %+v", got.data)
	}
}

// Confirming signed in passes the caller's session, so it is kept.
func TestConfirmEmailPassesCaller(t *testing.T) {
	svc := &mailService{enabled: true}

	call(t, svc, http.MethodPost, "/api/v1/auth/email/confirm", "", `{"token":"good"}`)
	if svc.current != nil {
		t.Fatalf("signed out, current %+v", svc.current)
	}

	call(t, svc, http.MethodPost, "/api/v1/auth/email/confirm", "good", `{"token":"good"}`)
	if svc.current == nil || svc.current.SessionID != user.SessionID {
		t.Fatalf("signed in, current %+v", svc.current)
	}
}

func TestMeEmail(t *testing.T) {
	cases := []struct {
		name               string
		enabled            bool
		bearer             string
		verified, required bool
	}{
		{"email off", false, "verified", true, false},
		{"unverified", true, "good", false, true},
		{"verified", true, "verified", true, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := call(t, &mailService{enabled: c.enabled}, http.MethodGet, "/api/v1/me", c.bearer, "")
			if got.status != http.StatusOK || got.data["email_verified"] != c.verified ||
				got.data["email_required"] != c.required || got.data["id"] != user.PrincipalID() {
				t.Fatalf("me %d %+v", got.status, got.data)
			}
		})
	}
}
