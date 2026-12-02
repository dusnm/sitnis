package invites_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/handlers/invites"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	invitesrepo "sitnis/pkg/repositories/invites"
	invitesvc "sitnis/pkg/services/invites"
)

var me = identity.User{ID: models.NewID(), SessionID: models.NewID(), HouseholdID: models.NewID()}

type fake struct {
	left int
	used pgtype.UUID
}

func (f *fake) Create(context.Context, pgtype.UUID) (string, models.Invite, error) {
	if f.left == 0 {
		return "", models.Invite{}, invitesrepo.ErrExhausted
	}

	f.left--
	return "code123", models.Invite{ID: models.NewID(), CreatedAt: time.Now()}, nil
}

func (f *fake) List(context.Context, pgtype.UUID) ([]models.Invite, int, error) {
	return []models.Invite{{ID: f.used, UsedByName: "Marko", UsedAt: time.Now(), CreatedAt: time.Now()}}, f.left, nil
}

func (f *fake) Revoke(_ context.Context, _, id pgtype.UUID) error {
	if id == f.used {
		return invitesrepo.ErrUsed
	}

	return nil
}

func (f *fake) Inviter(_ context.Context, code string) (string, error) {
	if code != "good" {
		return "", invitesvc.ErrNotFound
	}

	return "Ana", nil
}

func serve(svc invites.Service, p auth.Principal, method, path string) *httptest.ResponseRecorder {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}
		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/invites", invites.List(svc))
		api.Post("/invites", invites.Create(svc))
		api.Delete("/invites/{id}", invites.Revoke(svc))
		api.Get("/auth/invites/{code}", invites.Inviter(svc))
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, path, nil))

	return rec
}

func TestInvites(t *testing.T) {
	f := &fake{left: 1, used: models.NewID()}

	rec := serve(f, me, http.MethodPost, "/api/v1/invites")
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"path":"/register?invite=code123"`) || !strings.Contains(rec.Body.String(), `"left":0`) {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, me, http.MethodPost, "/api/v1/invites"); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "invites_exhausted") {
		t.Fatalf("exhausted: %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(f, me, http.MethodGet, "/api/v1/invites")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"used"`) || !strings.Contains(rec.Body.String(), `"used_by":"Marko"`) ||
		!strings.Contains(rec.Body.String(), `"limit":10`) || strings.Contains(rec.Body.String(), "code") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, me, http.MethodDelete, "/api/v1/invites/"+f.used.String()); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "invite_used") {
		t.Fatalf("revoke used: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, me, http.MethodDelete, "/api/v1/invites/"+models.NewID().String()); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", rec.Code)
	}

	if rec := serve(f, nil, http.MethodGet, "/api/v1/invites"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list: %d", rec.Code)
	}
}

func TestInviter(t *testing.T) {
	f := &fake{}
	if rec := serve(f, nil, http.MethodGet, "/api/v1/auth/invites/good"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"invited_by":"Ana"`) {
		t.Fatalf("good: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, nil, http.MethodGet, "/api/v1/auth/invites/bad"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "invalid_invite") {
		t.Fatalf("bad: %d %s", rec.Code, rec.Body.String())
	}
}
