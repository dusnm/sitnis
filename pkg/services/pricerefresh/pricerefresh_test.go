package pricerefresh

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/pricelists"
	"sitnis/pkg/pricelists/fetch"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/pricedownloads"
	"sitnis/pkg/repositories/products"
	"sitnis/pkg/shops"
)

const header = "KATEGORIJA;NAZIV KATEGORIJE;Naziv proizvoda;Robna marka;Barkod proizvoda\n"

func list(rows ...string) string { return header + strings.Join(rows, "\n") + "\n" }

// file is what a fake server holds for one URL.
type file struct {
	body string
	etag string
	err  error
	// cut fails the body after it, like a reset connection.
	cut bool
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset by peer") }

type fakeFetcher struct {
	resources []fetch.Resource
	files     map[string]file
	sent      map[string]fetch.Validators
}

func (f *fakeFetcher) Catalog(context.Context) ([]fetch.Resource, error) { return f.resources, nil }

func (f *fakeFetcher) Download(_ context.Context, url string, prev fetch.Validators) (io.ReadCloser, fetch.Validators, bool, error) {
	f.sent[url] = prev

	fl := f.files[url]
	if fl.err != nil {
		return nil, fetch.Validators{}, false, fl.err
	}

	if fl.etag != "" && prev.ETag == fl.etag {
		return nil, prev, false, nil
	}

	var r io.Reader = strings.NewReader(fl.body)
	if fl.cut {
		r = io.MultiReader(r, failingReader{})
	}

	return io.NopCloser(r), fetch.Validators{ETag: fl.etag}, true, nil
}

type fakeDownloads struct {
	saved    map[string]pricedownloads.Download
	finished int
}

func (f *fakeDownloads) Get(_ context.Context, source string) (pricedownloads.Download, error) {
	d, ok := f.saved[source]
	if !ok {
		return pricedownloads.Download{}, repositories.ErrNotFound
	}

	return d, nil
}

func (f *fakeDownloads) Save(_ context.Context, d pricedownloads.Download) error {
	f.saved[d.Source] = d
	return nil
}

func (f *fakeDownloads) StartRun(context.Context, time.Time) error { return nil }

func (f *fakeDownloads) FinishRun(context.Context, time.Time, time.Time, pricedownloads.Run) error {
	f.finished++
	return nil
}

type fakeLocker struct{ held, released bool }

func (f *fakeLocker) TryLock(context.Context) (func(), bool, error) {
	if f.held {
		return func() {}, false, nil
	}

	return func() { f.released = true }, true, nil
}

type fakeProducts struct{ replaced map[string][]products.Product }

func (f *fakeProducts) ReplaceSource(_ context.Context, source string, list []products.Product) error {
	f.replaced[source] = list
	return nil
}

type fakeSweeper struct{ calls int }

func (f *fakeSweeper) Sweep(context.Context) (int, error) {
	f.calls++
	return 7, nil
}

type world struct {
	fetcher   *fakeFetcher
	downloads *fakeDownloads
	locker    *fakeLocker
	products  *fakeProducts
	sweeper   *fakeSweeper
	refresher *Refresher
}

func newWorld() *world {
	w := &world{
		fetcher: &fakeFetcher{
			resources: []fetch.Resource{
				{Source: "gomex", URL: "https://gomex/c.csv"},
				{Source: "lidl", URL: "https://lidl/EAN.csv"},
				{Source: "broken", URL: "https://broken/c.csv"},
				{Source: "idea", URL: "https://idea/c.csv"},
			},
			files: map[string]file{
				"https://gomex/c.csv":  {body: list("1;;MLEKO 1L;X;8600947909156", "24;;PIVO JELEN 0,5L;Y;"), etag: `"g1"`},
				"https://lidl/EAN.csv": {body: "EANCODE;NAZIV_PROIZVODA\n1;x\n"},
				"https://broken/c.csv": {err: errors.New("connection reset")},
				"https://idea/c.csv":   {body: list("5;;HLEB SAVA 500G;SAVA;")}, // no ETag
			},
			sent: map[string]fetch.Validators{},
		},
		downloads: &fakeDownloads{saved: map[string]pricedownloads.Download{}},
		locker:    &fakeLocker{},
		products:  &fakeProducts{replaced: map[string][]products.Product{}},
		sweeper:   &fakeSweeper{},
	}

	w.refresher = NewRefresher(w.fetcher, w.downloads, w.locker, w.products, nil, w.sweeper, slog.New(slog.DiscardHandler))

	return w
}

func TestRefreshRun(t *testing.T) {
	w := newWorld()

	sum, err := w.refresher.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// The broken file fails without stopping the others; Lidl's other
	// layout is skipped.
	if sum != (Summary{Checked: 4, Imported: 2, Skipped: 1, Failed: 1, Categorized: 7}) {
		t.Fatalf("first run %+v", sum)
	}

	if len(w.products.replaced) != 2 || len(w.products.replaced["gomex"]) != 2 || w.sweeper.calls != 1 || !w.locker.released || w.downloads.finished != 1 {
		t.Fatalf("replaced %v, %d sweeps, released %v", w.products.replaced, w.sweeper.calls, w.locker.released)
	}

	if d := w.downloads.saved["broken"]; d.LastError == "" || !d.ImportedAt.IsZero() {
		t.Fatalf("broken recorded %+v", d)
	}

	if d := w.downloads.saved["gomex"]; d.ETag != `"g1"` || d.SHA256 == "" || d.ImportedAt.IsZero() || d.LastError != "" {
		t.Fatalf("gomex recorded %+v", d)
	}

	// Second run: Gomex answers 304 to its ETag; IDEA has no ETag, so it
	// is downloaded again but its hash is the same. Nothing is imported,
	// and no sweep runs.
	w.products.replaced = map[string][]products.Product{}

	sum, err = w.refresher.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if sum.Unchanged != 2 || sum.Imported != 0 || sum.Failed != 1 || len(w.products.replaced) != 0 || w.sweeper.calls != 1 {
		t.Fatalf("second run %+v, replaced %v, %d sweeps", sum, w.products.replaced, w.sweeper.calls)
	}

	if w.fetcher.sent["https://gomex/c.csv"].ETag != `"g1"` {
		t.Fatalf("validators sent %+v", w.fetcher.sent)
	}

	// IDEA changes: imported again, and the sweep runs.
	w.fetcher.files["https://idea/c.csv"] = file{body: list("5;;HLEB SAVA 500G;SAVA;", "1;;JOGURT 1L;;")}

	if sum, _ = w.refresher.Run(t.Context()); sum.Imported != 1 || len(w.products.replaced["idea"]) != 2 || w.sweeper.calls != 2 {
		t.Fatalf("third run %+v", sum)
	}

	// A new link for a source drops the old validators.
	w.fetcher.resources[0].URL = "https://gomex/new.csv"
	w.fetcher.files["https://gomex/new.csv"] = w.fetcher.files["https://gomex/c.csv"]

	_, _ = w.refresher.Run(t.Context())
	if w.fetcher.sent["https://gomex/new.csv"].ETag != "" {
		t.Fatalf("sent the old link's validators: %+v", w.fetcher.sent["https://gomex/new.csv"])
	}
}

func TestRefreshLocked(t *testing.T) {
	w := newWorld()
	w.locker.held = true

	if _, err := w.refresher.Run(t.Context()); !errors.Is(err, ErrLocked) || len(w.fetcher.sent) != 0 {
		t.Fatalf("error %v, %d downloads", err, len(w.fetcher.sent))
	}
}

func TestRefreshCancelled(t *testing.T) {
	w := newWorld()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := w.refresher.Run(ctx); !errors.Is(err, context.Canceled) || w.downloads.finished != 0 || !w.locker.released {
		t.Fatalf("error %v, finished %d, released %v", err, w.downloads.finished, w.locker.released)
	}
}

func TestParseResource(t *testing.T) {
	csv := list("1;;MLEKO 1L;X;8600947909156", "1;;MLEKO 1L;X;8600947909156", "1;;JOGURT;X;", "3;;JOGURT;X;", "1;;500G;X;")

	got, rep, sum, err := ParseResource(strings.NewReader(csv), nil)
	if err != nil {
		t.Fatal(err)
	}

	// The duplicate is kept once, "500G" normalizes to nothing.
	if len(got) != 3 || rep.Rows != 5 || rep.Products != 3 || rep.WithGTIN != 1 || rep.Ambiguous != 1 || len(sum) != 64 {
		t.Fatalf("products %+v, report %+v, sum %q", got, rep, sum)
	}

	if _, _, again, _ := ParseResource(strings.NewReader(csv), nil); again != sum {
		t.Fatal("the same file hashed differently")
	}
}

func TestSchedule(t *testing.T) {
	cfg := DefaultSchedule()
	bg := cfg.Location
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, bg) }

	for name, c := range map[string]struct{ now, want time.Time }{
		"before 04:00":     {at(2026, 12, 1, 3, 59), at(2026, 12, 1, 4, 0)},
		"at 04:00":         {at(2026, 12, 1, 4, 0), at(2026, 12, 2, 4, 0)},
		"evening":          {at(2026, 12, 1, 22, 0), at(2026, 12, 2, 4, 0)},
		"month end":        {at(2026, 12, 31, 12, 0), at(2027, 1, 1, 4, 0)},
		"before DST start": {at(2027, 3, 27, 12, 0), at(2027, 3, 28, 4, 0)}, // clocks go forward at 02:00 on the 28th
		"before DST end":   {at(2026, 10, 24, 12, 0), at(2026, 10, 25, 4, 0)},
	} {
		got := cfg.NextDaily(c.now)
		if !got.Equal(c.want) || got.In(bg).Hour() != 4 {
			t.Errorf("%s: NextDaily(%v) = %v, want %v", name, c.now, got, c.want)
		}
	}

	// From UTC: 04:00 Belgrade is 03:00 UTC in winter.
	if got := cfg.NextDaily(time.Date(2026, 12, 1, 2, 30, 0, 0, time.UTC)); !got.Equal(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("from UTC: %v", got)
	}

	now := at(2026, 12, 1, 15, 0)
	for name, c := range map[string]struct{ last, want time.Time }{
		"never ran":      {time.Time{}, now.Add(2 * time.Minute)},
		"ran 30 h ago":   {now.Add(-30 * time.Hour), now.Add(2 * time.Minute)},
		"ran this night": {at(2026, 12, 1, 4, 20), at(2026, 12, 2, 4, 0)},
		"ran 25 h ago":   {now.Add(-25 * time.Hour), at(2026, 12, 2, 4, 0)},
	} {
		if got := cfg.FirstRun(now, c.last); !got.Equal(c.want) {
			t.Errorf("%s: FirstRun = %v, want %v", name, got, c.want)
		}
	}
}

