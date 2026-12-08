package unsubscribe_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/middleware"

	"sitnis/pkg/handlers/unsubscribe"
	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/services/users"
)

const token = "dG9rZW4tb2YtYW5h"

// fake is one user's preferences, reached by token.
type fake struct {
	prefs models.EmailPrefs
	calls int
}

func (f *fake) find(tok string) (string, error) {
	f.calls++
	if tok != token {
		return "", users.ErrNotFound
	}

	return "ana@example.com", nil
}

func (f *fake) UnsubscribeAddress(_ context.Context, tok string) (string, error) { return f.find(tok) }

func (f *fake) Unsubscribe(_ context.Context, tok string) (string, error) {
	email, err := f.find(tok)
	if err == nil {
		f.prefs = models.EmailPrefs{}
	}

	return email, err
}

func (f *fake) Resubscribe(_ context.Context, tok string) (string, error) {
	email, err := f.find(tok)
	if err == nil {
		f.prefs = models.AllEmailPrefs()
	}

	return email, err
}

// pages renders PageData as text, to check what was asked for.
type pages struct{ last mailer.PageData }

func (p *pages) Page(w io.Writer, d mailer.PageData) error {
	p.last = d
	_, err := fmt.Fprintf(w, "<p>%s %s %s %s %s</p>", d.State, d.Email, d.UnsubscribeURL, d.ResubscribeURL, d.SettingsURL)

	return err
}

func setup(t *testing.T) (*fake, *pages, http.Handler) {
	t.Helper()

	f := &fake{prefs: models.AllEmailPrefs()}
	p := &pages{}
	d := unsubscribe.Deps{Users: f, Pages: p, SiteURL: "https://sitnis.example/"}

	// As the app serves them: behind the CSRF check.
	csrf, err := middleware.CSRF()
	if err != nil {
		t.Fatal(err)
	}

	r := sienna.New()
	r.Use(csrf)
	r.Get("/email/unsubscribe/{token}", unsubscribe.Show(d))
	r.Post("/email/unsubscribe/{token}", unsubscribe.Unsubscribe(d))
	r.Post("/email/resubscribe/{token}", unsubscribe.Resubscribe(d))

	return f, p, r
}

func do(h http.Handler, method, path, contentType, body string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "https://sitnis.example"+path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	for k, v := range header {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func checkHeaders(t *testing.T, name string, rec *httptest.ResponseRecorder) {
	t.Helper()

	for k, v := range map[string]string{
		"Cache-Control":   "no-store",
		"Referrer-Policy": "no-referrer",
		"X-Robots-Tag":    "noindex",
	} {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s: %s %q, want %q", name, k, got, v)
		}
	}

	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self' https://sitnis.example;") {
		t.Errorf("%s: CSP %q", name, csp)
	}
}

const form = "application/x-www-form-urlencoded"

// A browser posting the page's own form.
var sameOrigin = map[string]string{"Origin": "https://sitnis.example", "Sec-Fetch-Site": "same-origin"}

