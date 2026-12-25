package pricerefresh

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"sitnis/pkg/pricelists"
	"sitnis/pkg/pricelists/fetch"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/pricedownloads"
	"sitnis/pkg/shops"
)

// Fetcher lists and downloads price lists; *fetch.Fetcher implements it.
type Fetcher interface {
	Catalog(ctx context.Context) ([]fetch.Resource, error)
	Download(ctx context.Context, url string, prev fetch.Validators) (io.ReadCloser, fetch.Validators, bool, error)
}

// Downloads records what was fetched;
// *repositories/pricedownloads.Repository implements it.
type Downloads interface {
	Get(ctx context.Context, source string) (pricedownloads.Download, error)
	Save(ctx context.Context, d pricedownloads.Download) error
	StartRun(ctx context.Context, started time.Time) error
	FinishRun(ctx context.Context, started, finished time.Time, run pricedownloads.Run) error
}

// Locker keeps two servers from refreshing at once;
// *repositories/pricedownloads.Locker implements it.
type Locker interface {
	TryLock(ctx context.Context) (release func(), ok bool, err error)
}

// Sweeper categorizes stored items from the products;
// *services/categorize.Classifier implements it.
type Sweeper interface {
	Sweep(ctx context.Context) (int, error)
}

// Companies replaces the business register's companies;
// *repositories/companies.Repository implements it.
type Companies interface {
	Replace(ctx context.Context, list []shops.Company) (int, error)
}

// Logos records the shops whose price lists the catalog lists, for their
// logos; *services/shoplogos.Logos implements it.
type Logos interface {
	Seen(ctx context.Context, resources []fetch.Resource) error
}

// registerSource names the business register in price_list_downloads.
const registerSource = "apr-companies"

// registerEvery is how often the business register (updated monthly) is
// downloaded again.
const registerEvery = 7 * 24 * time.Hour

// Options adjust one run.
type Options struct {
	// ForceRegister downloads the business register even if it was
	// imported less than a week ago.
	ForceRegister bool
}

// ErrLocked means another server is refreshing; this run was skipped.
var ErrLocked = errors.New("another price list refresh is running")

// Summary counts one refresh's work.
type Summary struct {
	// Checked is every price list looked at; Unchanged those the server
	// or the hash said hadn't changed; Imported those replaced; Skipped
	// those not in the standard format; Failed those that couldn't be
	// fetched or imported.
	Checked, Unchanged, Imported, Skipped, Failed int
	// Categorized is how many items the sweep changed afterwards.
	Categorized int
	// Companies is how many companies were imported from the business
	// register (0 when it wasn't due or hadn't changed); RegisterFailed
	// reports a failed attempt.
	Companies      int
	RegisterFailed bool
}

// Refresher downloads the price lists that changed and imports them.
type Refresher struct {
	fetcher   Fetcher
	downloads Downloads
	locker    Locker
	products  Products
	companies Companies
	sweeper   Sweeper
	logos     Logos
	logger    *slog.Logger
	now       func() time.Time
}

// NewRefresher creates a refresher. companies may be nil: the business
// register is then never imported.
func NewRefresher(fetcher Fetcher, downloads Downloads, locker Locker, products Products, companies Companies, sweeper Sweeper, logger *slog.Logger) *Refresher {
	return &Refresher{
		fetcher: fetcher, downloads: downloads, locker: locker, products: products, companies: companies, sweeper: sweeper,
		logger: logger.With("component", "price-refresh"), now: time.Now,
	}
}

// WithLogos has each run record the catalog's shops for their logos.
func (r *Refresher) WithLogos(l Logos) *Refresher {
	r.logos = l
	return r
}

// Run refreshes every price list in the catalog once: a file is
// downloaded only when its server says it changed, and imported only when
// its content did. A file that fails is logged, recorded and retried on
// the next run; the others go on. Stored items are categorized again when
// any list changed. It returns ErrLocked when another server is refreshing.
func (r *Refresher) Run(ctx context.Context) (Summary, error) {
	return r.RunWith(ctx, Options{})
}

