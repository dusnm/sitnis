package fetch

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"sitnis/pkg/pricelists"
	"sitnis/pkg/services/httpclient"
)

// testFetcher downloads from srv (a local TLS server, so private
// addresses are allowed and its certificate trusted).
func testFetcher(t *testing.T, srv *httptest.Server, maxBytes int64) *Fetcher {
	t.Helper()

	cfg := DefaultConfig()
	cfg.AllowPrivate = true
	cfg.RootCAs = x509.NewCertPool()
	cfg.RootCAs.AddCert(srv.Certificate())
	if maxBytes > 0 {
		cfg.MaxBytes = maxBytes
	}

	f := New(nil, cfg)
	t.Cleanup(func() { _ = f.Close() })

	return f
}

func TestDownloadConditional(t *testing.T) {
	const body = "KATEGORIJA;Naziv proizvoda\n1;MLEKO\n"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "sitnis/1.0" {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}

		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}

		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Last-Modified", "Tue, 01 Dec 2026 03:30:00 GMT")
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	f := testFetcher(t, srv, 0)

	rc, v, changed, err := f.Download(t.Context(), srv.URL+"/cene.csv", Validators{})
	if err != nil || !changed {
		t.Fatalf("first download: changed %v, %v", changed, err)
	}

	got, _ := io.ReadAll(rc)
	rc.Close()

	if string(got) != body || v.ETag != `"v1"` || v.LastModified == "" {
		t.Fatalf("body %q, validators %+v", got, v)
	}

	rc, v2, changed, err := f.Download(t.Context(), srv.URL+"/cene.csv", v)
	if err != nil || changed || rc != nil || v2 != v {
		t.Fatalf("second download: changed %v, body %v, validators %+v, %v", changed, rc, v2, err)
	}
}

func TestDownloadRedirects(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/moved":
			http.Redirect(w, r, srv.URL+"/file.csv", http.StatusFound)
		case "/to-http":
			http.Redirect(w, r, "http://example.com/file.csv", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, srv.URL+"/loop", http.StatusFound)
		default:
			_, _ = io.WriteString(w, "ok")
		}
	}))
	defer srv.Close()

	f := testFetcher(t, srv, 0)

	rc, _, changed, err := f.Download(t.Context(), srv.URL+"/moved", Validators{})
	if err != nil || !changed {
		t.Fatalf("redirect: %v", err)
	}

	rc.Close()

	for _, path := range []string{"/to-http", "/loop"} {
		if _, _, _, err := f.Download(t.Context(), srv.URL+path, Validators{}); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v, want ErrRefused", path, err)
		}
	}
}