func TestShowChangesNothing(t *testing.T) {
	f, p, h := setup(t)

	rec := do(h, http.MethodGet, "/email/unsubscribe/"+token, "", "", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		f.prefs != models.AllEmailPrefs() {
		t.Fatalf("GET: %d %q, prefs %+v", rec.Code, rec.Header().Get("Content-Type"), f.prefs)
	}

	want := mailer.PageData{
		State: mailer.PageConfirm, Email: "ana@example.com",
		UnsubscribeURL: "https://sitnis.example/email/unsubscribe/" + token,
		ResubscribeURL: "https://sitnis.example/email/resubscribe/" + token,
		SiteURL:        "https://sitnis.example", SettingsURL: "https://sitnis.example/settings#obavestenja",
	}
	if p.last != want {
		t.Errorf("page %+v, want %+v", p.last, want)
	}

	checkHeaders(t, "GET", rec)
}

func TestUnsubscribeAndBack(t *testing.T) {
	f, p, h := setup(t)

	rec := do(h, http.MethodPost, "/email/unsubscribe/"+token, form, "", sameOrigin)
	if rec.Code != http.StatusOK || f.prefs != (models.EmailPrefs{}) || p.last.State != mailer.PageUnsubscribed ||
		p.last.ResubscribeURL != "https://sitnis.example/email/resubscribe/"+token || p.last.Email != "ana@example.com" {
		t.Fatalf("POST: %d %s, prefs %+v, page %+v", rec.Code, rec.Body.String(), f.prefs, p.last)
	}

	checkHeaders(t, "POST", rec)

	rec = do(h, http.MethodPost, "/email/resubscribe/"+token, form, "", sameOrigin)
	if rec.Code != http.StatusOK || f.prefs != models.AllEmailPrefs() || p.last.State != mailer.PageResubscribed {
		t.Fatalf("resubscribe: %d %s, prefs %+v", rec.Code, rec.Body.String(), f.prefs)
	}

	checkHeaders(t, "resubscribe", rec)
}

// RFC 8058: the mail provider posts List-Unsubscribe=One-Click, with no
// cookies and no Origin.
func TestOneClick(t *testing.T) {
	for _, c := range []struct{ name, contentType, body string }{
		{"urlencoded", form, "List-Unsubscribe=One-Click"},
		{"multipart", "multipart/form-data; boundary=xyz",
			"--xyz\r\nContent-Disposition: form-data; name=\"List-Unsubscribe\"\r\n\r\nOne-Click\r\n--xyz--\r\n"},
	} {
		f, p, h := setup(t)

		rec := do(h, http.MethodPost, "/email/unsubscribe/"+token, c.contentType, c.body, nil)
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 || f.prefs != (models.EmailPrefs{}) || p.last.State != "" {
			t.Fatalf("%s: %d %q, prefs %+v", c.name, rec.Code, rec.Body.String(), f.prefs)
		}

		checkHeaders(t, c.name, rec)
	}
}

func TestUnknownToken(t *testing.T) {
	f, p, h := setup(t)

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/email/unsubscribe/nope"},
		{http.MethodPost, "/email/unsubscribe/nope"},
		{http.MethodPost, "/email/resubscribe/nope"},
		{http.MethodGet, "/email/unsubscribe/" + strings.Repeat("x", 200)},
	} {
		rec := do(h, c.method, c.path, form, "", sameOrigin)
		if rec.Code != http.StatusNotFound || p.last.State != mailer.PageNotFound || p.last.UnsubscribeURL != "" ||
			rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s %s: %d, page %+v", c.method, c.path[:min(len(c.path), 30)], rec.Code, p.last)
		}

		checkHeaders(t, c.method, rec)
	}

	if f.prefs != models.AllEmailPrefs() || f.calls != 3 {
		t.Errorf("prefs %+v after unknown tokens, %d lookups (the overlong one needs none)", f.prefs, f.calls)
	}
}

func TestBodyLimit(t *testing.T) {
	f, _, h := setup(t)

	rec := do(h, http.MethodPost, "/email/unsubscribe/"+token, form, "x="+strings.Repeat("a", 8<<10), sameOrigin)
	if rec.Code != http.StatusRequestEntityTooLarge || f.prefs != models.AllEmailPrefs() {
		t.Fatalf("large body: %d, prefs %+v", rec.Code, f.prefs)
	}
}

// What the CSRF check does with a cross-site browser post (a webmail
// page's own fetch): it is refused, so the routes must be exempted for
// that (see the hand-over note).
func TestCrossSiteBrowserPost(t *testing.T) {
	_, _, h := setup(t)

	rec := do(h, http.MethodPost, "/email/unsubscribe/"+token, form, "List-Unsubscribe=One-Click",
		map[string]string{"Origin": "https://mail.example", "Sec-Fetch-Site": "cross-site"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site: %d", rec.Code)
	}
}
