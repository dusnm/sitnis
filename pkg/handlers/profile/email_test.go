package profile_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	"sitnis/pkg/handlers/profile"
	authsvc "sitnis/pkg/services/auth"
)

// emailChanger fails with err, or records the request.
type emailChanger struct {
	err      error
	got      authsvc.Principal
	newEmail string
}

func (c *emailChanger) RequestEmailChange(_ context.Context, p authsvc.Principal, newEmail, _ string) error {
	c.got, c.newEmail = p, newEmail
	return c.err
}

func TestChangeEmail(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		signed bool
		body   string
		status int
		code   string
	}{
		{"sent", nil, true, `{"email":"nova@example.com","password":"tajna"}`, http.StatusAccepted, ""},
		{"anonymous", nil, false, `{"email":"nova@example.com","password":"tajna"}`, http.StatusUnauthorized, "unauthenticated"},
		{"not an address", nil, true, `{"email":"nova","password":"tajna"}`, http.StatusUnprocessableEntity, "validation_error"},
		{"no password", nil, true, `{"email":"nova@example.com"}`, http.StatusUnprocessableEntity, "validation_error"},
		{"wrong password", authsvc.ErrInvalidCredentials, true, `{"email":"nova@example.com","password":"x"}`, http.StatusUnauthorized, "invalid_credentials"},
		{"disposable", authsvc.ErrDisposableEmail, true, `{"email":"a@mailinator.com","password":"tajna"}`, http.StatusUnprocessableEntity, "disposable_email"},
		{"same", authsvc.ErrSameEmail, true, `{"email":"ana@example.com","password":"tajna"}`, http.StatusUnprocessableEntity, "same_email"},
		{"taken", authsvc.ErrEmailTaken, true, `{"email":"zauzeta@example.com","password":"tajna"}`, http.StatusConflict, "email_taken"},
		{"email off", authsvc.ErrEmailDisabled, true, `{"email":"nova@example.com","password":"tajna"}`, http.StatusConflict, "email_disabled"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &emailChanger{err: c.err}

			r := sienna.New()
			r.Use(auth.Identify(auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
				if r.Header.Get("Authorization") == "" {
					return nil, auth.ErrNoCredentials
				}

				return me, nil
			})))
			r.Route("/api/v1", func(api *sienna.Router) {
				api.API()
				api.Put("/profile/email", profile.ChangeEmail(svc), auth.Require())
			})

			req := httptest.NewRequest(http.MethodPut, "/api/v1/profile/email", strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			if c.signed {
				req.Header.Set("Authorization", "Bearer x")
			}

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			var problem struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &problem)

			if rec.Code != c.status || problem.Code != c.code {
				t.Fatalf("got %d %q, want %d %q: %s", rec.Code, problem.Code, c.status, c.code, rec.Body.String())
			}

			if c.status == http.StatusAccepted && (svc.got != me.Principal() || svc.newEmail != "nova@example.com") {
				t.Fatalf("request %+v %q", svc.got, svc.newEmail)
			}
		})
	}
}
