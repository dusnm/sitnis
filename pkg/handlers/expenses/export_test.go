package expenses_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	"sitnis/pkg/handlers/expenses"
	"sitnis/pkg/models"
	"sitnis/pkg/services/itemexport"
	"sitnis/pkg/spreadsheet"
)

type fakeExporter struct {
	err      error
	sc       models.Scope
	filter   models.ItemFilter
	format   spreadsheet.Format
	currency string
}

func (f *fakeExporter) Export(_ context.Context, sc models.Scope, fl models.ItemFilter, format spreadsheet.Format, currency string) (itemexport.File, error) {
	f.sc, f.filter, f.format, f.currency = sc, fl, format, currency
	if f.err != nil {
		return itemexport.File{}, f.err
	}

	return itemexport.File{Name: "sitnis-stavke-2026-12-07." + string(format), ContentType: format.ContentType(), Rows: 2, Data: []byte("PK..")}, nil
}

func exportRouter(svc expenses.Exporter, p auth.Principal) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/items/export", expenses.ExportItems(svc))
	})

	return r
}

func TestExportItems(t *testing.T) {
	f := &fakeExporter{}
	rec := do(exportRouter(f, user), http.MethodGet, "/api/v1/items/export?format=ods&convert_to=EUR&merchant=maxi&uncategorized=true", "")
	h := rec.Header()
	if rec.Code != http.StatusOK || rec.Body.String() != "PK.." || h.Get("Content-Type") != "application/vnd.oasis.opendocument.spreadsheet" ||
		h.Get("Content-Disposition") != `attachment; filename="sitnis-stavke-2026-12-07.ods"` || h.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("%d %v %q", rec.Code, h, rec.Body.String())
	}

	if f.format != spreadsheet.ODS || f.currency != "EUR" || f.filter.Merchant != "maxi" || !f.filter.Uncategorized || f.sc.HouseholdID != user.HouseholdID {
		t.Fatalf("passed %+v", f)
	}

	for _, c := range []struct {
		target string
		err    error
		status int
		code   string
	}{
		{"/api/v1/items/export", nil, http.StatusUnprocessableEntity, "validation_error"},
		{"/api/v1/items/export?format=csv", nil, http.StatusUnprocessableEntity, "validation_error"},
		{"/api/v1/items/export?format=xlsx&convert_to=JPY", nil, http.StatusUnprocessableEntity, "validation_error"},
		{"/api/v1/items/export?format=xlsx&min_total=x", nil, http.StatusUnprocessableEntity, "validation_error"},
		{"/api/v1/items/export?format=xlsx", itemexport.ErrTooMany, http.StatusUnprocessableEntity, "too_many_items"},
	} {
		rec := do(exportRouter(&fakeExporter{err: c.err}, user), http.MethodGet, c.target, "")
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s: %d %s", c.target, rec.Code, rec.Body.String())
		}
	}

	if rec := do(exportRouter(f, nil), http.MethodGet, "/api/v1/items/export?format=xlsx", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
}
