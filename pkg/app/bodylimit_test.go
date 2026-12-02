package app

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Photos are larger than other bodies; their handler caps them itself.
func TestBodyLimit(t *testing.T) {
	read := bodyLimit(func(w http.ResponseWriter, r *http.Request) error {
		_, err := io.ReadAll(r.Body)
		return err
	})

	big := func() io.Reader { return bytes.NewReader(make([]byte, MaxBody+1)) }

	if err := read(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, photoPath, big())); err != nil {
		t.Fatalf("photo upload over %d bytes refused: %v", MaxBody, err)
	}

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/v1/expenses", big()),
		httptest.NewRequest(http.MethodPost, photoPath, big()),
	} {
		if err := read(httptest.NewRecorder(), req); err == nil {
			t.Fatalf("%s %s: over %d bytes accepted", req.Method, req.URL.Path, MaxBody)
		}
	}
}
