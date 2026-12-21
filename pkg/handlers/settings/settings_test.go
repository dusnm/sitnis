package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/handlers/settings"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// fakeService keeps settings by session.
type fakeService struct {
	stored map[pgtype.UUID]models.Settings
}

func (f *fakeService) Settings(_ context.Context, id pgtype.UUID) (models.Settings, error) {
	if s, ok := f.stored[id]; ok {
		return s, nil
	}

	return models.DefaultSettings(), nil
}

func (f *fakeService) PutSettings(_ context.Context, id pgtype.UUID, s models.Settings) (models.Settings, error) {
	s.UpdatedAt = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	f.stored[id] = s

	return s, nil
}

var user = identity.User{ID: models.NewID(), SessionID: models.NewID(), HouseholdID: models.NewID()}

func serve(t *testing.T, svc settings.Service, p auth.Principal, method, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/settings", settings.Get(svc))
		api.Put("/settings", settings.Put(svc))
	})

	req := httptest.NewRequest(method, "/api/v1/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

type envelope struct {
	Data struct {
		FontSize  int      `json:"font_size"`
		ColorMode string   `json:"color_mode"`
		Accent    string   `json:"accent"`
		Theme     string   `json:"theme"`
		MenuIcons bool     `json:"menu_icons"`
		PhoneTabs []string `json:"phone_tabs"`
		UpdatedAt string   `json:"updated_at"`
	} `json:"data"`
}

func TestSettings(t *testing.T) {
	svc := &fakeService{stored: map[pgtype.UUID]models.Settings{}}

	rec := serve(t, svc, user, http.MethodGet, "")
	var got envelope
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body.String())
	}

	if got.Data.FontSize != 16 || got.Data.ColorMode != "system" || got.Data.Accent != "teal" || got.Data.Theme != "sitnis" || got.Data.MenuIcons || got.Data.UpdatedAt != "" ||
		strings.Join(got.Data.PhoneTabs, ",") != "home,expenses,search,inbox" {
		t.Fatalf("defaults: %s", rec.Body.String())
	}

	rec = serve(t, svc, user, http.MethodPut, `{"font_size": 20, "color_mode": "light", "accent": "blue", "theme": "racun", "menu_icons": true, "phone_tabs": ["stats", "home", "files", "inbox"]}`)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body.String())
	}

	if got.Data.FontSize != 20 || got.Data.ColorMode != "light" || got.Data.Accent != "blue" || got.Data.Theme != "racun" || !got.Data.MenuIcons || got.Data.UpdatedAt != "2026-12-02T12:00:00Z" {
		t.Fatalf("saved: %s", rec.Body.String())
	}

	if s := svc.stored[user.SessionID]; s.FontSize != 20 || s.Accent != "blue" || s.Theme != "racun" || !s.MenuIcons || s.PhoneTabs != [4]string{"stats", "home", "files", "inbox"} {
		t.Fatalf("service got %+v", s)
	}

	// An app from before themes leaves the theme out: the original one.
	rec = serve(t, svc, user, http.MethodPut, `{"font_size": 20, "color_mode": "light", "accent": "blue"}`)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Data.Theme != "sitnis" || got.Data.MenuIcons {
		t.Fatalf("PUT without a theme: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSettingsErrors(t *testing.T) {
	for _, c := range []struct {
		name      string
		principal auth.Principal
		method    string
		body      string
		status    int
		pointer   string
	}{
		{"anonymous get", nil, http.MethodGet, "", http.StatusUnauthorized, ""},
		{"anonymous put", nil, http.MethodPut, `{"font_size": 16, "color_mode": "dark", "accent": "red"}`, http.StatusUnauthorized, ""},
		{"font too small", user, http.MethodPut, `{"font_size": 11, "color_mode": "dark", "accent": "red"}`, http.StatusUnprocessableEntity, "/font_size"},
		{"font too large", user, http.MethodPut, `{"font_size": 23, "color_mode": "dark", "accent": "red"}`, http.StatusUnprocessableEntity, "/font_size"},
		{"unknown mode", user, http.MethodPut, `{"font_size": 16, "color_mode": "sepia", "accent": "red"}`, http.StatusUnprocessableEntity, "/color_mode"},
		{"unknown accent", user, http.MethodPut, `{"font_size": 16, "color_mode": "dark", "accent": "gold"}`, http.StatusUnprocessableEntity, "/accent"},
		{"unknown theme", user, http.MethodPut, `{"font_size": 16, "color_mode": "dark", "accent": "red", "theme": "solarized"}`, http.StatusUnprocessableEntity, "/theme"},
		{"three tabs", user, http.MethodPut, `{"font_size": 16, "color_mode": "dark", "accent": "red", "phone_tabs": ["home", "expenses", "inbox"]}`, http.StatusUnprocessableEntity, "/phone_tabs"},
		{"a tab twice", user, http.MethodPut, `{"font_size": 16, "color_mode": "dark", "accent": "red", "phone_tabs": ["home", "home", "search", "inbox"]}`, http.StatusUnprocessableEntity, "/phone_tabs"},
		{"unknown tab", user, http.MethodPut, `{"font_size": 16, "color_mode": "dark", "accent": "red", "phone_tabs": ["home", "scan", "search", "inbox"]}`, http.StatusUnprocessableEntity, "/phone_tabs"},
		{"missing fields", user, http.MethodPut, `{}`, http.StatusUnprocessableEntity, "/font_size"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc := &fakeService{stored: map[pgtype.UUID]models.Settings{}}
			rec := serve(t, svc, c.principal, c.method, c.body)
			if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.pointer) {
				t.Fatalf("status %d, want %d (%s): %s", rec.Code, c.status, c.pointer, rec.Body.String())
			}

			if len(svc.stored) != 0 {
				t.Fatal("invalid request reached the service")
			}
		})
	}
}