func TestDownloadRefuses(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}

		if r.URL.Path == "/chunked" {
			w.(http.Flusher).Flush() // no Content-Length
		}

		_, _ = io.WriteString(w, strings.Repeat("x", 100))
	}))
	defer srv.Close()

	f := testFetcher(t, srv, 50)

	for _, u := range []string{"http://example.com/a.csv", "ftp://example.com/a.csv", "https://user:pw@example.com/a.csv", "https:///a.csv"} {
		if _, _, _, err := f.Download(t.Context(), u, Validators{}); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v, want ErrRefused", u, err)
		}
	}

	// Over the cap, by Content-Length and while reading.
	if _, _, _, err := f.Download(t.Context(), srv.URL+"/big", Validators{}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Content-Length over the cap: %v", err)
	}

	rc, _, _, err := f.Download(t.Context(), srv.URL+"/chunked", Validators{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := io.ReadAll(rc); !errors.Is(err, ErrTooLarge) {
		t.Errorf("streamed over the cap: %v", err)
	}

	rc.Close()

	if _, _, _, err := f.Download(t.Context(), srv.URL+"/missing", Validators{}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
}

// The real dialer refuses the server's own networks, after DNS.
func TestRefusePrivate(t *testing.T) {
	for addr, ok := range map[string]bool{
		"93.184.215.14:443":           true,
		"[2606:2800:21f:cb07::1]:443": true,
		"127.0.0.1:443":               false,
		"10.1.2.3:443":                false,
		"172.16.0.1:443":              false,
		"192.168.1.1:443":             false,
		"169.254.169.254:80":          false, // cloud metadata
		"100.64.0.1:443":              false,
		"0.0.0.0:443":                 false,
		"[::1]:443":                   false,
		"[fd00::1]:443":               false,
		"[::ffff:127.0.0.1]:443":      false,
	} {
		err := refusePrivate("tcp", addr, nil)
		if (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}

	// And through a real download.
	f := New(nil, DefaultConfig())
	if _, _, _, err := f.Download(context.Background(), "https://127.0.0.1:1/a.csv", Validators{}); !errors.Is(err, ErrRefused) {
		t.Fatalf("download from loopback: %v", err)
	}
}

// fakeCatalog serves catalog search pages, datasets by ID and
// organizations' datasets from memory; anything else is an empty dataset.
type fakeCatalog struct {
	pages []string
	other map[string]string // by URL path
	urls  []string
}

func (f *fakeCatalog) GetJSON(_ context.Context, u string, _ http.Header, out any) error {
	f.urls = append(f.urls, u)

	parsed, _ := url.Parse(u)
	if page := parsed.Query().Get("page"); parsed.Path == "/api/1/datasets/" && page != "" {
		return json.Unmarshal([]byte(f.pages[int(page[0]-'1')]), out)
	}

	body, ok := f.other[parsed.Path]
	if !ok {
		body = "{}"
	}

	return json.Unmarshal([]byte(body), out)
}

func (f *fakeCatalog) DoJSON(context.Context, httpclient.Request, any) error { return nil }
func (f *fakeCatalog) Close()                                                {}

func TestCatalog(t *testing.T) {
	okov := retailer("okov")
	benu := retailer("benu")
	arteks := retailer("arteks")

	cat := &fakeCatalog{pages: []string{
		`{"data": [
			{"slug": "` + "cenovnici-proizvoda-prema-pravilniku-o-uslovima-sadrzaju-i-nacinu-objavljivanja-cenovnika-" + `lidl", "resources": [
				{"format": "csv", "url": "https://www.lidl.rs/EAN.csv"},
				{"format": "CSV", "url": "https://www.lidl.rs/cene_proizvoda_Lidl.csv"}]},
			{"slug": "yuhor", "resources": [{"format": "xlsx", "url": "https://x/y.xlsx"}, {"format": "csv", "url": ""}]}
		], "next_page": "https://data.gov.rs/api/1/datasets/?page=2"}`,
		`{"data": [{"slug": "gomex-doo", "resources": [{"format": "csv", "url": "https://aswcene.gomex.rs/c.csv"}]}], "next_page": null}`,
	}, other: map[string]string{
		"/api/1/datasets/" + okov.Dataset + "/":                    `{"slug": "x", "resources": [{"format": "csv", "url": "https://www.okov.rs/exports/cenovnik.csv"}]}`,
		"/api/1/organizations/" + benu.Organization + "/datasets/": `{"data": [{"slug": "mesecni-cenovnik-2026-12-01", "resources": [{"format": "csv", "url": "https://benu/2026-12.csv"}]}]}`,
		// Only its xlsx files.
		"/api/1/datasets/" + arteks.Dataset + "/": `{"resources": [{"format": "xlsx", "url": "https://x/a.xlsx"}, {"format": "pdf", "url": "https://x/a.pdf"}, {"format": "XLSX", "url": "https://x/b.xlsx"}]}`,
	}}

	got, err := New(cat, DefaultConfig()).Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	want := []Resource{
		{Source: "lidl", URL: "https://www.lidl.rs/EAN.csv"},
		{Source: "lidl-1", URL: "https://www.lidl.rs/cene_proizvoda_Lidl.csv"},
		{Source: "gomex-doo", URL: "https://aswcene.gomex.rs/c.csv"},
		{Source: "okov", URL: "https://www.okov.rs/exports/cenovnik.csv"},
		{Source: "benu", URL: "https://benu/2026-12.csv"},
		{Source: "arteks", URL: "https://x/a.xlsx"},
		{Source: "arteks-1", URL: "https://x/b.xlsx"},
	}
	if len(got) != len(want) {
		t.Fatalf("resources %+v", got)
	}

	for i, w := range want {
		g := got[i]
		if g.Source != w.Source || g.URL != w.URL || (g.Retailer == nil) != (i < 3) {
			t.Errorf("resource %d = %+v, want %+v", i, g, w)
		}

		if g.Retailer != nil && !strings.HasPrefix(g.Source, g.Retailer.Key) {
			t.Errorf("resource %d: source %q for retailer %q", i, g.Source, g.Retailer.Key)
		}
	}

	// Two search pages, then one lookup per retailer.
	if len(cat.urls) != 2+len(pricelists.Retailers()) || !strings.HasPrefix(cat.urls[0], CatalogURL+"?") || !strings.Contains(cat.urls[0], "page_size=20") || !strings.Contains(cat.urls[0], "sort=created") {
		t.Fatalf("requested %v", cat.urls)
	}
}

// retailer finds a retailer by key.
func retailer(key string) pricelists.Retailer {
	for _, r := range pricelists.Retailers() {
		if r.Key == key {
			return r
		}
	}

	return pricelists.Retailer{}
}
