// Package fetch finds the retail chains' price lists in the national open
// data catalog (data.gov.rs) and downloads them.
//
// The catalog only links to the files, which live on each chain's own
// servers, and its change dates go stale; whether a file changed is
// asked of the file's server (a conditional GET). The links come from a
// public catalog any registered company can publish to, so downloads are
// limited: https only, never to a private or loopback address, a size cap
// and a timeout.
package fetch

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"embed"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"sitnis/pkg/netguard"
	"sitnis/pkg/pricelists"
	"sitnis/pkg/services/httpclient"
)

// APIURL is the data.gov.rs API; CatalogURL its dataset search.
const (
	APIURL     = "https://data.gov.rs/api/1/"
	CatalogURL = APIURL + "datasets/"
)

// catalogQuery finds the price list datasets: their titles cite the
// rulebook that requires them.
const catalogQuery = "Правилнику о условима садржају и начину објављивања ценовника"

// catalogPageSize keeps each catalog page well under the JSON client's
// response cap.
const catalogPageSize = 20

var (
	// ErrRefused means a download was refused: not https, a private
	// address, too many redirects or too large.
	ErrRefused = errors.New("price list download refused")

	// ErrTooLarge means a price list is over Config.MaxBytes.
	ErrTooLarge = fmt.Errorf("%w: file too large", ErrRefused)
)

// Resource is one price list file in the catalog.
type Resource struct {
	// Source names it; see pricelists.SourceName (a registry
	// retailer's: its key, key-1, ...).
	Source string
	URL    string
	// Retailer is set for a file from the retailer registry, nil for a
	// rulebook chain's (government layout).
	Retailer *pricelists.Retailer
	// Org is the catalog organization that published it, when the
	// catalog said.
	Org *Org
}

// Org is a catalog organization as datasets embed it: a chain or shop,
// with the logo on its profile.
type Org struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Logo is the logo as uploaded; LogoThumbnail a 100 px copy.
	Logo          string `json:"logo"`
	LogoThumbnail string `json:"logo_thumbnail"`
}

// OrgDetails is what an organization's own page adds: its business
// number (a 9-digit PIB or an 8-digit MB, as it entered it) and website.
type OrgDetails struct {
	Org
	BusinessNumber string `json:"business_number_id"`
	URL            string `json:"url"`
}

// Organization looks an organization up by its catalog ID.
func (f *Fetcher) Organization(ctx context.Context, id string) (OrgDetails, error) {
	var d OrgDetails
	err := f.catalog.GetJSON(ctx, f.apiURL+"organizations/"+url.PathEscape(id)+"/", nil, &d)

	return d, err
}

// Validators are what a server said about a file's version, sent back to
// ask whether it changed.
type Validators struct {
	ETag         string
	LastModified string
}

// Config tunes downloads; DefaultConfig gives the limits.
type Config struct {
	// MaxBytes caps one file.
	MaxBytes int64
	// Timeout caps one download, body included.
	Timeout time.Duration
	// MaxRedirects caps the redirects followed per file.
	MaxRedirects int
	UserAgent    string
	// AllowPrivate lets downloads reach private and loopback addresses;
	// only for tests against a local server.
	AllowPrivate bool
	// ExtraIntermediates complete servers' certificate chains that
	// leave out their intermediate (APR's does); the chain must still
	// end at a trusted root.
	ExtraIntermediates []*x509.Certificate
	// RootCAs replaces the system roots; only for tests.
	RootCAs *x509.CertPool
}

//go:embed certs/*.pem
var certFiles embed.FS

// knownIntermediates are the embedded intermediate certificates.
var knownIntermediates = func() []*x509.Certificate {
	var out []*x509.Certificate

	entries, _ := fs.ReadDir(certFiles, "certs")
	for _, e := range entries {
		b, err := certFiles.ReadFile("certs/" + e.Name())
		if err != nil {
			panic(err)
		}

		for block, rest := pem.Decode(b); block != nil; block, rest = pem.Decode(rest) {
			c, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				panic("fetch: " + e.Name() + ": " + err.Error())
			}

			out = append(out, c)
		}
	}

	return out
}()

