// Package storage defines how sitnis stores files such as profile photos.
// The implementation (local filesystem, S3-compatible object storage, ...)
// is chosen later; code depends only on Storage.
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound means no file is stored under the key.
var ErrNotFound = errors.New("file not found")

// Info describes a stored file.
type Info struct {
	ContentType string
	Size        int64
}

// Storage stores files under keys such as "users/<id>/photo-<id>.jpg".
// Keys are opaque to callers other than the one that chose them; the
// database stores them (e.g. users.photo_key).
type Storage interface {
	// Put stores info.Size bytes from r under key, replacing any file
	// there. Object stores need the size up front.
	Put(ctx context.Context, key string, r io.Reader, info Info) error

	// Get opens the file under key, or returns ErrNotFound. The caller
	// closes the reader.
	Get(ctx context.Context, key string) (io.ReadCloser, Info, error)

	// Delete removes the file under key. Deleting a missing file is not an
	// error.
	Delete(ctx context.Context, key string) error
}

// Object is a stored file as a listing shows it.
type Object struct {
	Key      string
	Size     int64
	Modified time.Time
}

// Lister is a Storage that can list what it holds, for maintenance such
// as finding files nothing refers to (`sitnis storage check`).
type Lister interface {
	// Walk calls fn for every stored file, in no particular order, and
	// stops at the first error fn returns, returning it.
	Walk(ctx context.Context, fn func(Object) error) error
}

// Orphans lists the files in l whose keys aren't in referenced, skipping
// those modified at or after before: a file is stored before the row
// that refers to it is committed, so a new one may only seem orphaned.
func Orphans(ctx context.Context, l Lister, referenced map[string]bool, before time.Time) ([]Object, error) {
	var out []Object
	err := l.Walk(ctx, func(o Object) error {
		if !referenced[o.Key] && o.Modified.Before(before) {
			out = append(out, o)
		}

		return nil
	})

	return out, err
}