// RunWith is Run with options. After the price lists, it imports the
// business register when it was last imported a week ago or more (or
// opts.ForceRegister) and has changed.
func (r *Refresher) RunWith(ctx context.Context, opts Options) (Summary, error) {
	var sum Summary

	release, ok, err := r.locker.TryLock(ctx)
	if err != nil {
		return sum, fmt.Errorf("taking the refresh lock: %w", err)
	}

	if !ok {
		return sum, ErrLocked
	}
	defer release()

	started := r.now()
	if err := r.downloads.StartRun(ctx, started); err != nil {
		return sum, err
	}

	resources, err := r.fetcher.Catalog(ctx)
	if err != nil {
		return sum, err
	}

	if r.logos != nil {
		if err := r.logos.Seen(ctx, resources); err != nil {
			r.logger.WarnContext(ctx, "recording the shops for their logos failed", slog.Any("error", err))
		}
	}

	for _, res := range resources {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}

		sum.Checked++

		switch result, err := r.refresh(ctx, res); {
		case errors.Is(err, context.Canceled):
			return sum, err
		case err != nil:
			sum.Failed++
			r.logger.WarnContext(ctx, "price list refresh failed", slog.String("source", res.Source), slog.Any("error", err))
		default:
			switch result {
			case unchanged:
				sum.Unchanged++
			case imported:
				sum.Imported++
			case skipped:
				sum.Skipped++
			}
		}
	}

	if r.companies != nil {
		n, err := r.refreshRegister(ctx, opts.ForceRegister)
		switch {
		case errors.Is(err, context.Canceled):
			return sum, err
		case err != nil:
			sum.RegisterFailed = true
			r.logger.WarnContext(ctx, "business register refresh failed", slog.Any("error", err))
		default:
			sum.Companies = n
		}
	}

	if (sum.Imported > 0 || sum.Companies > 0) && r.sweeper != nil {
		if sum.Categorized, err = r.sweeper.Sweep(ctx); err != nil {
			return sum, fmt.Errorf("categorizing items: %w", err)
		}
	}

	run := pricedownloads.Run{Checked: sum.Checked, Imported: sum.Imported, Failed: sum.Failed, Categorized: sum.Categorized}
	if err := r.downloads.FinishRun(ctx, started, r.now(), run); err != nil {
		return sum, err
	}

	r.logger.InfoContext(ctx, "price lists refreshed",
		slog.Int("checked", sum.Checked), slog.Int("unchanged", sum.Unchanged), slog.Int("imported", sum.Imported),
		slog.Int("skipped", sum.Skipped), slog.Int("failed", sum.Failed), slog.Int("companies", sum.Companies),
		slog.Int("categorized", sum.Categorized))

	return sum, nil
}

// refreshRegister imports the business register when it's due and has
// changed, returning how many companies it imported (0: not due or
// unchanged).
func (r *Refresher) refreshRegister(ctx context.Context, force bool) (int, error) {
	prev, err := r.downloads.Get(ctx, registerSource)
	if err != nil && !errors.Is(err, repositories.ErrNotFound) {
		return 0, err
	}

	if !force && !prev.ImportedAt.IsZero() && r.now().Sub(prev.ImportedAt) < registerEvery {
		return 0, nil
	}

	d := prev
	d.Source, d.URL, d.CheckedAt, d.LastError = registerSource, shops.RegisterURL, r.now(), ""

	v := fetch.Validators{ETag: prev.ETag, LastModified: prev.LastModified}
	if prev.ImportedAt.IsZero() || prev.LastError != "" {
		v = fetch.Validators{}
	}

	n, err := r.importRegister(ctx, &d, v)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return 0, err
		}

		d.LastError = err.Error()
	}

	if saveErr := r.downloads.Save(ctx, d); saveErr != nil {
		return 0, errors.Join(err, saveErr)
	}

	return n, err
}

