// Package favicon fetches a website's icon for a subscription: the
// OpenGraph logo, a square OpenGraph image, the icons the page's HTML
// links to (largest first), or /favicon.ico, whichever decodes first. The
// result is always a fresh 64×64 PNG drawn from the decoded pixels, so
// nothing of the original file (scripts in an SVG, metadata, trailing
// data) is ever stored or served.
//
// The website is the user's to choose, so requests only go to public
// addresses (package netguard), follow few redirects, and read little.
package favicon

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"sitnis/pkg/netguard"
)

var (
	// ErrNotFound means the site has no icon that could be used.
	ErrNotFound = errors.New("no usable icon")
	// ErrInvalidURL means the website isn't an absolute http(s) URL.
	ErrInvalidURL = errors.New("not an http(s) URL")
	// ErrTooLarge means a response was larger than allowed.
	ErrTooLarge = errors.New("response too large")
)

// Limits on what is read.
const (
	maxPage       = 1 << 20
	maxImage      = 1 << 20
	maxSVG        = 256 << 10
	maxRedirects  = 5
	maxCandidates = 6
)

// UserAgent identifies the fetcher to the sites it asks.
const UserAgent = "Sitnis favicon fetcher"

// Config sets up a Fetcher.
type Config struct {
	// Timeout bounds one Fetch, every request included.
	Timeout time.Duration
	// AllowPrivate lets requests reach private and loopback addresses;
	// only for tests against httptest servers.
	AllowPrivate bool
}

// DefaultConfig fetches for up to 10 seconds, from public addresses only.
func DefaultConfig() Config {
	return Config{Timeout: 10 * time.Second}
}

// Fetcher fetches icons; it is safe for concurrent use.
type Fetcher struct {
	client  *http.Client
	timeout time.Duration
}

// New creates a fetcher.
func New(cfg Config) *Fetcher {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !cfg.AllowPrivate {
		dialer.Control = netguard.RefusePrivate
	}

	transport := &http.Transport{
		Proxy:                  nil, // dial the site itself, so its address is checked
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		IdleConnTimeout:        30 * time.Second,
		MaxIdleConnsPerHost:    1,
		MaxResponseHeaderBytes: 64 << 10,
	}

	return &Fetcher{
		client: &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= maxRedirects {
					return fmt.Errorf("more than %d redirects", maxRedirects)
				}

				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return fmt.Errorf("%w: redirect to %s", ErrInvalidURL, req.URL.Scheme)
				}

				return nil
			},
		},
		timeout: cfg.Timeout,
	}
}

// Fetch returns site's icon as a Size×Size PNG, or ErrNotFound when it
// has none that can be used.
func (f *Fetcher) Fetch(ctx context.Context, site string) ([]byte, error) {
	return f.FetchSize(ctx, site, Size)
}

// FetchSize is Fetch, drawing the icon size×size.
func (f *Fetcher) FetchSize(ctx context.Context, site string, size int) ([]byte, error) {
	u, err := url.Parse(site)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, ErrInvalidURL
	}

	if f.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, f.timeout)
		defer cancel()
	}

	var candidates []candidate
	page, base, err := f.page(ctx, u)
	switch {
	case err == nil:
		candidates = parse(page, base)
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case isNetwork(err):
		// The site can't be reached at all: /favicon.ico can't either.
		return nil, err
	}

	// /favicon.ico of the page's final host, and of the site as given.
	for _, b := range []*url.URL{base, u} {
		if b == nil {
			continue
		}

		ico := b.ResolveReference(&url.URL{Path: "/favicon.ico"}).String()
		if !slices.ContainsFunc(candidates, func(c candidate) bool { return c.url == ico }) {
			candidates = append(candidates, candidate{url: ico, kind: fallbackICO})
		}
	}

	tried := 0
	for _, c := range rank(candidates) {
		if tried >= maxCandidates || ctx.Err() != nil {
			break
		}

		tried++
		data, typ, err := f.get(ctx, c)
		if err != nil {
			continue
		}

		png, err := render(ctx, data, typ, c.kind == ogImage, size)
		if err == nil {
			return png, nil
		}
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	return nil, ErrNotFound
}

