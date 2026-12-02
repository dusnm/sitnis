package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	handlers "sitnis/pkg/handlers/auth"
	"sitnis/pkg/models"
	authsvc "sitnis/pkg/services/auth"
)

// signIn records the client of each sign-in; other methods aren't used.
type signIn struct {
	handlers.Service
	got authsvc.Client
	err error
}

func (s *signIn) Login(_ context.Context, _, _ string, c authsvc.Client) (authsvc.Session, error) {
	s.got = c
	return authsvc.Session{UserID: models.NewID(), SessionID: models.NewID(), Token: "t"}, s.err
}

func (s *signIn) Register(_ context.Context, _, _, _, _ string, c authsvc.Client) (authsvc.Session, error) {
	s.got = c
	return authsvc.Session{UserID: models.NewID(), SessionID: models.NewID(), Token: "t"}, s.err
}

func post(t *testing.T, svc handlers.Service, path, body string, prepare func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()

	r := sienna.New()
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Post("/auth/login", handlers.Login(svc))
		api.Post("/auth/register", handlers.Register(svc))
	})

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if prepare != nil {
		prepare(req)
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func deviceCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == handlers.DeviceCookie {
			return c
		}
	}

	return nil
}

func TestDeviceCookie(t *testing.T) {
	const login = `{"email": "ana@example.com", "password": "correct horse battery staple"}`
	known := models.NewID()

	for _, c := range []struct {
		name    string
		path    string
		body    string
		prepare func(*http.Request)
		// want is the device the session gets; invalid means a new one.
		want   pgtype.UUID
		cookie bool
	}{
		{"new device on login", "/api/v1/auth/login", login, nil, pgtype.UUID{}, true},
		{"new device on register", "/api/v1/auth/register", `{"email": "ana@example.com", "display_name": "Ana", "password": "correct horse battery staple", "invite": "q3V9kZx0d2Wl7m1sTn4bYA"}`, nil, pgtype.UUID{}, true},
		{"known device renewed", "/api/v1/auth/login", login, func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: handlers.DeviceCookie, Value: known.String()})
		}, known, true},
		{"bad cookie replaced", "/api/v1/auth/login", login, func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: handlers.DeviceCookie, Value: "not-a-uuid"})
		}, pgtype.UUID{}, true},
		{"app header wins, no cookie", "/api/v1/auth/login", login, func(r *http.Request) {
			r.Header.Set(handlers.DeviceHeader, known.String())
			r.AddCookie(&http.Cookie{Name: handlers.DeviceCookie, Value: models.NewID().String()})
		}, known, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc := &signIn{}
			rec := post(t, svc, c.path, c.body, c.prepare)
			if rec.Code >= 300 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}

			if !svc.got.DeviceID.Valid || (c.want.Valid && svc.got.DeviceID != c.want) {
				t.Fatalf("session device %v, want %v", svc.got.DeviceID, c.want)
			}

			cookie := deviceCookie(rec)
			if !c.cookie {
				if cookie != nil {
					t.Fatalf("cookie set for an app: %v", cookie)
				}

				return
			}

			if cookie == nil || cookie.Value != svc.got.DeviceID.String() || !cookie.HttpOnly || cookie.Path != "/" ||
				cookie.MaxAge != 400*24*60*60 || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
				t.Fatalf("cookie %+v for device %v", cookie, svc.got.DeviceID)
			}
		})
	}
}

func TestDeviceCookieSecureOverTLS(t *testing.T) {
	rec := post(t, &signIn{}, "/api/v1/auth/login", `{"email": "ana@example.com", "password": "x"}`, func(r *http.Request) {
		r.Header.Set("X-Forwarded-Proto", "https")
	})

	if c := deviceCookie(rec); c == nil || !c.Secure {
		t.Fatalf("cookie over https: %+v", c)
	}
}

func TestDeviceCookieNotSetOnFailure(t *testing.T) {
	rec := post(t, &signIn{err: authsvc.ErrInvalidCredentials}, "/api/v1/auth/login", `{"email": "ana@example.com", "password": "x"}`, nil)
	if rec.Code != http.StatusUnauthorized || deviceCookie(rec) != nil {
		t.Fatalf("failed login: %d, cookie %v", rec.Code, deviceCookie(rec))
	}
}