type fakeLast struct{ t time.Time }

func (f fakeLast) LastFinished(context.Context) (time.Time, error) { return f.t, nil }

// blockingRunner counts runs and blocks until its context ends.
type blockingRunner struct{ started chan struct{} }

func (b *blockingRunner) Run(ctx context.Context) (Summary, error) {
	b.started <- struct{}{}
	<-ctx.Done()

	return Summary{}, ctx.Err()
}

// The scheduler catches up after start, and Close stops a run in progress.
func TestSchedulerCatchUpAndClose(t *testing.T) {
	cfg := DefaultSchedule()
	cfg.CatchUpDelay = 10 * time.Millisecond

	r := &blockingRunner{started: make(chan struct{}, 1)}
	s := NewScheduler(r, fakeLast{}, cfg, slog.New(slog.DiscardHandler))
	s.Start()
	s.Start() // once

	select {
	case <-r.started:
	case <-time.After(5 * time.Second):
		t.Fatal("no catch-up run")
	}

	done := make(chan struct{})
	go func() { _ = s.Close(); close(done) }()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close didn't stop the run")
	}
}

// A registry retailer's file is read by its own layout.
func TestRefreshRetailer(t *testing.T) {
	w := newWorld()
	rt := retailer("psecaposla")
	w.fetcher.resources = []fetch.Resource{{Source: "psecaposla", URL: "https://pp/c.csv", Retailer: &rt}}
	w.fetcher.files["https://pp/c.csv"] = file{body: "ŠIFRA,BARKOD,ARTIKAL,CENA\nA1,4011905195162,TX KRAGNA L-XL,1545\n"}

	sum, err := w.refresher.Run(t.Context())
	if err != nil || sum.Imported != 1 {
		t.Fatalf("summary %+v, %v", sum, err)
	}

	got := w.products.replaced["psecaposla"]
	if len(got) != 1 || got[0].Code != 25 || got[0].NameKey != "tx kragna xl" {
		t.Fatalf("products %+v", got)
	}
}

