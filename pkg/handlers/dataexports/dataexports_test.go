package dataexports_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	handlers "sitnis/pkg/handlers/dataexports"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/services/dataexport"
)

var me = identity.User{ID: models.NewID(), SessionID: models.NewID(), HouseholdID: models.NewID()}

// exports answers with fixed exports: ready has a ZIP, pending doesn't.
type exports struct {
	ready, pending models.DataExport
	tooSoon        bool
}

func (x *exports) Request(context.Context, pgtype.UUID) (models.DataExport, error) {
	if x.tooSoon {
		return models.DataExport{}, dataexport.ErrTooSoon
	}

	return x.pending, nil
}

func (x *exports) List(context.Context, pgtype.UUID) ([]models.DataExport, error) {
	return []models.DataExport{x.pending, x.ready}, nil
}

func (x *exports) Open(_ context.Context, _, id pgtype.UUID) (io.ReadCloser, models.DataExport, error) {
	switch id {
	case x.ready.ID:
		return io.NopCloser(strings.NewReader("PK-zip")), x.ready, nil
	case x.pending.ID:
		return nil, x.pending, dataexport.ErrNotReady
	}

	return nil, models.DataExport{}, dataexport.ErrNotFound
}

func serve(x handlers.Exports, method, path string) *httptest.ResponseRecorder {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) { return me, nil })))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Post("/me/exports", handlers.Request(x), auth.Require())
		api.Get("/me/exports", handlers.List(x), auth.Require())
		api.Get("/me/exports/{id}/zip", handlers.ZIP(x), auth.Require())
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, path, nil))

	return rec
}

func fixture() *exports {
	ready := time.Date(2026, 12, 8, 23, 30, 0, 0, time.UTC) // the 9th in Belgrade

	return &exports{
		ready: models.DataExport{
			ID: models.NewID(), UserID: me.ID, Status: models.DataExportReady, StorageKey: "k", Size: 6,
			RequestedAt: ready.Add(-time.Minute), ReadyAt: ready, ExpiresAt: ready.Add(models.DataExportTTL),
		},
		pending: models.DataExport{ID: models.NewID(), UserID: me.ID, Status: models.DataExportPending, RequestedAt: ready},
	}
}

func TestRequest(t *testing.T) {
	x := fixture()
	rec := serve(x, http.MethodPost, "/api/v1/me/exports")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var body struct {
		Data struct {
			ID, Status string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.ID != x.pending.ID.String() || body.Data.Status != "pending" {
		t.Fatalf("body %s, %v", rec.Body, err)
	}

	x.tooSoon = true
	rec = serve(x, http.MethodPost, "/api/v1/me/exports")
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "export_too_soon") {
		t.Fatalf("too soon: %d %s", rec.Code, rec.Body)
	}
}

func TestList(t *testing.T) {
	x := fixture()
	rec := serve(x, http.MethodGet, "/api/v1/me/exports")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var body struct {
		Data []struct {
			ID, Status string
			Size       int64
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Data) != 2 ||
		body.Data[1].Status != "ready" || body.Data[1].Size != 6 || body.Data[0].Size != 0 {
		t.Fatalf("body %s, %v", rec.Body, err)
	}
}

func TestZIP(t *testing.T) {
	x := fixture()
	rec := serve(x, http.MethodGet, "/api/v1/me/exports/"+x.ready.ID.String()+"/zip")
	if rec.Code != http.StatusOK || rec.Body.String() != "PK-zip" {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	h := rec.Header()
	if h.Get("Content-Type") != "application/zip" || h.Get("Content-Length") != "6" ||
		h.Get("Content-Disposition") != `attachment; filename="sitnis-podaci-2026-12-09.zip"` || h.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("headers %v", h)
	}

	rec = serve(x, http.MethodGet, "/api/v1/me/exports/"+x.pending.ID.String()+"/zip")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "export_not_ready") {
		t.Fatalf("pending: %d %s", rec.Code, rec.Body)
	}

	for _, id := range []string{models.NewID().String(), "nope"} {
		if rec := serve(x, http.MethodGet, "/api/v1/me/exports/"+id+"/zip"); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", id, rec.Code, rec.Body)
		}
	}
}
