package expenses_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/handlers/expenses"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	expensessvc "sitnis/pkg/services/expenses"
)

type fakeCreator struct {
	err     error
	gotUser pgtype.UUID
}

func (f *fakeCreator) Create(_ context.Context, sc models.Scope, e models.Expense) (models.Expense, error) {
	f.gotUser = sc.UserID
	if f.err != nil {
		return models.Expense{}, f.err
	}

	return e, nil
}

var user = identity.User{ID: models.NewID(), HouseholdID: models.NewID()}

// router authenticates every request as p (nil: anonymous).
func router(svc expenses.Creator, p auth.Principal) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Post("/expenses", expenses.Create(svc))
	})

	return r
}

func post(t *testing.T, r http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/expenses", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

const valid = `{"issued_at": "2026-11-25T18:30:52Z", "total": 45000, "merchant": "NIS",
	"items": [{"name": "Karelia Slims", "quantity_milli": 1000, "total": 45500},
	          {"name": "Popust", "quantity_milli": 1000, "total": -500}]}`

func TestCreate(t *testing.T) {
	cases := []struct {
		name      string
		principal auth.Principal
		svcErr    error
		body      string
		status    int
	}{
		{"created", user, nil, valid, http.StatusCreated},
		{"invalid body", user, nil, `{"total": -1, "issued_at": "25.11.2026."}`, http.StatusUnprocessableEntity},
		{"invalid id", user, nil, `{"id": "nope", "total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "items": [{"name": "x", "quantity_milli": 1000, "total": 100}]}`, http.StatusUnprocessableEntity},
		{"items do not add up", user, nil, `{"total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "items": [{"name": "x", "quantity_milli": 1000, "total": 99}]}`, http.StatusUnprocessableEntity},
		{"euro", user, nil, `{"total": 1250, "currency": "eur", "issued_at": "2026-11-25T10:00:00Z", "merchant": "Café", "items": [{"name": "Kafa", "quantity_milli": 1000, "total": 1250}]}`, http.StatusCreated},
		{"invalid currency", user, nil, `{"total": 100, "currency": "DINAR", "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "items": [{"name": "x", "quantity_milli": 1000, "total": 100}]}`, http.StatusUnprocessableEntity},
		{"franc", user, nil, `{"total": 1250, "currency": "CHF", "issued_at": "2026-11-25T10:00:00Z", "merchant": "Café", "items": [{"name": "Kafa", "quantity_milli": 1000, "total": 1250}]}`, http.StatusCreated},
		{"unsupported currency", user, nil, `{"total": 100, "currency": "JPY", "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "items": [{"name": "x", "quantity_milli": 1000, "total": 100}]}`, http.StatusUnprocessableEntity},
		{"numeric currency", user, nil, `{"total": 100, "currency": "941", "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "items": [{"name": "x", "quantity_milli": 1000, "total": 100}]}`, http.StatusUnprocessableEntity},
		// A lost receipt: its total, maybe in a group, without items.
		{"no items", user, nil, `{"total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "items": []}`, http.StatusCreated},
		{"no items in a group", user, nil, `{"total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "category_group_id": "01a2524e-aa6f-7eb0-8a82-1720d2d6c6fd"}`, http.StatusCreated},
		{"group with items", user, nil, `{"total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "category_group_id": "01a2524e-aa6f-7eb0-8a82-1720d2d6c6fd", "items": [{"name": "x", "quantity_milli": 1000, "total": 100}]}`, http.StatusUnprocessableEntity},
		{"invalid group", user, nil, `{"total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "category_group_id": "nope"}`, http.StatusUnprocessableEntity},
		{"unknown group", user, expensessvc.ErrGroupNotOwned, `{"total": 100, "issued_at": "2026-11-25T10:00:00Z", "merchant": "x", "category_group_id": "01a2524e-aa6f-7eb0-8a82-1720d2d6c6fd"}`, http.StatusUnprocessableEntity},
		{"anonymous", nil, nil, valid, http.StatusUnauthorized},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &fakeCreator{err: c.svcErr}
			rec := post(t, router(svc, c.principal), c.body)

			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}
		})
	}
}

func TestCreateResponse(t *testing.T) {
	svc := &fakeCreator{}
	rec := post(t, router(svc, user), valid)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	if svc.gotUser != user.ID {
		t.Fatalf("service got owner %v, want %v", svc.gotUser, user.ID)
	}

	var body struct {
		Data struct {
			ID       string `json:"id"`
			Total    int64  `json:"total"`
			Currency string `json:"currency"`
			IssuedAt string `json:"issued_at"`
			Merchant string `json:"merchant"`
			Items    []struct {
				Name          string `json:"name"`
				QuantityMilli int64  `json:"quantity_milli"`
				Total         int64  `json:"total"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	d := body.Data
	if d.ID == "" || d.Total != 45000 || d.Currency != "RSD" || d.IssuedAt != "2026-11-25T18:30:52Z" || d.Merchant != "NIS" ||
		len(d.Items) != 2 || d.Items[0].Name != "Karelia Slims" || d.Items[0].QuantityMilli != 1000 || d.Items[1].Total != -500 {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}

	if loc := rec.Header().Get("Location"); loc != "/api/v1/expenses/"+d.ID {
		t.Fatalf("Location %q", loc)
	}
}

func TestCreateCurrencyUppercased(t *testing.T) {
	svc := &currencyCapture{}
	body := `{"total": 1250, "currency": "eur", "issued_at": "2026-11-25T10:00:00Z", "merchant": "Café",
		"items": [{"name": "Kafa", "quantity_milli": 1000, "total": 1250}]}`
	if rec := post(t, router(svc, user), body); rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	if svc.currency != "EUR" {
		t.Fatalf("service got currency %q, want EUR", svc.currency)
	}
}

type currencyCapture struct{ currency string }

func (c *currencyCapture) Create(_ context.Context, _ models.Scope, e models.Expense) (models.Expense, error) {
	c.currency = e.Currency
	return e, nil
}
