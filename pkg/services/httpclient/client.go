package httpclient

import (
	"context"
	"net/http"
)

// Client is what callers depend on, so the plain Service and its
// decorators (such as Cached) are interchangeable.
type Client interface {
	// DoJSON sends req and decodes a successful JSON response into out,
	// which may be nil to discard the body.
	DoJSON(ctx context.Context, req Request, out any) error
	// GetJSON fetches url and decodes its JSON body into out.
	GetJSON(ctx context.Context, url string, header http.Header, out any) error
	// Close releases the client's resources.
	Close()
}

var _ Client = (*Service)(nil)
