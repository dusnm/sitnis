package profile_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/handlers/profile"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/services/users"
	"sitnis/pkg/storage"
)

var me = identity.User{ID: models.NewID(), SessionID: models.NewID(), HouseholdID: models.NewID()}

type fake struct {
	user     models.User
	uploaded []byte
	visible  map[pgtype.UUID]bool
}

func (f *fake) Profile(context.Context, pgtype.UUID) (users.Profile, error) {
	return users.Profile{User: f.user, TOTPEnabled: true, InvitesLeft: 7}, nil
}

func (f *fake) SetDisplayName(_ context.Context, _ pgtype.UUID, name string) (models.User, error) {
	f.user.DisplayName = name
	return f.user, nil
}

func (f *fake) SetCurrency(_ context.Context, _ pgtype.UUID, c string) error {
	f.user.Currency = c
	return nil
}

func (f *fake) SetSecondaryCurrency(_ context.Context, _ pgtype.UUID, c string) error {
	if c != "" && c == f.user.Currency {
		return users.ErrSameCurrency
	}
	f.user.SecondaryCurrency = c
	return nil
}

func (f *fake) SetReportScope(_ context.Context, _ pgtype.UUID, s models.ReportScope) error {
	f.user.ReportScope = s
	return nil
}

func (f *fake) SetAppPrefs(_ context.Context, _ pgtype.UUID, change func(models.AppPrefs) models.AppPrefs) error {
	f.user.AppPrefs = change(f.user.AppPrefs)

	return nil
}

func (f *fake) SetEmailPrefs(_ context.Context, _ pgtype.UUID, change func(models.EmailPrefs) models.EmailPrefs) error {
	f.user.EmailPrefs = change(f.user.EmailPrefs)
	return nil
}

func (f *fake) SetPhoto(_ context.Context, _ pgtype.UUID, b []byte) (models.User, error) {
	if !bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
		return models.User{}, users.ErrInvalidPhoto
	}

	f.uploaded = b
	f.user.PhotoKey = "users/x/photo-v2.jpg"

	return f.user, nil
}

func (f *fake) DeletePhoto(context.Context, pgtype.UUID) error {
	f.user.PhotoKey = ""
	return nil
}

func (f *fake) Photo(_ context.Context, _, userID pgtype.UUID) (io.ReadCloser, storage.Info, string, error) {
	if !f.visible[userID] {
		return nil, storage.Info{}, "", users.ErrNotFound
	}

	return io.NopCloser(strings.NewReader("jpeg")), storage.Info{ContentType: "image/jpeg", Size: 4}, "v2", nil
}

func serve(svc profile.Service, p auth.Principal, method, path string, body io.Reader, header map[string]string) *httptest.ResponseRecorder {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}
		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/profile", profile.Get(svc))
		api.Put("/profile", profile.Put(svc))
		api.Put("/profile/photo", profile.PutPhoto(svc))
		api.Delete("/profile/photo", profile.DeletePhoto(svc))
		api.Get("/users/{id}/photo", profile.Photo(svc))
	})

	req := httptest.NewRequest(method, path, body)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func TestProfile(t *testing.T) {
	f := &fake{user: models.User{ID: me.ID, Email: "ana@example.com", DisplayName: "Ana"}}

	rec := serve(f, me, http.MethodGet, "/api/v1/profile", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totp_enabled":true`) ||
		!strings.Contains(rec.Body.String(), `"invites":{"limit":10,"left":7}`) || strings.Contains(rec.Body.String(), "photo_version") {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body.String())
	}

	json := map[string]string{"Content-Type": "application/json"}
	rec = serve(f, me, http.MethodPut, "/api/v1/profile", strings.NewReader(`{"display_name": "Ana Marić"}`), json)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"display_name":"Ana Marić"`) {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, me, http.MethodPut, "/api/v1/profile", strings.NewReader(`{"display_name": "  "}`), json); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank name: %d", rec.Code)
	}

	if rec := serve(f, nil, http.MethodGet, "/api/v1/profile", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
}

func TestPhotoUpload(t *testing.T) {
	f := &fake{user: models.User{ID: me.ID}}

	rec := serve(f, me, http.MethodPut, "/api/v1/profile/photo", bytes.NewReader([]byte{0xFF, 0xD8, 0xFF, 1, 2}), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"photo_version":"v2"`) || len(f.uploaded) != 5 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, me, http.MethodPut, "/api/v1/profile/photo", strings.NewReader("<svg/>"), nil); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "invalid_photo") {
		t.Fatalf("not an image: %d %s", rec.Code, rec.Body.String())
	}

	big := bytes.NewReader(make([]byte, users.MaxPhotoSize+1))
	if rec := serve(f, me, http.MethodPut, "/api/v1/profile/photo", big, nil); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large: %d %s", rec.Code, rec.Body.String())
	}

	if rec := serve(f, me, http.MethodDelete, "/api/v1/profile/photo", nil, nil); rec.Code != http.StatusNoContent || f.user.PhotoKey != "" {
		t.Fatalf("delete: %d", rec.Code)
	}
}

