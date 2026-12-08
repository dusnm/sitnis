// Package unsubscribe serves the pages behind the unsubscribe link in
// every email: server-rendered HTML (no SPA, no JavaScript, no sign-in),
// where the link's token alone switches the user's notification emails
// off or back on. GET only shows the page, so link scanners can't
// unsubscribe anyone; POST does it, also as RFC 8058 one-click
// unsubscribe from mail clients.
package unsubscribe

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/dusnm/sienna"

	"sitnis/pkg/mailer"
	"sitnis/pkg/services/users"
)

// Service switches notification emails by token; *services/users.Service
// implements it. Each returns the address the token belongs to, or
// users.ErrNotFound.
type Service interface {
	UnsubscribeAddress(ctx context.Context, token string) (string, error)
	Unsubscribe(ctx context.Context, token string) (string, error)
	Resubscribe(ctx context.Context, token string) (string, error)
}

// Pages renders the pages; *mailer.Renderer implements it.
type Pages interface {
	Page(w io.Writer, d mailer.PageData) error
}

// Deps are what the handlers need.
type Deps struct {
	Users Service
	Pages Pages
	// SiteURL is the site's public address (APP_PUBLIC_URL), which the
	// pages' forms and links point to.
	SiteURL string
}

// maxBody limits a POST's body: a one-click request carries
// "List-Unsubscribe=One-Click", the page's forms nothing.
const maxBody = 4 << 10

// maxToken is longer than any token handed out (43 characters).
const maxToken = 128

// Show handles GET /email/unsubscribe/{token}: asks to confirm. It
// changes nothing.
func Show(d Deps) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		token := r.PathValue("token")
		email, err := lookup(r.Context(), d.Users.UnsubscribeAddress, token)
		if err != nil {
			return d.fail(w, err)
		}

		return d.render(w, http.StatusOK, mailer.PageConfirm, email, token)
	}
}

// Unsubscribe handles POST /email/unsubscribe/{token}: turns all
// notification emails off and says so, offering to undo it. A one-click
// request (RFC 8058: the body is List-Unsubscribe=One-Click) gets an
// empty 200.
func Unsubscribe(d Deps) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		oneClick, err := isOneClick(w, r)
		if err != nil {
			return err
		}

		token := r.PathValue("token")
		email, err := lookup(r.Context(), d.Users.Unsubscribe, token)
		if err != nil {
			return d.fail(w, err)
		}

		if oneClick {
			headers(w, d.SiteURL)
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusOK)

			return nil
		}

		return d.render(w, http.StatusOK, mailer.PageUnsubscribed, email, token)
	}
}

// Resubscribe handles POST /email/resubscribe/{token}: turns all
// notification emails back on.
func Resubscribe(d Deps) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if _, err := isOneClick(w, r); err != nil {
			return err
		}

		token := r.PathValue("token")
		email, err := lookup(r.Context(), d.Users.Resubscribe, token)
		if err != nil {
			return d.fail(w, err)
		}

		return d.render(w, http.StatusOK, mailer.PageResubscribed, email, token)
	}
}

// lookup calls f unless the token can't be one.
func lookup(ctx context.Context, f func(context.Context, string) (string, error), token string) (string, error) {
	if token == "" || len(token) > maxToken {
		return "", users.ErrNotFound
	}

	return f(ctx, token)
}

// isOneClick reads a POST's (small) form: whether it is an RFC 8058
// one-click unsubscribe.
func isOneClick(w http.ResponseWriter, r *http.Request) (bool, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)

	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var err error
	if ct == "multipart/form-data" {
		err = r.ParseMultipartForm(maxBody)
	} else {
		err = r.ParseForm()
	}

	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return false, sienna.NewError(http.StatusRequestEntityTooLarge, "The request is too large.")
	case err != nil:
		return false, sienna.BadRequest("The form could not be read.")
	}

	return r.PostForm.Get("List-Unsubscribe") == "One-Click", nil
}

// fail shows the not-found page for an unknown token; other errors are
// the server's.
func (d Deps) fail(w http.ResponseWriter, err error) error {
	if errors.Is(err, users.ErrNotFound) {
		return d.render(w, http.StatusNotFound, mailer.PageNotFound, "", "")
	}

	return err
}

func (d Deps) render(w http.ResponseWriter, status int, state mailer.PageState, email, token string) error {
	site := strings.TrimRight(d.SiteURL, "/")
	p := mailer.PageData{
		State:       state,
		Email:       email,
		SiteURL:     site,
		SettingsURL: site + "/settings#obavestenja",
	}

	if token != "" {
		t := url.PathEscape(token)
		p.UnsubscribeURL = site + "/email/unsubscribe/" + t
		p.ResubscribeURL = site + "/email/resubscribe/" + t
	}

	var buf bytes.Buffer
	if err := d.Pages.Page(&buf, p); err != nil {
		return err
	}

	headers(w, site)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())

	return nil
}

// headers keeps the pages (and their tokens) out of caches, referrers and
// search engines. The pages style themselves inline and post their forms
// to the site.
func headers(w http.ResponseWriter, site string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("X-Content-Type-Options", "nosniff")

	action := "'self'"
	if u, err := url.Parse(site); err == nil && u.Scheme != "" && u.Host != "" {
		action += " " + u.Scheme + "://" + u.Host
	}

	h.Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action "+action+"; frame-ancestors 'none'; base-uri 'none'")
}