// DefaultConfig returns limits for the chains' files, which are up to
// about 50 MB today.
func DefaultConfig() Config {
	return Config{
		MaxBytes:     200 << 20,
		Timeout:      10 * time.Minute,
		MaxRedirects: 5,
		UserAgent:    "sitnis/1.0",
		// Sectigo's SSL2BUY EMEA RSA DV CA, which openapi.apr.gov.rs
		// doesn't send.
		ExtraIntermediates: knownIntermediates,
	}
}

// tlsConfig verifies servers as usual, also accepting chains completed by
// cfg.ExtraIntermediates.
func tlsConfig(cfg Config) *tls.Config {
	t := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: cfg.RootCAs}
	if len(cfg.ExtraIntermediates) == 0 {
		return t
	}

	extra := x509.NewCertPool()
	for _, c := range cfg.ExtraIntermediates {
		extra.AddCert(c)
	}

	// Go's own verification can't be given intermediates, so it is done
	// here instead: the same checks (chain to a trusted root, name,
	// validity), with the extra intermediates added.
	t.InsecureSkipVerify = true
	t.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("the server sent no certificate")
		}

		opts := x509.VerifyOptions{
			DNSName:       cs.ServerName,
			Roots:         cfg.RootCAs,
			Intermediates: extra.Clone(),
		}
		for _, c := range cs.PeerCertificates[1:] {
			opts.Intermediates.AddCert(c)
		}

		_, err := cs.PeerCertificates[0].Verify(opts)

		return err
	}

	return t
}

// Fetcher reads the catalog and downloads price lists.
type Fetcher struct {
	catalog    httpclient.Client
	catalogURL string
	apiURL     string
	http       *http.Client
	cfg        Config
}

// New creates a fetcher. catalog fetches the catalog's JSON (it is a JSON
// API); the files are downloaded with a client of the fetcher's own.
func New(catalog httpclient.Client, cfg Config) *Fetcher {
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	if !cfg.AllowPrivate {
		dialer.Control = refusePrivate
	}

	transport := &http.Transport{
		Proxy:                 nil, // dial the file's host itself, so its address is checked
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       tlsConfig(cfg),
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: time.Minute,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConnsPerHost:   2,
	}

	return &Fetcher{
		catalog:    catalog,
		catalogURL: CatalogURL,
		apiURL:     APIURL,
		cfg:        cfg,
		http: &http.Client{
			Transport: transport,
			Timeout:   cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > cfg.MaxRedirects {
					return fmt.Errorf("%w: more than %d redirects", ErrRefused, cfg.MaxRedirects)
				}

				return checkURL(req.URL)
			},
		},
	}
}

// Close releases idle connections.
func (f *Fetcher) Close() error {
	f.http.CloseIdleConnections()
	return nil
}

// catalogPage is the part of a catalog search page the fetcher reads.
type catalogPage struct {
	Data []struct {
		Slug         string `json:"slug"`
		Organization *Org   `json:"organization"`
		Resources    []struct {
			Format string `json:"format"`
			URL    string `json:"url"`
		} `json:"resources"`
	} `json:"data"`
	NextPage *string `json:"next_page"`
}

// catalogDataset is the part of a dataset the fetcher reads.
type catalogDataset struct {
	Slug         string `json:"slug"`
	Organization *Org   `json:"organization"`
	Resources    []struct {
		Format string `json:"format"`
		URL    string `json:"url"`
	} `json:"resources"`
}

// Catalog lists every price list in the catalog: the rulebook chains'
// CSVs, then the registry retailers' files.
func (f *Fetcher) Catalog(ctx context.Context) ([]Resource, error) {
	out, err := f.chains(ctx)
	if err != nil {
		return nil, err
	}

	for _, rt := range pricelists.Retailers() {
		res, err := f.retailer(ctx, rt)
		if err != nil {
			return nil, fmt.Errorf("finding %s's price list: %w", rt.Name, err)
		}

		out = append(out, res...)
	}

	return out, nil
}