func (r *Refresher) importRegister(ctx context.Context, d *pricedownloads.Download, v fetch.Validators) (int, error) {
	body, next, changed, err := r.fetcher.Download(ctx, shops.RegisterURL, v)
	if err != nil {
		return 0, err
	}

	if !changed {
		d.ImportedAt = r.now() // not modified: as good as imported now
		return 0, nil
	}

	data, err := readAll(body)
	if err != nil {
		return 0, err
	}

	h := sha256.New()

	var list []shops.Company
	if _, err := shops.ParseRegister(io.TeeReader(bytes.NewReader(data), h), func(c shops.Company) error {
		list = append(list, c)
		return nil
	}); err != nil {
		return 0, err // old validators kept: the file wasn't read through
	}

	d.ETag, d.LastModified = next.ETag, next.LastModified

	sum := hex.EncodeToString(h.Sum(nil))
	if sum == d.SHA256 && !d.ImportedAt.IsZero() {
		d.ImportedAt = r.now()
		return 0, nil
	}

	n, err := r.companies.Replace(ctx, list)
	if err != nil {
		return 0, err
	}

	d.SHA256, d.ImportedAt = sum, r.now()

	return n, nil
}

// readAll reads and closes a download (capped by the fetcher).
func readAll(body io.ReadCloser) ([]byte, error) {
	defer body.Close()

	return io.ReadAll(body)
}

type result int

const (
	unchanged result = iota
	imported
	skipped
)

// refresh fetches one price list and imports it if it changed.
func (r *Refresher) refresh(ctx context.Context, res fetch.Resource) (result, error) {
	prev, err := r.downloads.Get(ctx, res.Source)
	if err != nil && !errors.Is(err, repositories.ErrNotFound) {
		return 0, err
	}

	// Ask "changed since?" only about a file that was handled before:
	// not after a new link, nor when the last attempt failed partway
	// (the server would say "not modified" about a file never imported).
	validators := fetch.Validators{ETag: prev.ETag, LastModified: prev.LastModified}
	if prev.URL != res.URL || prev.ImportedAt.IsZero() || prev.LastError != "" {
		validators = fetch.Validators{}
	}

	d := prev
	d.Source, d.URL, d.CheckedAt, d.LastError = res.Source, res.URL, r.now(), ""

	out, err := r.fetchAndImport(ctx, res, validators, &d)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return 0, err
		}

		d.LastError = err.Error()
	}

	if saveErr := r.downloads.Save(ctx, d); saveErr != nil {
		return 0, errors.Join(err, saveErr)
	}

	return out, err
}

func (r *Refresher) fetchAndImport(ctx context.Context, res fetch.Resource, v fetch.Validators, d *pricedownloads.Download) (result, error) {
	body, next, changed, err := r.fetcher.Download(ctx, res.URL, v)
	if err != nil {
		return 0, err
	}

	if !changed {
		return unchanged, nil
	}

	// Download first, then parse: some servers reset a client that
	// reads as slowly as parsing does.
	data, err := readAll(body)
	if err != nil {
		return 0, err
	}

	list, rep, hash, err := ParseResource(bytes.NewReader(data), res.Retailer)
	if len(rep.Unmapped) > 0 {
		r.logger.InfoContext(ctx, "price list categories not in the retailer registry; their products were skipped",
			slog.String("source", res.Source), slog.Any("categories", rep.Unmapped))
	}

	if err != nil {
		if errors.Is(err, pricelists.ErrNotPriceList) {
			r.logger.InfoContext(ctx, "not a price list in a known layout; skipped", slog.String("source", res.Source), slog.String("url", res.URL))
			d.ETag, d.LastModified = next.ETag, next.LastModified

			return skipped, nil
		}

		// Keep the old validators: the file wasn't read through.
		return 0, err
	}

	d.ETag, d.LastModified = next.ETag, next.LastModified

	if hash == d.SHA256 && !d.ImportedAt.IsZero() {
		return unchanged, nil
	}

	if err := r.products.ReplaceSource(ctx, res.Source, list); err != nil {
		return 0, err
	}

	d.SHA256, d.ImportedAt = hash, r.now()

	return imported, nil
}
