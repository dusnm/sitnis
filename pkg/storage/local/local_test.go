package local_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