// Image fetches the image at rawURL (a logo whose address is known, not
// a website) and draws it as a size×size PNG, as Fetch draws icons: a
// wide logo is letterboxed on a transparent background, after its plain
// white or transparent margins are cut off.
func (f *Fetcher) Image(ctx context.Context, rawURL string, size int) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, ErrInvalidURL
	}

	if f.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, f.timeout)
		defer cancel()
	}

	data, typ, err := f.get(ctx, candidate{url: u.String(), svg: strings.HasSuffix(strings.ToLower(u.Path), ".svg")})
	if err != nil {
		return nil, err
	}

	return renderOpts(ctx, data, typ, options{size: size, trim: true})
}

// isNetwork reports whether err means the host couldn't be reached
// (DNS, connection refused, a refused private address), not that it
// answered badly.
func isNetwork(err error) bool {
	var dns *net.DNSError
	var op *net.OpError

	return errors.As(err, &dns) || errors.As(err, &op) || errors.Is(err, netguard.ErrPrivate)
}

// page fetches the site's page; base is the URL its links resolve
// against (after redirects and <base>, which parse handles).
func (f *Fetcher) page(ctx context.Context, u *url.URL) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, err
	}

	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	base := resp.Request.URL
	if resp.StatusCode != http.StatusOK {
		return nil, base, fmt.Errorf("page: %s", resp.Status)
	}

	if t, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); t != "text/html" && t != "application/xhtml+xml" {
		return nil, base, fmt.Errorf("page: %s", t)
	}

	// A page larger than the limit is cut: the icons are in its head.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))

	return body, base, err
}

// get fetches a candidate's image: its bytes and Content-Type.
func (f *Fetcher) get(ctx context.Context, c candidate) ([]byte, string, error) {
	if strings.HasPrefix(c.url, "data:") {
		return dataURL(c.url)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, "", err
	}

	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "image/*")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("icon: %s", resp.Status)
	}

	limit := int64(maxImage)
	typ, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if c.svg || typ == "image/svg+xml" {
		limit = maxSVG
	}

	if resp.ContentLength > limit {
		return nil, "", ErrTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", err
	}

	if int64(len(data)) > limit {
		return nil, "", ErrTooLarge
	}

	if c.svg && typ != "image/svg+xml" {
		typ = "image/svg+xml"
	}

	return data, typ, nil
}

// dataURL decodes an icon inlined in the page (data:image/png;base64,…).
func dataURL(s string) ([]byte, string, error) {
	meta, payload, ok := strings.Cut(strings.TrimPrefix(s, "data:"), ",")
	if !ok || len(payload) > maxImage*4/3+4 {
		return nil, "", ErrTooLarge
	}

	typ, isBase64 := strings.CutSuffix(meta, ";base64")
	typ, _, _ = strings.Cut(typ, ";")
	if !isBase64 {
		text, err := url.PathUnescape(payload)
		return []byte(text), typ, err
	}

	data, err := base64.StdEncoding.DecodeString(payload)

	return data, typ, err
}

// Kinds of candidates, in the order they are tried (see rank).
const (
	ogLogo = iota
	ogImage
	bigIcon // a raster icon of 64 px or more
	svgIcon
	maskIcon // Safari's monochrome pinned-tab SVG
	smallIcon
	fallbackICO
)

// candidate is an icon the page points at.
type candidate struct {
	url  string
	kind int
	// size is the largest side its sizes attribute (or rel) promises; 0
	// when unknown.
	size int
	svg  bool
}

