// Package shoplogos fetches the logos of the shops whose price lists are
// in the national open data catalog, so expenses can show them.
//
// The price list refresh tells it which catalog organizations it saw
// (Seen). A background worker then looks each one up for its business
// number and website, fetches the logo from its catalog profile (or,
// failing that, the website's icon), and stores it redrawn as a fresh
// Size×Size PNG, so nothing of the original file is kept. Clients only
// ever load logos from this server: no shop learns who shops there.
//
// Receipts name their seller by PIB. An organization that gave its PIB
// matches its receipts directly; one that gave its registration number
// (MB) matches the sellers that were matched to that registered company
// (shop_activities). LinkSellers keeps both in shop_logo_sellers.
package shoplogos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"sitnis/pkg/pricelists/fetch"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/shoplogos"
	"sitnis/pkg/storage"
)

// Size is the side of a stored logo, in pixels: sharp in a 36–44 px tile
// on a 3× screen.
const Size = 128

// Timeout bounds fetching and storing one logo.
const Timeout = 45 * time.Second

// RetryAfter is how long a logo that couldn't be fetched waits before it
// is tried again.
const RetryAfter = 7 * 24 * time.Hour

// interval is how often the worker looks for logos it wasn't woken for,
// and links new sellers.
const interval = 10 * time.Minute

// ErrNotFound means there is no logo (yet) for the organization.
var ErrNotFound = errors.New("no shop logo")

// Store keeps the logos; *repositories/shoplogos.Repository implements it.
type Store interface {
	Seen(ctx context.Context, orgs []repo.Org) error
	Next(ctx context.Context, retryBefore time.Time) (repo.Logo, bool, error)
	Save(ctx context.Context, res repo.Result) (string, error)
	LinkSellers(ctx context.Context) (int, error)
	Get(ctx context.Context, orgID string) (repo.Logo, error)
}

// Catalog looks organizations up; *fetch.Fetcher implements it.
type Catalog interface {
	Organization(ctx context.Context, id string) (fetch.OrgDetails, error)
}

// Images fetches and redraws images; *favicon.Fetcher implements it.
type Images interface {
	Image(ctx context.Context, url string, size int) ([]byte, error)
	FetchSize(ctx context.Context, site string, size int) ([]byte, error)
}

// Logos is the service and its worker.
type Logos struct {
	store   Store
	catalog Catalog
	images  Images
	files   storage.Storage
	logger  *slog.Logger
	now     func() time.Time

	ctx    context.Context
	cancel context.CancelFunc
	poke   chan struct{}
	done   chan struct{}

	mu      sync.Mutex
	started bool
	closed  bool
}

// New creates the service.
func New(store Store, catalog Catalog, images Images, files storage.Storage, logger *slog.Logger) *Logos {
	ctx, cancel := context.WithCancel(context.Background())

	return &Logos{
		store: store, catalog: catalog, images: images, files: files, logger: logger.With("component", "shop-logos"), now: time.Now,
		ctx: ctx, cancel: cancel, poke: make(chan struct{}, 1), done: make(chan struct{}),
	}
}

// Seen records the organizations behind the catalog's price lists and
// wakes the worker for the new ones.
func (l *Logos) Seen(ctx context.Context, resources []fetch.Resource) error {
	seen := map[string]bool{}
	var orgs []repo.Org
	for _, r := range resources {
		// The ID names the stored file: only the catalog's own form.
		if r.Org == nil || !orgID.MatchString(r.Org.ID) || seen[r.Org.ID] {
			continue
		}

		seen[r.Org.ID] = true
		orgs = append(orgs, repo.Org{ID: r.Org.ID, Name: r.Org.Name, LogoURL: r.Org.Logo, ThumbURL: r.Org.LogoThumbnail})
	}

	if err := l.store.Seen(ctx, orgs); err != nil {
		return fmt.Errorf("recording shop logos: %w", err)
	}

	l.Poke()

	return nil
}

// Logo opens an organization's stored logo; ErrNotFound when it has none.
func (l *Logos) Logo(ctx context.Context, orgID string) (io.ReadCloser, storage.Info, int, error) {
	logo, err := l.store.Get(ctx, orgID)
	if errors.Is(err, repositories.ErrNotFound) || (err == nil && logo.FileKey == "") {
		return nil, storage.Info{}, 0, ErrNotFound
	}

	if err != nil {
		return nil, storage.Info{}, 0, err
	}

	body, info, err := l.files.Get(ctx, logo.FileKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, storage.Info{}, 0, ErrNotFound
	}

	return body, info, logo.Version, err
}

// Start runs the worker in the background; Close stops it.
func (l *Logos) Start() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.started || l.closed {
		return
	}

	l.started = true
	go l.loop()
}

