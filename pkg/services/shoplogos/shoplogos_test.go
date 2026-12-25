package shoplogos

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"sitnis/pkg/pricelists/fetch"
	repo "sitnis/pkg/repositories/shoplogos"
	"sitnis/pkg/storage/local"
)

type fakeStore struct {
	seen    []repo.Org
	pending []repo.Logo
	saved   []repo.Result
	links   int
}

func (f *fakeStore) Seen(_ context.Context, orgs []repo.Org) error {
	f.seen = append(f.seen, orgs...)
	return nil
}

func (f *fakeStore) Next(context.Context, time.Time) (repo.Logo, bool, error) {
	if len(f.pending) == 0 {
		return repo.Logo{}, false, nil
	}

	l := f.pending[0]
	f.pending = f.pending[1:]

	return l, true, nil
}

func (f *fakeStore) Save(_ context.Context, res repo.Result) (string, error) {
	f.saved = append(f.saved, res)
	return "", nil
}

func (f *fakeStore) LinkSellers(context.Context) (int, error) {
	f.links++
	return 0, nil
}

func (f *fakeStore) Get(context.Context, string) (repo.Logo, error) { return repo.Logo{}, nil }

type fakeCatalog map[string]fetch.OrgDetails

func (f fakeCatalog) Organization(_ context.Context, id string) (fetch.OrgDetails, error) {
	d, ok := f[id]
	if !ok {
		return d, errors.New("unknown organization")
	}

	return d, nil
}

// fakeImages serves the URLs and sites it knows; asked records what.
type fakeImages struct {
	urls, sites map[string][]byte
	asked       []string
}

func (f *fakeImages) Image(_ context.Context, url string, _ int) ([]byte, error) {
	f.asked = append(f.asked, url)
	if b, ok := f.urls[url]; ok {
		return b, nil
	}

	return nil, errors.New("not an image")
}

func (f *fakeImages) FetchSize(_ context.Context, site string, _ int) ([]byte, error) {
	f.asked = append(f.asked, site)
	if b, ok := f.sites[site]; ok {
		return b, nil
	}

	return nil, errors.New("no icon")
}

func TestSeenKeepsCatalogOrganizations(t *testing.T) {
	store := &fakeStore{}
	l := New(store, fakeCatalog{}, &fakeImages{}, local.New(t.TempDir()), slog.New(slog.NewTextHandler(io.Discard, nil)))

	org := &fetch.Org{ID: "68f0ece19e69a823f887080b", Name: "Lidl", LogoThumbnail: "https://x/l.png"}
	err := l.Seen(context.Background(), []fetch.Resource{
		{Source: "lidl", Org: org},
		{Source: "lidl-1", Org: org},
		{Source: "odd", Org: &fetch.Org{ID: "../../etc", Name: "Odd"}},
		{Source: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(store.seen) != 1 || store.seen[0].ID != org.ID || store.seen[0].ThumbURL != org.LogoThumbnail {
		t.Fatalf("seen %+v, want only Lidl once", store.seen)
	}
}

func TestWorkFetchesLogosInOrder(t *testing.T) {
	store := &fakeStore{pending: []repo.Logo{
		{Org: repo.Org{ID: "a1"}},
		{Org: repo.Org{ID: "a2"}},
		{Org: repo.Org{ID: "a3"}},
		{Org: repo.Org{ID: "a4", ThumbURL: "https://x/a4-old.png"}, TaxID: "100000004"},
	}}
	catalog := fakeCatalog{
		// The logo as uploaded.
		"a1": {Org: fetch.Org{Logo: "https://x/a1.png", LogoThumbnail: "https://x/a1-100.png"}, BusinessNumber: "107730128", URL: "https://a1.example"},
		// Too large as uploaded: the thumbnail.
		"a2": {Org: fetch.Org{Logo: "https://x/a2-huge.png", LogoThumbnail: "https://x/a2-100.png"}, BusinessNumber: " 20699264 ", URL: "https://a2.example"},
		// No logo: the website's icon.
		"a3": {URL: "https://a3.example", BusinessNumber: "12"},
		// a4 can't be looked up: what was known is kept.
	}
	images := &fakeImages{
		urls:  map[string][]byte{"https://x/a1.png": []byte("a1"), "https://x/a2-100.png": []byte("a2")},
		sites: map[string][]byte{"https://a3.example": []byte("a3")},
	}
	files := local.New(t.TempDir())
	l := New(store, catalog, images, files, slog.New(slog.NewTextHandler(io.Discard, nil)))

	l.Work(context.Background())

	if len(store.saved) != 4 || store.links != 1 {
		t.Fatalf("saved %d, linked %d times", len(store.saved), store.links)
	}

	want := []repo.Result{
		{OrgID: "a1", TaxID: "107730128", Website: "https://a1.example"},
		{OrgID: "a2", MB: "20699264", Website: "https://a2.example"},
		{OrgID: "a3", Website: "https://a3.example"},
		{OrgID: "a4", TaxID: "100000004"},
	}
	for i, w := range want {
		got := store.saved[i]
		hasFile := got.FileKey != ""
		got.FileKey = ""
		if got != w {
			t.Errorf("saved[%d] = %+v, want %+v", i, got, w)
		}

		if hasFile != (i < 3) {
			t.Errorf("saved[%d] has a file: %v", i, hasFile)
		}
	}

	body, _, err := files.Get(context.Background(), store.saved[1].FileKey)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()

	if b, _ := io.ReadAll(body); string(b) != "a2" {
		t.Errorf("a2's stored logo = %q", b)
	}
}
