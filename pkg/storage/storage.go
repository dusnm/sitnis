// Package storage defines how sitnis stores files such as profile photos.
// The implementation (local filesystem, S3-compatible object storage, ...)
// is chosen later; code depends only on Storage.
package storage

import (
	"context"
	"errors"
	"io"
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
