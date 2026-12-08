// Package local stores files in a directory on the local disk.
package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"sitnis/pkg/storage"
)

// ErrInvalidKey means a key isn't a plain relative path of lowercase
// letters, digits and . _ - / (no "..", no leading or trailing slash).
var ErrInvalidKey = errors.New("storage: invalid key")

var keyRE = regexp.MustCompile(`^[a-z0-9._-]+(/[a-z0-9._-]+)*$`)

var contentTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".pdf":  "application/pdf",
}

// Disk implements storage.Storage under a root directory. Files are
// written to a temporary file, synced and renamed into place, so readers
// never see a partial file; they are readable by the owner only.
type Disk struct {
	root string
}

var (
	_ storage.Storage = (*Disk)(nil)
	_ storage.Lister  = (*Disk)(nil)
)

// New returns a store under root (made absolute). Directories, the root
// included, are created on the first write, owner-only.
func New(root string) *Disk {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = filepath.Clean(root)
	}

	return &Disk{root: abs}
}

// path maps a key to a file inside the root, refusing anything that could
// leave it.
func (d *Disk) path(key string) (string, error) {
	if !keyRE.MatchString(key) || path.Clean(key) != key {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}

	for _, part := range strings.Split(key, "/") {
		if part == "." || part == ".." {
			return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
		}
	}

	p := filepath.Join(d.root, filepath.FromSlash(key))
	if rel, err := filepath.Rel(d.root, p); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}

	return p, nil
}

// Put implements storage.Storage. It reads at most info.Size bytes and
// fails if r holds more or fewer.
func (d *Disk) Put(ctx context.Context, key string, r io.Reader, info storage.Info) (err error) {
	p, err := d.path(key)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}

	f, err := os.CreateTemp(filepath.Dir(p), ".put-*")
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()

	n, err := io.Copy(f, io.LimitReader(r, info.Size+1))
	if err != nil {
		return err
	}

	if n != info.Size {
		return fmt.Errorf("storage: %s: got %d bytes, expected %d", key, n, info.Size)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := f.Sync(); err != nil {
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(f.Name(), p)
}

// Get implements storage.Storage.
func (d *Disk) Get(_ context.Context, key string) (io.ReadCloser, storage.Info, error) {
	p, err := d.path(key)
	if err != nil {
		return nil, storage.Info{}, err
	}

	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, storage.Info{}, storage.ErrNotFound
	}

	if err != nil {
		return nil, storage.Info{}, err
	}

	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, storage.Info{}, storage.ErrNotFound
	}

	ct := contentTypes[strings.ToLower(filepath.Ext(p))]
	if ct == "" {
		ct = "application/octet-stream"
	}

	return f, storage.Info{ContentType: ct, Size: st.Size()}, nil
}

// Delete implements storage.Storage.
func (d *Disk) Delete(_ context.Context, key string) error {
	p, err := d.path(key)
	if err != nil {
		return err
	}

	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// Walk implements storage.Lister: every regular file under the root whose
// path is a valid key, temporary files of unfinished writes included
// (".put-…"). Anything else there (other names, links) is not the store's
// and is skipped. A root that doesn't exist yet holds nothing.
func (d *Disk) Walk(ctx context.Context, fn func(storage.Object) error) error {
	return filepath.WalkDir(d.root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if p == d.root && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}

			return err
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		if !e.Type().IsRegular() {
			return nil
		}

		rel, err := filepath.Rel(d.root, p)
		if err != nil {
			return nil
		}

		key := filepath.ToSlash(rel)
		if _, err := d.path(key); err != nil {
			return nil
		}

		st, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil // deleted meanwhile
		}

		if err != nil {
			return err
		}

		return fn(storage.Object{Key: key, Size: st.Size(), Modified: st.ModTime()})
	})
}
