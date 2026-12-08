package auth_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	handlers "sitnis/pkg/handlers/auth"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

var user = identity.User{ID: models.NewID(), SessionID: models.NewID()}

// router authenticates "Bearer good" as user.
func router() *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		switch r.Header.Get("Authorization") {
		case "":
			return nil, auth.ErrNoCredentials
		case "Bearer good":
			return user, nil
		}

		return nil, http.ErrNoCookie // any other error: invalid credentials
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/me", handlers.Me(nil), auth.Require())
	})

	return r
}

func TestMe(t *testing.T) {
	cases := []struct {
		name   string
		header string
		status int
	}{
		{"anonymous", "", http.StatusUnauthorized},
		{"wrong token", "Bearer nope", http.StatusUnauthorized},
		{"valid token", "Bearer good", http.StatusOK},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
			if c.header != "" {
				req.Header.Set("Authorization", c.header)
			}

			rec := httptest.NewRecorder()
			router().ServeHTTP(rec, req)

			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}

			var body struct {
				Data struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			if c.status == http.StatusOK && body.Data.ID != user.PrincipalID() {
				t.Fatalf("id %q, want %q", body.Data.ID, user.PrincipalID())
			}
		})
	}
}