// Poke wakes the worker.
func (l *Logos) Poke() {
	select {
	case l.poke <- struct{}{}:
	default:
	}
}

// Close stops the worker and waits for it. It implements io.Closer.
func (l *Logos) Close() error {
	l.mu.Lock()
	started := l.started
	l.closed = true
	l.mu.Unlock()

	l.cancel()
	if started {
		<-l.done
	}

	return nil
}

func (l *Logos) loop() {
	defer close(l.done)

	t := time.NewTicker(interval)
	defer t.Stop()

	l.Work(l.ctx)
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.poke:
			l.Work(l.ctx)
		case <-t.C:
			l.Work(l.ctx)
		}
	}
}

// Work fetches every logo that is due, then links sellers to logos.
func (l *Logos) Work(ctx context.Context) {
	for ctx.Err() == nil && l.FetchNext(ctx) {
	}

	if ctx.Err() != nil {
		return
	}

	if n, err := l.store.LinkSellers(ctx); err != nil {
		l.logger.Error("linking sellers to shop logos", slog.Any("error", err))
	} else if n > 0 {
		l.logger.Info("linked sellers to shop logos", slog.Int("sellers", n))
	}
}

// FetchNext fetches the logo that is due longest and records how it went;
// false when none was due, or it couldn't be recorded.
func (l *Logos) FetchNext(ctx context.Context) bool {
	logo, ok, err := l.store.Next(ctx, l.now().Add(-RetryAfter))
	if err != nil {
		l.logger.Error("finding shop logos to fetch", slog.Any("error", err))
		return false
	}

	if !ok {
		return false
	}

	res := l.fetch(ctx, logo)
	if ctx.Err() != nil {
		l.remove(res.FileKey)
		return false
	}

	replaced, err := l.store.Save(ctx, res)
	if err != nil {
		l.logger.Error("recording a shop logo", slog.String("org", logo.ID), slog.Any("error", err))
		l.remove(res.FileKey)

		return false
	}

	l.remove(replaced)

	return true
}

var (
	orgID = regexp.MustCompile(`^[0-9a-f]{24}$`)
	pib   = regexp.MustCompile(`^[0-9]{9}$`)
	mb    = regexp.MustCompile(`^[0-9]{8}$`)
)

// fetch looks the organization up and fetches and stores its logo: the
// one on its profile, as uploaded or the thumbnail, else its website's
// icon. FileKey is "" when there was none.
func (l *Logos) fetch(ctx context.Context, logo repo.Logo) repo.Result {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	res := repo.Result{OrgID: logo.ID, TaxID: logo.TaxID, MB: logo.MB, Website: logo.Website}
	logoURL, thumbURL := logo.LogoURL, logo.ThumbURL

	if d, err := l.catalog.Organization(ctx, logo.ID); err != nil {
		l.logger.Warn("looking up a shop's organization", slog.String("org", logo.ID), slog.Any("error", err))
	} else {
		n := strings.TrimSpace(d.BusinessNumber)
		res.TaxID, res.MB = "", ""
		switch {
		case pib.MatchString(n):
			res.TaxID = n
		case mb.MatchString(n):
			res.MB = n
		}

		res.Website = strings.TrimSpace(d.URL)
		logoURL, thumbURL = d.Logo, d.LogoThumbnail
	}

	var png []byte
	for _, u := range []string{logoURL, thumbURL} {
		if u == "" || png != nil {
			continue
		}

		var err error
		if png, err = l.images.Image(ctx, u, Size); err != nil {
			l.logger.Info("a shop logo couldn't be used", slog.String("org", logo.ID), slog.String("url", u), slog.Any("error", err))
			png = nil
		}
	}

	if png == nil && res.Website != "" {
		var err error
		if png, err = l.images.FetchSize(ctx, res.Website, Size); err != nil {
			l.logger.Info("no icon on a shop's website", slog.String("org", logo.ID), slog.String("website", res.Website), slog.Any("error", err))
			png = nil
		}
	}

	if png == nil || ctx.Err() != nil {
		return res
	}

	key := fmt.Sprintf("shop-logos/%s-%d.png", logo.ID, l.now().UnixNano())
	if err := l.files.Put(ctx, key, bytes.NewReader(png), storage.Info{ContentType: "image/png", Size: int64(len(png))}); err != nil {
		l.logger.Error("storing a shop logo", slog.String("org", logo.ID), slog.Any("error", err))
		return res
	}

	res.FileKey = key

	return res
}

func (l *Logos) remove(key string) {
	if key == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := l.files.Delete(ctx, key); err != nil {
		l.logger.Warn("deleting a shop logo", slog.String("key", key), slog.Any("error", err))
	}
}