// retailer lists a registry retailer's files: its dataset's, or its
// organization's newest dataset's.
func (f *Fetcher) retailer(ctx context.Context, rt pricelists.Retailer) ([]Resource, error) {
	var d catalogDataset

	if rt.Dataset != "" {
		if err := f.catalog.GetJSON(ctx, f.apiURL+"datasets/"+url.PathEscape(rt.Dataset)+"/", nil, &d); err != nil {
			return nil, err
		}
	} else {
		var page struct {
			Data []catalogDataset `json:"data"`
		}

		q := url.Values{"sort": {"-created"}, "page_size": {"1"}}
		if err := f.catalog.GetJSON(ctx, f.apiURL+"organizations/"+url.PathEscape(rt.Organization)+"/datasets/?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}

		if len(page.Data) == 0 {
			return nil, nil
		}

		d = page.Data[0]
	}

	var out []Resource
	for _, r := range d.Resources {
		if !strings.EqualFold(r.Format, rt.Format) || r.URL == "" {
			continue
		}

		rt := rt
		out = append(out, Resource{Source: pricelists.SourceName(rt.Key, len(out)), URL: r.URL, Retailer: &rt, Org: d.Organization})
	}

	return out, nil
}

// chains lists the rulebook chains' price list CSVs.
func (f *Fetcher) chains(ctx context.Context) ([]Resource, error) {
	var out []Resource
	seen := map[string]bool{}

	for page := 1; ; page++ {
		// A fixed order: pages of relevance-sorted results overlap and
		// skip datasets.
		q := url.Values{"q": {catalogQuery}, "sort": {"created"}, "page_size": {fmt.Sprint(catalogPageSize)}, "page": {fmt.Sprint(page)}}

		var p catalogPage
		if err := f.catalog.GetJSON(ctx, f.catalogURL+"?"+q.Encode(), nil, &p); err != nil {
			return nil, fmt.Errorf("reading the catalog, page %d: %w", page, err)
		}

		for _, d := range p.Data {
			i := 0
			for _, r := range d.Resources {
				if !strings.EqualFold(r.Format, "csv") || r.URL == "" {
					continue
				}

				src := pricelists.SourceName(d.Slug, i)
				i++

				if !seen[src] {
					seen[src] = true
					out = append(out, Resource{Source: src, URL: r.URL, Org: d.Organization})
				}
			}
		}

		if p.NextPage == nil || len(p.Data) == 0 || page >= 100 {
			return out, nil
		}
	}
}

// Download asks for a file unless it is unchanged since prev. When it
// changed, body is the file (close it) and v its new validators; when
// it didn't, body is nil. Reading more than Config.MaxBytes from body
// fails with ErrTooLarge.
func (f *Fetcher) Download(ctx context.Context, rawURL string, prev Validators) (body io.ReadCloser, v Validators, changed bool, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, v, false, fmt.Errorf("%w: %w", ErrRefused, err)
	}

	if err := checkURL(u); err != nil {
		return nil, v, false, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, v, false, err
	}

	req.Header.Set("User-Agent", f.cfg.UserAgent)
	if prev.ETag != "" {
		req.Header.Set("If-None-Match", prev.ETag)
	}

	if prev.LastModified != "" {
		req.Header.Set("If-Modified-Since", prev.LastModified)
	}

	resp, err := f.http.Do(req)
	if err != nil {
		return nil, v, false, err
	}

	switch {
	case resp.StatusCode == http.StatusNotModified:
		resp.Body.Close()
		return nil, prev, false, nil
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		resp.Body.Close()
		return nil, v, false, fmt.Errorf("download answered %s", resp.Status)
	case resp.ContentLength > f.cfg.MaxBytes:
		resp.Body.Close()
		return nil, v, false, ErrTooLarge
	}

	v = Validators{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")}

	return &capped{r: resp.Body, left: f.cfg.MaxBytes}, v, true, nil
}

// checkURL allows only https URLs with a host.
func checkURL(u *url.URL) error {
	if u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: %q is not a plain https URL", ErrRefused, u.Redacted())
	}

	return nil
}

// refusePrivate is a dialer Control that refuses addresses inside the
// server's own networks (see netguard), checked after DNS resolution.
func refusePrivate(network, address string, c syscall.RawConn) error {
	if err := netguard.RefusePrivate(network, address, c); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}

	return nil
}

// capped closes over a body and fails once more than left bytes are read.
type capped struct {
	r    io.ReadCloser
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, ErrTooLarge
	}

	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}

	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return n, ErrTooLarge
	}

	return n, err
}

func (c *capped) Close() error { return c.r.Close() }
