package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const page = `<!doctype html><html><head>
<link rel="modulepreload" href="/_app/immutable/entry/start.js">
<script type="module" src="/_app/x.js"></script>
</head><body><div>
<script>
	{ __sveltekit_abc = { base: "" }; }
</script>
</div></body></html>`

func built(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "_app"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "_app", "immutable", "workers"), 0o755); err != nil {
		t.Fatal(err)
	}

	for name, body := range map[string]string{"index.html": page, "_app/x.js": "console.log(1)", "_app/immutable/y.js": "y", "favicon.png": "png",
		"manifest.webmanifest": "{}", "service-worker.js": "self", "_app/immutable/workers/qr.worker-x.js": "w"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))

	return rec
}

func TestFiles(t *testing.T) {
	h := Files(built(t))

	// A real file is served as is.
	if rec := get(h, http.MethodGet, "/_app/x.js"); rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("file: %d %q", rec.Code, rec.Body.String())
	}

	// The app's routes and / get the page with its script hash allowed.
	script := "\n\t{ __sveltekit_abc = { base: \"\" }; }\n"
	sum := sha256.Sum256([]byte(script))
	hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

	for _, p := range []string{"/", "/expenses/123", "/index.html", "/items?min_total=5"} {
		rec := get(h, http.MethodGet, p)
		csp := rec.Header().Get("Content-Security-Policy")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "__sveltekit") ||
			!strings.Contains(csp, "script-src 'self' "+hash) || !strings.Contains(csp, "connect-src 'self' ipc: http://ipc.localhost;") || strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "unsafe-inline' ") && strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Errorf("%s: %d, CSP %q", p, rec.Code, csp)
		}
	}

	// The app's own paths and writes are never the UI.
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/nope"}, {http.MethodGet, "/.well-known/x"}, {http.MethodPost, "/expenses"},
	} {
		if rec := get(h, c.method, c.path); rec.Code == http.StatusOK {
			t.Errorf("%s %s served the UI", c.method, c.path)
		}
	}

	// Not built yet: a hint, not a crash.
	if rec := get(Files(t.TempDir()), http.MethodGet, "/"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "task ui:build") {
		t.Fatalf("unbuilt: %d %q", rec.Code, rec.Body.String())
	}
}

func TestProxy(t *testing.T) {
	vite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "from-vite")
		_, _ = io.WriteString(w, "vite:"+r.URL.Path)
	}))
	defer vite.Close()

	target, _ := url.Parse(vite.URL)
	h := Proxy(target)

	rec := get(h, http.MethodGet, "/expenses?x=1")
	if rec.Code != http.StatusOK || rec.Body.String() != "vite:/expenses" || rec.Header().Get("Content-Security-Policy") != devPolicy {
		t.Fatalf("proxied: %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Content-Security-Policy"))
	}

	if rec := get(h, http.MethodGet, "/api/v1/nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("API path proxied: %d", rec.Code)
	}

	// The app's middleware sets its own policy first; only the dev policy
	// may reach the browser, which would enforce both.
	rec = httptest.NewRecorder()
	rec.Header().Set("Content-Security-Policy", "default-src 'self'")
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Values("Content-Security-Policy"); len(got) != 1 || got[0] != devPolicy {
		t.Fatalf("policies %q", got)
	}

	vite.Close()
	if rec := get(h, http.MethodGet, "/"); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "task ui:dev") {
		t.Fatalf("Vite down: %d %q", rec.Code, rec.Body.String())
	}
}

// Hashed build output is cached for good, the rest revalidated; the page
// may use the camera.
func TestFilesHeaders(t *testing.T) {
	h := Files(built(t))

	for target, want := range map[string]string{
		"/_app/immutable/y.js": "public, max-age=31536000, immutable",
		"/_app/x.js":           "no-cache",
		"/favicon.png":         "no-cache",
		"/expenses":            "no-cache",
		// Browsers check the worker for a new version on each load.
		"/service-worker.js": "no-cache",
	} {
		if got := get(h, http.MethodGet, target).Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control %q, want %q", target, got, want)
		}
	}

	if got := get(h, http.MethodGet, "/").Header().Get("Permissions-Policy"); !strings.Contains(got, "camera=(self)") {
		t.Errorf("Permissions-Policy %q", got)
	}

	// The QR decoder's worker may compile WebAssembly; other files get no policy of their own.
	if got := get(h, http.MethodGet, "/_app/immutable/workers/qr.worker-x.js").Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self' 'wasm-unsafe-eval'") {
		t.Errorf("worker CSP %q", got)
	}
	if got := get(h, http.MethodGet, "/_app/immutable/y.js").Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("asset CSP %q", got)
	}

	for target, want := range map[string]string{
		"/manifest.webmanifest": "application/manifest+json",
		"/service-worker.js":    "text/javascript; charset=utf-8",
	} {
		if got := get(h, http.MethodGet, target).Header().Get("Content-Type"); got != want {
			t.Errorf("%s: Content-Type %q, want %q", target, got, want)
		}
	}
}
