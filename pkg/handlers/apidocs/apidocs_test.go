package apidocs_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dusnm/sienna"

	"sitnis/pkg/handlers/apidocs"
)

func router(docs fstest.MapFS) *sienna.Router {
	r := sienna.New()
	r.Mount("/swagger", apidocs.Handler(docs))

	return r
}

func get(r http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	return rec
}

func TestServesSpecAndUI(t *testing.T) {
	r := router(fstest.MapFS{apidocs.SpecFile: {Data: []byte(`{"swagger":"2.0"}`)}})

	rec := get(r, "/swagger/doc.json")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"swagger":"2.0"}` || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("doc.json: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	rec = get(r, "/swagger/index.html")
	if rec.Code != http.StatusOK || !strings.Contains(strings.ReplaceAll(rec.Body.String(), `\/`, "/"), "/swagger/doc.json") {
		t.Fatalf("index.html: %d", rec.Code)
	}

	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("UI CSP %q", csp)
	}

	if rec := get(r, "/swagger/swagger-ui-bundle.js"); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("UI asset: %d", rec.Code)
	}

	if rec := get(r, "/swagger/"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/swagger/index.html" {
		t.Fatalf("root: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestMissingSpec(t *testing.T) {
	if rec := get(router(fstest.MapFS{}), "/swagger/doc.json"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing spec: %d", rec.Code)
	}
}

func TestOnlyGet(t *testing.T) {
	rec := httptest.NewRecorder()
	router(fstest.MapFS{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/swagger/doc.json", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", rec.Code)
	}
}
