package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	handlers "sitnis/pkg/handlers/auth"
	authsvc "sitnis/pkg/services/auth"
)

// deletion checks the phrase like the service and answers err otherwise;
// other methods aren't used.
type deletion struct {
	handlers.Service
	err    error
	calls  int
	giveTo pgtype.UUID
}

func (d *deletion) DeleteAccount(_ context.Context, p authsvc.Principal, password, _, confirm string, giveTo pgtype.UUID) error {
	if p.UserID != user.ID || password == "" {
		panic("wrong principal or password")
	}

	if strings.ToLower(strings.TrimSpace(confirm)) != authsvc.DeletePhrase {
		return authsvc.ErrConfirmationRequired
	}

	d.calls++
	d.giveTo = giveTo

	return d.err
}

func TestDeleteAccountEndpoint(t *testing.T) {
	member := "01a256ff-eb41-7d34-93b2-49074554096a"
	cases := []struct {
		name   string
		body   string
		err    error
		status int
		code   string
		calls  int
	}{
		{"deleted", `{"password":"p","confirm":"obriši moj nalog","give_to":"` + member + `"}`, nil, http.StatusNoContent, "", 1},
		{"wrong phrase", `{"password":"p","confirm":"da"}`, nil, http.StatusUnprocessableEntity, "confirmation_required", 0},
		{"bad give_to", `{"password":"p","confirm":"obriši moj nalog","give_to":"Marko"}`, nil, http.StatusUnprocessableEntity, "", 0},
		{"no password", `{"confirm":"obriši moj nalog"}`, nil, http.StatusUnprocessableEntity, "", 0},
		{"export pending", `{"password":"p","confirm":"obriši moj nalog"}`, authsvc.ErrExportPending, http.StatusConflict, "export_pending", 1},
		{"not a member", `{"password":"p","confirm":"obriši moj nalog","give_to":"` + member + `"}`, authsvc.ErrGiveToNotMember, http.StatusUnprocessableEntity, "owner_not_member", 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &deletion{err: c.err}
			r := sienna.New()
			r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) { return user, nil })))
			r.Route("/api/v1", func(api *sienna.Router) {
				api.API()
				api.Post("/me/delete", handlers.DeleteAccount(svc), auth.Require())
			})

			req := httptest.NewRequest(http.MethodPost, "/api/v1/me/delete", strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != c.status || svc.calls != c.calls {
				t.Fatalf("status %d, %d calls; want %d, %d: %s", rec.Code, svc.calls, c.status, c.calls, rec.Body.String())
			}

			if c.code != "" {
				var out struct {
					Code string `json:"code"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Code != c.code {
					t.Fatalf("code %q, want %q: %v", out.Code, c.code, err)
				}
			}

			if c.status == http.StatusNoContent && svc.giveTo.String() != member {
				t.Fatalf("give_to %v", svc.giveTo)
			}
		})
	}
}
