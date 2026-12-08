package local_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/storage"
	"sitnis/pkg/storage/local"
)

func TestDisk(t *testing.T) {
	root := t.TempDir()
	d := local.New(filepath.Join(root, "store"))

	ctx := context.Background()
	key := "users/0193/photo-01a2.jpg"
	put := func(body string) error {
		return d.Put(ctx, key, strings.NewReader(body), storage.Info{ContentType: "image/jpeg", Size: int64(len(body))})
	}

	if err := put("first"); err != nil {
		t.Fatal(err)
	}

	if err := put("second"); err != nil {
		t.Fatal(err)
	}

	r, info, err := d.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	b, _ := io.ReadAll(r)
	_ = r.Close()
	if string(b) != "second" || info.Size != 6 || info.ContentType != "image/jpeg" {
		t.Fatalf("Get = %q %+v", b, info)
	}

	st, _ := os.Stat(filepath.Join(root, "store", "users", "0193", "photo-01a2.jpg"))
	if st == nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v", st)
	}

	// A short body is refused and leaves the old file and no temp file.
	if err := d.Put(ctx, key, strings.NewReader("abc"), storage.Info{Size: 10}); err == nil {
		t.Fatal("short body accepted")
	}

	entries, _ := os.ReadDir(filepath.Join(root, "store", "users", "0193"))
	if len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}

	if err := d.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}

	if err := d.Delete(ctx, key); err != nil {
		t.Fatalf("deleting a missing file: %v", err)
	}

	if _, _, err := d.Get(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Get after delete: %v", err)
	}
}

func TestDiskRefusesEscapingKeys(t *testing.T) {
	root := t.TempDir()
	d := local.New(filepath.Join(root, "store"))

	if err := os.WriteFile(filepath.Join(root, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"../secret", "a/../../secret", "/etc/passwd", "a//b", "a/./b", ".", "..", "", "A/B", "a\\b", "users/x/", "a b"} {
		if _, _, err := d.Get(context.Background(), key); !errors.Is(err, local.ErrInvalidKey) {
			t.Errorf("Get(%q) = %v", key, err)
		}

		if err := d.Put(context.Background(), key, strings.NewReader("x"), storage.Info{Size: 1}); !errors.Is(err, local.ErrInvalidKey) {
			t.Errorf("Put(%q) = %v", key, err)
		}
	}
}

func TestDiskWalk(t *testing.T) {
	root := t.TempDir()
	d := local.New(filepath.Join(root, "store"))
	ctx := context.Background()

	// Nothing stored yet: no root directory, nothing to list.
	if err := d.Walk(ctx, func(o storage.Object) error { t.Errorf("listed %q", o.Key); return nil }); err != nil {
		t.Fatalf("Walk without a root: %v", err)
	}

	for _, key := range []string{"users/a/photo-1.jpg", "reports/2026-11/b.pdf", "exports/c.zip"} {
		if err := d.Put(ctx, key, strings.NewReader("abc"), storage.Info{Size: 3}); err != nil {
			t.Fatal(err)
		}
	}

	// Not the store's: a name that can't be a key, and a link.
	if err := os.WriteFile(filepath.Join(root, "store", "README.TXT"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(root, "store", "exports", "c.zip"), filepath.Join(root, "store", "link.zip")); err != nil {
		t.Fatal(err)
	}

	var keys []string
	err := d.Walk(ctx, func(o storage.Object) error {
		if o.Size != 3 || o.Modified.IsZero() {
			t.Errorf("%q: %+v", o.Key, o)
		}

		keys = append(keys, o.Key)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	slices.Sort(keys)
	if want := []string{"exports/c.zip", "reports/2026-11/b.pdf", "users/a/photo-1.jpg"}; !slices.Equal(keys, want) {
		t.Fatalf("keys = %q, want %q", keys, want)
	}

	// fn's error stops the walk.
	stop := errors.New("stop")
	n := 0
	if err := d.Walk(ctx, func(storage.Object) error { n++; return stop }); !errors.Is(err, stop) || n != 1 {
		t.Fatalf("Walk = %v after %d", err, n)
	}
}

func TestOrphans(t *testing.T) {
	d := local.New(t.TempDir())
	ctx := context.Background()

	for _, key := range []string{"users/a/photo-1.jpg", "users/a/photo-old.jpg", "reports/x.pdf", "exports/new.zip"} {
		if err := d.Put(ctx, key, strings.NewReader("abc"), storage.Info{Size: 3}); err != nil {
			t.Fatal(err)
		}
	}

	referenced := map[string]bool{"users/a/photo-1.jpg": true, "reports/x.pdf": true}

	// Everything is new: nothing is old enough to be an orphan.
	if got, err := storage.Orphans(ctx, d, referenced, time.Now().Add(-time.Hour)); err != nil || len(got) != 0 {
		t.Fatalf("new files: %+v, %v", got, err)
	}

	got, err := storage.Orphans(ctx, d, referenced, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	var keys []string
	for _, o := range got {
		keys = append(keys, o.Key)
	}

	slices.Sort(keys)
	if want := []string{"exports/new.zip", "users/a/photo-old.jpg"}; !slices.Equal(keys, want) {
		t.Fatalf("orphans = %q, want %q", keys, want)
	}
}
