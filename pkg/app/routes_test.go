package app_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"sitnis/pkg/app"
	"sitnis/pkg/config"
	"sitnis/pkg/container"
)

func newRouter(t *testing.T, cfg *config.Config) http.Handler {
	t.Helper()

	c := container.New(cfg, container.Resources{APIDocs: fstest.MapFS{"swagger.json": {Data: []byte(`{"swagger":"2.0"}`)}}})
	t.Cleanup(func() { _ = c.Close() })

	r, err := app.New(c)
	if err != nil {
		t.Fatal(err)
	}

	return r
}

// A browser POST from another site is rejected unless the origin is
// trusted; requests without browser headers (mobile apps, curl) pass.
func TestCSRFTrustedOrigins(t *testing.T) {
	r := newRouter(t, &config.Config{TrustedOrigins: []string{"https://app.example.com"}})

	cases := []struct {
		name, origin, fetchSite string
		forbidden               bool
	}{
		{"other site", "https://evil.example.net", "cross-site", true},
		{"trusted origin", "https://app.example.com", "cross-site", false},
		{"same origin", "", "same-origin", false},
		{"no browser headers", "", "", false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// An empty body fails validation (422) before touching the
			// database, so anything but 403 means CSRF let it through.
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			if c.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", c.fetchSite)
			}

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if got := rec.Code == http.StatusForbidden; got != c.forbidden {
				t.Fatalf("status %d, forbidden want %v: %s", rec.Code, c.forbidden, rec.Body.String())
			}
		})
	}
}

func TestSwaggerMounted(t *testing.T) {
	// In development the spec is read from docs/api in the repository.
	t.Chdir("../..")
	r := newRouter(t, &config.Config{Dev: true})

	for path, want := range map[string]int{
		"/swagger/doc.json":   http.StatusOK,
		"/swagger/index.html": http.StatusOK,
		"/swagger/":           http.StatusFound,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}

// Outside development the API docs aren't served: a plain 404, not the
// app's page, even with the UI on /.
func TestSwaggerHiddenInProduction(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>sitnis ui</p>"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := newRouter(t, &config.Config{UIDir: dir})

	for _, path := range []string{"/swagger/doc.json", "/swagger/index.html", "/swagger/", "/swagger"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "sitnis ui") {
			t.Errorf("%s: %d %q, want a plain 404", path, rec.Code, rec.Body.String())
		}
	}
}

// In development the UI is served on / (here the built files), next to
// the API; in production only from APP_UI_DIR.
func TestUIMounted(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "ui", "build"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "ui", "build", "index.html"), []byte("<p>sitnis ui</p>"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	dev := newRouter(t, &config.Config{Dev: true})
	for _, p := range []string{"/", "/expenses/123"} {
		rec := httptest.NewRecorder()
		dev.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sitnis ui") ||
			!strings.Contains(rec.Header().Get("Content-Security-Policy"), "script-src 'self'") {
			t.Fatalf("dev %s: %d %q", p, rec.Code, rec.Body.String())
		}
	}

	// The API still answers its own paths, unknown ones included.
	for _, c := range []struct {
		path string
		want int
	}{{"/healthz", 0}, {"/api/v1/me", http.StatusUnauthorized}, {"/api/v1/nope", http.StatusNotFound}} {
		rec := httptest.NewRecorder()
		dev.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if strings.Contains(rec.Body.String(), "sitnis ui") || (c.want != 0 && rec.Code != c.want) {
			t.Fatalf("dev %s: %d %q", c.path, rec.Code, rec.Body.String())
		}
	}

	// In production only with APP_UI_DIR (the Docker image sets it).
	prod := newRouter(t, &config.Config{})
	rec := httptest.NewRecorder()
	prod.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(rec.Body.String(), "sitnis ui") {
		t.Fatal("the UI is served in production without APP_UI_DIR")
	}

	bundled := newRouter(t, &config.Config{UIDir: filepath.Join(dir, "ui", "build")})
	rec = httptest.NewRecorder()
	bundled.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/expenses", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sitnis ui") {
		t.Fatalf("production with APP_UI_DIR: %d %q", rec.Code, rec.Body.String())
	}
}

// Every response carries the app's default policy, which lets the Sitniš
// desktop app's IPC (ipc://localhost, http://ipc.localhost) through.
func TestContentSecurityPolicy(t *testing.T) {
	r := newRouter(t, &config.Config{})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))

	const want = "default-src 'self'; connect-src 'self' ipc: http://ipc.localhost; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	if got := rec.Header().Get("Content-Security-Policy"); got != want {
		t.Errorf("Content-Security-Policy %q, want %q", got, want)
	}
}
