package app_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/app"
	"sitnis/pkg/identity"
)

type bumps struct {
	households []pgtype.UUID
	all        int
}

func (b *bumps) Bump(h pgtype.UUID) { b.households = append(b.households, h) }
func (b *bumps) BumpAll()           { b.all++ }

func TestBumpCache(t *testing.T) {
	home := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	user := identity.User{ID: pgtype.UUID{Bytes: [16]byte{9}, Valid: true}, HouseholdID: home}

	cases := []struct {
		method, path string
		signedIn     bool
		status       int
		household    bool
		all          bool
	}{
		{"GET", "/api/v1/stats", true, http.StatusNoContent, false, false},
		{"HEAD", "/api/v1/stats", true, http.StatusNoContent, false, false},
		{"POST", "/api/v1/expenses", true, http.StatusNoContent, true, false},
		{"PUT", "/api/v1/expenses/x", true, http.StatusNoContent, true, false},
		{"PATCH", "/api/v1/expenses/x", true, http.StatusNoContent, true, false},
		{"DELETE", "/api/v1/expenses/x", true, http.StatusNoContent, true, false},
		// A failed write may have written some.
		{"POST", "/api/v1/fails", true, http.StatusInternalServerError, true, false},
		{"POST", "/api/v1/household/join", true, http.StatusNoContent, false, true},
		{"POST", "/api/v1/household/leave", true, http.StatusNoContent, false, true},
		{"DELETE", "/api/v1/household/members/x", true, http.StatusNoContent, false, true},
		{"POST", "/api/v1/me/delete", true, http.StatusNoContent, false, true},
		{"POST", "/api/v1/auth/register", false, http.StatusNoContent, false, true},
		// Signed out: no household to bump.
		{"POST", "/api/v1/auth/login", false, http.StatusNoContent, false, false},
	}

	for _, c := range cases {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			b := &bumps{}
			r := sienna.New()
			r.Use(auth.Identify(auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
				if r.Header.Get("Authorization") == "" {
					return nil, auth.ErrNoCredentials
				}
				return user, nil
			})))
			r.Route("/api/v1", func(api *sienna.Router) {
				api.API()
				api.Use(app.BumpCache(b))

				ok := func(w http.ResponseWriter, _ *http.Request) error { return sienna.NoContent(w) }
				for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
					api.Handle(m, "/{path...}", ok)
				}
				api.Post("/fails", func(http.ResponseWriter, *http.Request) error { return http.ErrAbortHandler })
			})

			req := httptest.NewRequest(c.method, c.path, nil)
			if c.signedIn {
				req.Header.Set("Authorization", "Bearer x")
			}

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != c.status {
				t.Fatalf("status %d, want %d", rec.Code, c.status)
			}

			if got := len(b.households) == 1 && b.households[0] == home; got != c.household || (!c.household && len(b.households) > 0) {
				t.Errorf("household bumps %v, want bumped: %v", b.households, c.household)
			}

			if got := b.all > 0; got != c.all {
				t.Errorf("BumpAll %d times, want: %v", b.all, c.all)
			}
		})
	}
}
