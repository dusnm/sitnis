package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	"sitnis/pkg/app"
)

func TestGateAllows(t *testing.T) {
	allowed := []string{
		"GET /api/v1/me",
		"HEAD /api/v1/me",
		"GET /api/v1/profile",
		"GET /api/v1/settings",
		"PUT /api/v1/settings",
		"PUT /api/v1/profile/email",
		"POST /api/v1/auth/email/verify",
		"POST /api/v1/auth/email/resend",
		"POST /api/v1/auth/email/confirm",
		"POST /api/v1/auth/logout",
		"POST /api/v1/auth/refresh",
		"GET /api/v1/auth/sessions",
		"DELETE /api/v1/auth/sessions",
		"DELETE /api/v1/auth/sessions/0192f0c4-0000-7000-8000-000000000000",
		"GET /api/v1/users/0192f0c4-0000-7000-8000-000000000000/photo",
		"GET /api/v1/auth/options",
		"POST /api/v1/auth/register",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/login/totp",
		"POST /api/v1/auth/password/forgot",
		"POST /api/v1/auth/password/reset",
		"GET /api/v1/auth/invites/abc",
		// Outside the API.
		"GET /",
		"GET /verify-email",
		"GET /.well-known/jwks.json",
		"GET /healthz",
	}

	denied := []string{
		"PUT /api/v1/profile",
		"PUT /api/v1/profile/photo",
		"DELETE /api/v1/profile/photo",
		"GET /api/v1/expenses",
		"POST /api/v1/expenses",
		"GET /api/v1/stats",
		"POST /api/v1/household/join",
		"POST /api/v1/invites",
		"POST /api/v1/auth/password",
		"POST /api/v1/auth/totp/setup",
		"GET /api/v1/auth/email/verify",
		"POST /api/v1/auth/email",
		"POST /api/v1/auth/email/verify/extra",
		"GET /api/v1/users/x/photo/extra",
		"GET /api/v1/users//photo",
		"PUT /api/v1/me",
		"GET /api/v1/notifications",
		"GET /api/v1/monthly-reports/x/pdf",
		"GET /api/v1",
	}

	check := func(req string, want bool) {
		t.Helper()

		var method, path string
		for i := range req {
			if req[i] == ' ' {
				method, path = req[:i], req[i+1:]
				break
			}
		}

		if got := app.GateAllows(method, path); got != want {
			t.Errorf("GateAllows(%s) = %v, want %v", req, got, want)
		}
	}

	for _, r := range allowed {
		check(r, true)
	}

	for _, r := range denied {
		check(r, false)
	}
}

type principal struct{ verified bool }

func (principal) PrincipalID() string     { return "user:test" }
func (p principal) IsEmailVerified() bool { return p.verified }

// plain is a principal that can't tell whether its address is verified.
type plain struct{}

func (plain) PrincipalID() string { return "user:plain" }

func gated(enabled bool) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		switch r.Header.Get("Authorization") {
		case "Bearer verified":
			return principal{verified: true}, nil
		case "Bearer unverified":
			return principal{}, nil
		case "Bearer plain":
			return plain{}, nil
		}

		return nil, auth.ErrNoCredentials
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Use(app.Gate(enabled))

		ok := func(w http.ResponseWriter, _ *http.Request) error { return sienna.NoContent(w) }
		api.Get("/me", ok, auth.Require())
		api.Get("/expenses", ok, auth.Require())
		api.Get("/auth/options", ok)
	})

	return r
}

func TestGate(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		bearer  string
		path    string
		status  int
	}{
		{"verified", true, "verified", "/api/v1/expenses", http.StatusNoContent},
		{"unverified", true, "unverified", "/api/v1/expenses", http.StatusForbidden},
		{"unknown principal", true, "plain", "/api/v1/expenses", http.StatusForbidden},
		{"unverified, allowed route", true, "unverified", "/api/v1/me", http.StatusNoContent},
		{"unverified, public route", true, "unverified", "/api/v1/auth/options", http.StatusNoContent},
		{"anonymous", true, "", "/api/v1/expenses", http.StatusUnauthorized},
		{"anonymous, public route", true, "", "/api/v1/auth/options", http.StatusNoContent},
		{"email off", false, "unverified", "/api/v1/expenses", http.StatusNoContent},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, c.path, nil)
			if c.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+c.bearer)
			}

			rec := httptest.NewRecorder()
			gated(c.enabled).ServeHTTP(rec, req)

			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}

			if c.status == http.StatusForbidden {
				var p struct {
					Code string `json:"code"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Code != "email_unverified" {
					t.Fatalf("problem %s", rec.Body.String())
				}
			}
		})
	}
}
