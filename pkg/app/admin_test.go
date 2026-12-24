package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	"sitnis/pkg/app"
	"sitnis/pkg/identity"
)

func TestRequireAdmin(t *testing.T) {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		switch r.Header.Get("Authorization") {
		case "Bearer admin":
			return identity.User{IsAdmin: true}, nil
		case "Bearer user":
			return identity.User{}, nil
		case "Bearer plain":
			return plain{}, nil
		}

		return nil, auth.ErrNoCredentials
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		ok := func(w http.ResponseWriter, _ *http.Request) error { return sienna.NoContent(w) }
		api.Get("/admin/overview", ok, auth.Require(), app.RequireAdmin())
	})

	cases := []struct {
		bearer string
		status int
		code   string
	}{
		{"admin", http.StatusNoContent, ""},
		{"user", http.StatusForbidden, "admin_only"},
		{"plain", http.StatusForbidden, "admin_only"},
		{"", http.StatusUnauthorized, ""},
	}

	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil)
		if c.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+c.bearer)
		}

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != c.status {
			t.Errorf("%q: status %d, want %d (%s)", c.bearer, rec.Code, c.status, rec.Body)
			continue
		}

		if c.code != "" {
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != c.code {
				t.Errorf("%q: body %s, want code %s", c.bearer, rec.Body, c.code)
			}
		}
	}
}
