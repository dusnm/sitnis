package receipts_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/handlers/receipts"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	expensesrepo "sitnis/pkg/repositories/expenses"
	receiptsvc "sitnis/pkg/services/receipts"
)

const link = "https://suf.purs.gov.rs/v/?vl=A1o4WENFV0JC"

type fakeImporter struct {
	err      error
	gotOwner pgtype.UUID
	gotFor   pgtype.UUID
	gotLink  string
}

func (f *fakeImporter) Import(_ context.Context, sc models.Scope, l string, ownerID pgtype.UUID) (models.Expense, error) {
	f.gotOwner, f.gotLink, f.gotFor = sc.UserID, l, ownerID
	if f.err != nil {
		return models.Expense{}, f.err
	}

	return models.Expense{ID: models.NewID(), OwnerID: sc.UserID, HouseholdID: sc.HouseholdID, InvoiceNumber: "AB12CD34-EF56GH78-42",
		IssuedAt: time.Date(2026, 11, 25, 18, 30, 52, 0, time.UTC), Total: 45000, Currency: "RSD", URL: l}, nil
}

var user = identity.User{ID: models.NewID(), HouseholdID: models.NewID()}

func post(t *testing.T, svc receipts.Importer, p auth.Principal, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Post("/receipts", receipts.Import(svc))
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/receipts", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func TestImport(t *testing.T) {
	valid := fmt.Sprintf(`{"url": %q}`, link)

	for _, c := range []struct {
		name      string
		principal auth.Principal
		svcErr    error
		body      string
		status    int
	}{
		{"imported", user, nil, valid, http.StatusCreated},
		{"anonymous", nil, nil, valid, http.StatusUnauthorized},
		{"no url", user, nil, `{}`, http.StatusUnprocessableEntity},
		{"default port", user, nil, `{"url": "https://suf.purs.gov.rs:443/v/?vl=A1o4"}`, http.StatusCreated},
		{"other port", user, nil, `{"url": "https://suf.purs.gov.rs:8443/v/?vl=A1o4"}`, http.StatusUnprocessableEntity},
		{"other host", user, nil, `{"url": "https://example.com/v/?vl=A1o4"}`, http.StatusUnprocessableEntity},
		{"invalid link", user, fmt.Errorf("%w: checksum mismatch", receiptsvc.ErrInvalidQR), valid, http.StatusUnprocessableEntity},
		{"not a purchase", user, fmt.Errorf("%w: a Training receipt", receiptsvc.ErrNotAPurchase), valid, http.StatusUnprocessableEntity},
		{"duplicate", user, expensesrepo.ErrDuplicateInvoice, valid, http.StatusConflict},
		{"for a member", user, nil, fmt.Sprintf(`{"url": %q, "owner_id": %q}`, link, models.NewID()), http.StatusCreated},
		{"bad owner", user, nil, fmt.Sprintf(`{"url": %q, "owner_id": "milica"}`, link), http.StatusUnprocessableEntity},
		{"not a member", user, expensesrepo.ErrNotMember, valid, http.StatusUnprocessableEntity},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := post(t, &fakeImporter{err: c.svcErr}, c.principal, c.body)
			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}
		})
	}
}

func TestImportResponse(t *testing.T) {
	svc := &fakeImporter{}
	rec := post(t, svc, user, fmt.Sprintf(`{"url": %q}`, link))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	if svc.gotOwner != user.ID || svc.gotLink != link {
		t.Fatalf("service got %v %q", svc.gotOwner, svc.gotLink)
	}

	var body struct {
		Data struct {
			ID            string `json:"id"`
			InvoiceNumber string `json:"invoice_number"`
			Total         int64  `json:"total"`
			IssuedAt      string `json:"issued_at"`
			Merchant      string `json:"merchant"`
			URL           string `json:"url"`
			Items         []any  `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	d := body.Data
	if d.ID == "" || d.InvoiceNumber != "AB12CD34-EF56GH78-42" || d.Total != 45000 || d.IssuedAt != "2026-11-25T18:30:52Z" ||
		d.Merchant != "" || d.URL != link || d.Items == nil || len(d.Items) != 0 {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}

	if loc := rec.Header().Get("Location"); loc != "/api/v1/expenses/"+d.ID {
		t.Fatalf("Location %q", loc)
	}
}