// rank orders candidates by kind, larger first within a kind.
func rank(cs []candidate) []candidate {
	out := slices.Clone(cs)
	slices.SortStableFunc(out, func(a, b candidate) int {
		if a.kind != b.kind {
			return a.kind - b.kind
		}

		return b.size - a.size
	})

	return out
}

// parse finds the icons in a page's head: OpenGraph og:logo and
// og:image, and <link rel="icon" | "shortcut icon" | "apple-touch-icon" |
// "mask-icon">, resolved against <base href> or the page's URL.
func parse(page []byte, pageURL *url.URL) []candidate {
	base := pageURL
	var out []candidate
	// add appends the candidate ref points to, and reports whether it
	// could.
	add := func(ref string, c candidate) bool {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			return false
		}

		if strings.HasPrefix(ref, "data:") {
			c.url = ref
		} else {
			u, err := base.Parse(ref)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				return false
			}

			u.Fragment = ""
			c.url = u.String()
		}

		if strings.HasSuffix(strings.ToLower(strings.SplitN(c.url, "?", 2)[0]), ".svg") || strings.HasPrefix(c.url, "data:image/svg+xml") {
			c.svg = true
		}

		out = append(out, c)

		return true
	}

	z := html.NewTokenizer(strings.NewReader(string(page)))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}

		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			if tt == html.EndTagToken {
				if name, _ := z.TagName(); atom.Lookup(name) == atom.Head {
					return out
				}
			}

			continue
		}

		name, hasAttr := z.TagName()
		tag := atom.Lookup(name)
		if tag == atom.Body {
			return out
		}

		if !hasAttr || (tag != atom.Meta && tag != atom.Link && tag != atom.Base) {
			continue
		}

		attrs := map[string]string{}
		for {
			k, v, more := z.TagAttr()
			attrs[strings.ToLower(string(k))] = string(v)
			if !more {
				break
			}
		}

		switch tag {
		case atom.Base:
			if u, err := pageURL.Parse(attrs["href"]); err == nil && attrs["href"] != "" {
				base = u
			}
		case atom.Meta:
			prop := strings.ToLower(cmpOr(attrs["property"], attrs["name"]))
			switch prop {
			case "og:logo":
				add(attrs["content"], candidate{kind: ogLogo})
			case "og:image", "og:image:url", "og:image:secure_url":
				add(attrs["content"], candidate{kind: ogImage})
			}
		case atom.Link:
			rels := strings.Fields(strings.ToLower(attrs["rel"]))
			size := largestSize(attrs["sizes"])
			svg := attrs["type"] == "image/svg+xml" || strings.EqualFold(attrs["sizes"], "any")
			switch {
			case slices.Contains(rels, "mask-icon"):
				add(attrs["href"], candidate{kind: maskIcon, svg: true})
			case slices.Contains(rels, "icon") || slices.Contains(rels, "apple-touch-icon") || slices.Contains(rels, "apple-touch-icon-precomposed"):
				if size == 0 && slices.ContainsFunc(rels, func(r string) bool { return strings.HasPrefix(r, "apple-touch-icon") }) {
					size = 180 // the size Apple asks for
				}

				if !add(attrs["href"], candidate{size: size, svg: svg}) {
					continue
				}

				last := &out[len(out)-1]
				switch {
				case last.svg:
					last.kind = svgIcon
				case size >= Size:
					last.kind = bigIcon
				default:
					last.kind = smallIcon
				}
			}
		}
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}

	return b
}

// largestSize reads a sizes attribute ("16x16 32x32") as its largest
// side; 0 for none or "any".
func largestSize(sizes string) int {
	best := 0
	for _, s := range strings.Fields(strings.ToLower(sizes)) {
		w, h, ok := strings.Cut(s, "x")
		if !ok {
			continue
		}

		wi, err1 := strconv.Atoi(w)
		hi, err2 := strconv.Atoi(h)
		if err1 == nil && err2 == nil {
			best = max(best, min(wi, hi))
		}
	}

	return best
}