func TestPhotoServing(t *testing.T) {
	mate, stranger := models.NewID(), models.NewID()
	f := &fake{visible: map[pgtype.UUID]bool{mate: true}}

	rec := serve(f, me, http.MethodGet, "/api/v1/users/"+mate.String()+"/photo", nil, nil)
	h := rec.Header()
	if rec.Code != http.StatusOK || rec.Body.String() != "jpeg" || h.Get("Content-Type") != "image/jpeg" || h.Get("ETag") != `"v2"` ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(h.Get("Content-Security-Policy"), "default-src 'none'") ||
		!strings.HasPrefix(h.Get("Cache-Control"), "private") {
		t.Fatalf("photo: %d %v", rec.Code, h)
	}

	// The bare URL, or one naming an old version, is revalidated; the
	// current version's may be kept.
	for path, want := range map[string]string{
		"/photo": "private, no-cache", "/photo?v=v1": "private, no-cache", "/photo?v=v2": "private, max-age=31536000, immutable",
	} {
		if got := serve(f, me, http.MethodGet, "/api/v1/users/"+mate.String()+path, nil, nil).Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control %q, want %q", path, got, want)
		}
	}

	if rec := serve(f, me, http.MethodGet, "/api/v1/users/"+mate.String()+"/photo", nil, map[string]string{"If-None-Match": `"v2"`}); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("If-None-Match: %d", rec.Code)
	}

	for _, path := range []string{"/api/v1/users/" + stranger.String() + "/photo", "/api/v1/users/nope/photo"} {
		if rec := serve(f, me, http.MethodGet, path, nil, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
}

func TestSecondaryCurrency(t *testing.T) {
	f := &fake{user: models.User{ID: me.ID, Email: "ana@example.com", DisplayName: "Ana", Currency: "RSD"}}
	json := map[string]string{"Content-Type": "application/json"}
	put := func(body string) *httptest.ResponseRecorder {
		return serve(f, me, http.MethodPut, "/api/v1/profile", strings.NewReader(body), json)
	}

	if rec := put(`{"display_name": "Ana", "secondary_currency": "EUR"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"secondary_currency":"EUR"`) {
		t.Fatalf("set EUR: %d %s", rec.Code, rec.Body.String())
	}

	// Left out: unchanged.
	if rec := put(`{"display_name": "Ana"}`); !strings.Contains(rec.Body.String(), `"secondary_currency":"EUR"`) {
		t.Fatalf("omitted: %s", rec.Body.String())
	}

	if rec := put(`{"display_name": "Ana", "secondary_currency": "RSD"}`); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), `"same_currency"`) {
		t.Fatalf("same as display: %d %s", rec.Code, rec.Body.String())
	}

	if rec := put(`{"display_name": "Ana", "secondary_currency": "JPY"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("JPY: %d", rec.Code)
	}

	if rec := put(`{"display_name": "Ana", "secondary_currency": ""}`); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "secondary_currency") {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEmailNotifications(t *testing.T) {
	f := &fake{user: models.User{ID: me.ID, DisplayName: "Ana", EmailPrefs: models.AllEmailPrefs()}}
	json := map[string]string{"Content-Type": "application/json"}

	rec := serve(f, me, http.MethodGet, "/api/v1/profile", nil, nil)
	if !strings.Contains(rec.Body.String(), `"email_notifications":{"monthly_report":true,"security":true,"household":true}`) {
		t.Fatalf("GET: %s", rec.Body.String())
	}

	// Only the fields sent change.
	rec = serve(f, me, http.MethodPut, "/api/v1/profile",
		strings.NewReader(`{"display_name": "Ana", "email_notifications": {"security": false}}`), json)
	if rec.Code != http.StatusOK || f.user.EmailPrefs != (models.EmailPrefs{Reports: true, Household: true}) ||
		!strings.Contains(rec.Body.String(), `"email_notifications":{"monthly_report":true,"security":false,"household":true}`) {
		t.Fatalf("PUT security off: %d %s, %+v", rec.Code, rec.Body.String(), f.user.EmailPrefs)
	}

	rec = serve(f, me, http.MethodPut, "/api/v1/profile",
		strings.NewReader(`{"display_name": "Ana", "email_notifications": {"monthly_report": false, "security": true}}`), json)
	if rec.Code != http.StatusOK || f.user.EmailPrefs != (models.EmailPrefs{Security: true, Household: true}) {
		t.Fatalf("PUT two fields: %d, %+v", rec.Code, f.user.EmailPrefs)
	}

	// Omitted, they stay as they are.
	rec = serve(f, me, http.MethodPut, "/api/v1/profile", strings.NewReader(`{"display_name": "Ana"}`), json)
	if rec.Code != http.StatusOK || f.user.EmailPrefs != (models.EmailPrefs{Security: true, Household: true}) {
		t.Fatalf("PUT without: %d, %+v", rec.Code, f.user.EmailPrefs)
	}
}