type fakeCompanies struct{ replaced [][]shops.Company }

func (f *fakeCompanies) Replace(_ context.Context, list []shops.Company) (int, error) {
	f.replaced = append(f.replaced, list)
	return len(list), nil
}

const register = `{"DatumPreseka": "2026-11-30", "Podaci": {
	"20700181": {"PoslovnoIme": "CORTIX DOO, BEOGRAD (NOVI BEOGRAD)", "NazivOpstine": "НОВИ БЕОГРАД", "NazivStatus": "Активан", "SifraDelatnosti": "4771"}}}`

// The business register is imported weekly (or when forced), only when
// it changed, and its import triggers a sweep.
func TestRefreshRegister(t *testing.T) {
	w := newWorld()
	w.fetcher.resources = nil
	w.fetcher.files[shops.RegisterURL] = file{body: register}

	companies := &fakeCompanies{}
	now := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	w.refresher = NewRefresher(w.fetcher, w.downloads, w.locker, w.products, companies, w.sweeper, slog.New(slog.DiscardHandler))
	w.refresher.now = func() time.Time { return now }

	sum, err := w.refresher.Run(t.Context())
	if err != nil || sum.Companies != 1 || len(companies.replaced) != 1 || w.sweeper.calls != 1 {
		t.Fatalf("first run %+v, %v, %d replaces, %d sweeps", sum, err, len(companies.replaced), w.sweeper.calls)
	}

	// The next night: not due.
	now = now.Add(24 * time.Hour)
	delete(w.fetcher.sent, shops.RegisterURL)

	if sum, _ = w.refresher.Run(t.Context()); sum.Companies != 0 || len(w.fetcher.sent) != 0 {
		t.Fatalf("not due: %+v, fetched %v", sum, w.fetcher.sent)
	}

	// Forced, but unchanged: downloaded, not imported, no sweep.
	if sum, _ = w.refresher.RunWith(t.Context(), Options{ForceRegister: true}); sum.Companies != 0 || len(companies.replaced) != 1 || w.sweeper.calls != 1 {
		t.Fatalf("forced, unchanged: %+v", sum)
	}

	// A week later, changed: imported.
	now = now.Add(8 * 24 * time.Hour)
	w.fetcher.files[shops.RegisterURL] = file{body: strings.Replace(register, "4771", "4772", 1)}

	if sum, _ = w.refresher.Run(t.Context()); sum.Companies != 1 || len(companies.replaced) != 2 {
		t.Fatalf("a week later: %+v", sum)
	}

	// A broken register is reported and retried, not fatal.
	now = now.Add(8 * 24 * time.Hour)
	w.fetcher.files[shops.RegisterURL] = file{body: "[]"}

	if sum, err = w.refresher.Run(t.Context()); err != nil || !sum.RegisterFailed || w.downloads.saved["apr-companies"].LastError == "" {
		t.Fatalf("broken register: %+v, %v", sum, err)
	}
}

// A download that fails partway keeps no validators, so the next run
// downloads the file again instead of hearing "not modified" about a file
// never imported.
func TestRefreshAfterPartialDownload(t *testing.T) {
	w := newWorld()
	w.fetcher.resources = []fetch.Resource{{Source: "eurosam", URL: "https://eurosam/c.csv"}}
	good := list("1;;MLEKO 1L;X;8600947909156")
	w.fetcher.files["https://eurosam/c.csv"] = file{body: good[:len(header)+4], etag: `"e1"`, cut: true}

	if sum, _ := w.refresher.Run(t.Context()); sum.Failed != 1 {
		t.Fatalf("first run %+v", sum)
	}

	if d := w.downloads.saved["eurosam"]; d.ETag != "" || d.LastError == "" {
		t.Fatalf("saved %+v", d)
	}

	// The server now serves the whole (same-version) file.
	w.fetcher.files["https://eurosam/c.csv"] = file{body: good, etag: `"e1"`}

	if sum, _ := w.refresher.Run(t.Context()); sum.Imported != 1 || w.fetcher.sent["https://eurosam/c.csv"].ETag != "" {
		t.Fatalf("second run %+v, sent %+v", sum, w.fetcher.sent["https://eurosam/c.csv"])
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
