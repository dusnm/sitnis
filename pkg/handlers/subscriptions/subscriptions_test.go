package subscriptions_test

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

	"sitnis/pkg/handlers/subscriptions"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/subscriptions"
	"sitnis/pkg/storage"
)

var user = identity.User{ID: models.NewID(), HouseholdID: models.NewID()}

// fake answers from one stored subscription; err fails every call.
type fake struct {
	err       error
	stored    models.Subscription
	gotCreate models.Subscription
	gotChange svc.Change
	gotNext   time.Time
	gotOwner  pgtype.UUID
}

func (f *fake) List(_ context.Context, _ models.Scope, owner pgtype.UUID) ([]models.Subscription, error) {
	f.gotOwner = owner
	return []models.Subscription{f.stored}, f.err
}

func (f *fake) Get(context.Context, models.Scope, pgtype.UUID) (models.Subscription, error) {
	return f.stored, f.err
}

func (f *fake) Create(_ context.Context, _ models.Scope, s models.Subscription) (models.Subscription, error) {
	f.gotCreate = s
	return f.stored, f.err
}

func (f *fake) Update(_ context.Context, _ models.Scope, _ pgtype.UUID, c svc.Change) (models.Subscription, error) {
	f.gotChange = c
	return f.stored, f.err
}

func (f *fake) Cancel(context.Context, models.Scope, pgtype.UUID) (models.Subscription, error) {
	return f.stored, f.err
}

func (f *fake) Resume(_ context.Context, _ models.Scope, _ pgtype.UUID, next time.Time) (models.Subscription, error) {
	f.gotNext = next
	return f.stored, f.err
}

func (f *fake) Delete(context.Context, models.Scope, pgtype.UUID) error { return f.err }

func (f *fake) Icon(context.Context, models.Scope, pgtype.UUID) (io.ReadCloser, storage.Info, models.Subscription, error) {
	if f.err != nil {
		return nil, storage.Info{}, f.stored, f.err
	}

	return io.NopCloser(strings.NewReader("png")), storage.Info{Size: 3}, f.stored, nil
}

func router(s subscriptions.Service, p auth.Principal) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/subscriptions", subscriptions.List(s))
		api.Post("/subscriptions", subscriptions.Create(s))
		api.Get("/subscriptions/{id}", subscriptions.Get(s))
		api.Patch("/subscriptions/{id}", subscriptions.Update(s))
		api.Delete("/subscriptions/{id}", subscriptions.Delete(s))
		api.Post("/subscriptions/{id}/cancel", subscriptions.Cancel(s))
		api.Post("/subscriptions/{id}/resume", subscriptions.Resume(s))
		api.Get("/subscriptions/{id}/icon", subscriptions.Icon(s))
	})

	return r
}

func do(r http.Handler, method, target, body string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func stored() models.Subscription {
	day := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)

	return models.Subscription{ID: models.NewID(), OwnerID: user.ID, Name: "Netflix", Amount: 119900, Currency: "RSD",
		Period: "monthly", AnchorOn: day, NextDueOn: day, Website: "https://netflix.com", IconStatus: models.IconReady,
		IconFetchedAt: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC), CreatedAt: time.Now()}
}

func TestStatuses(t *testing.T) {
	id := models.NewID().String()
	base := "/api/v1/subscriptions"
	create := `{"name": "Netflix", "amount": 119900, "period": "monthly", "next_due_on": "2027-01-15", "website": "netflix.com"}`

	for _, c := range []struct {
		name, method, target, body string
		err                        error
		anonymous                  bool
		want                       int
		code                       string
	}{
		{"list", http.MethodGet, base, "", nil, false, http.StatusOK, ""},
		{"list bad owner", http.MethodGet, base + "?owner_id=x", "", nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"list anonymous", http.MethodGet, base, "", nil, true, http.StatusUnauthorized, ""},
		{"create", http.MethodPost, base, create, nil, false, http.StatusCreated, ""},
		{"create no name", http.MethodPost, base, strings.Replace(create, `"Netflix"`, `" "`, 1), nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create bad period", http.MethodPost, base, strings.Replace(create, `"monthly"`, `"months"`, 1), nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create bad currency", http.MethodPost, base, strings.Replace(create, `"name"`, `"currency": "JPY", "name"`, 1), nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create bad website", http.MethodPost, base, strings.Replace(create, `netflix.com`, `ftp://x`, 1), nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create past", http.MethodPost, base, create, svc.ErrPastDate, false, http.StatusUnprocessableEntity, "past_date"},
		{"create foreign owner", http.MethodPost, base, create, svc.ErrOwnerNotMember, false, http.StatusUnprocessableEntity, "owner_not_member"},
		{"get", http.MethodGet, base + "/" + id, "", nil, false, http.StatusOK, ""},
		{"get malformed", http.MethodGet, base + "/x", "", nil, false, http.StatusNotFound, ""},
		{"get unknown", http.MethodGet, base + "/" + id, "", svc.ErrNotFound, false, http.StatusNotFound, "subscription_not_found"},
		{"update", http.MethodPatch, base + "/" + id, `{"amount": 129900}`, nil, false, http.StatusOK, ""},
		{"update months alone", http.MethodPatch, base + "/" + id, `{"months": 3}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"update cancelled", http.MethodPatch, base + "/" + id, `{"amount": 1}`, svc.ErrCancelled, false, http.StatusConflict, "subscription_cancelled"},
		{"cancel", http.MethodPost, base + "/" + id + "/cancel", "", nil, false, http.StatusOK, ""},
		{"cancel twice", http.MethodPost, base + "/" + id + "/cancel", "", svc.ErrCancelled, false, http.StatusConflict, "subscription_cancelled"},
		{"resume", http.MethodPost, base + "/" + id + "/resume", `{"next_due_on": "2027-02-01"}`, nil, false, http.StatusOK, ""},
		{"resume no date", http.MethodPost, base + "/" + id + "/resume", `{}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"resume active", http.MethodPost, base + "/" + id + "/resume", `{"next_due_on": "2027-02-01"}`, svc.ErrNotCancelled, false, http.StatusConflict, "subscription_active"},
		{"delete", http.MethodDelete, base + "/" + id, "", nil, false, http.StatusNoContent, ""},
		{"icon", http.MethodGet, base + "/" + id + "/icon", "", nil, false, http.StatusOK, ""},
		{"no icon", http.MethodGet, base + "/" + id + "/icon", "", svc.ErrNoIcon, false, http.StatusNotFound, "no_icon"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var p auth.Principal = user
			if c.anonymous {
				p = nil
			}

			rec := do(router(&fake{err: c.err, stored: stored()}, p), c.method, c.target, c.body)
			if rec.Code != c.want {
				t.Fatalf("%d, want %d: %s", rec.Code, c.want, rec.Body.String())
			}

			if c.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+c.code+`"`) {
				t.Errorf("no code %s: %s", c.code, rec.Body.String())
			}
		})
	}
}

func TestBodies(t *testing.T) {
	f := &fake{stored: stored()}
	r := router(f, user)

	rec := do(r, http.MethodPost, "/api/v1/subscriptions",
		`{"name": " Teretana ", "amount": 400000, "currency": "eur", "period": "months", "months": 3, "next_due_on": "2027-01-15", "website": "Gym.example/rs"}`)
	if rec.Code != http.StatusCreated || f.gotCreate.Name != "Teretana" || f.gotCreate.Currency != "EUR" || f.gotCreate.Months != 3 ||
		f.gotCreate.Website != "https://gym.example/rs" || !f.gotCreate.NextDueOn.Equal(time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("%d %+v", rec.Code, f.gotCreate)
	}

	var out struct {
		Data struct {
			Period        string `json:"period"`
			NextDueOn     string `json:"next_due_on"`
			MonthlyAmount int64  `json:"monthly_amount"`
			IconStatus    string `json:"icon_status"`
			IconVersion   string `json:"icon_version"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Data.NextDueOn != "2027-01-15" ||
		out.Data.MonthlyAmount != 119900 || out.Data.IconStatus != "ready" || out.Data.IconVersion == "" {
		t.Fatalf("%s: %v", rec.Body.String(), err)
	}

	rec = do(r, http.MethodPatch, "/api/v1/subscriptions/"+f.stored.ID.String(), `{"website": "", "period": "yearly"}`)
	if rec.Code != http.StatusOK || f.gotChange.Website == nil || *f.gotChange.Website != "" || *f.gotChange.Period != "yearly" ||
		f.gotChange.Amount != nil {
		t.Fatalf("%d %+v", rec.Code, f.gotChange)
	}

	// The icon: an ETag, kept for good when its version is asked for.
	icon := "/api/v1/subscriptions/" + f.stored.ID.String() + "/icon"
	rec = do(r, http.MethodGet, icon+"?v="+out.Data.IconVersion, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "png" ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("icon %d %v", rec.Code, rec.Header())
	}

	if rec = do(r, http.MethodGet, icon, "", "If-None-Match", `"`+out.Data.IconVersion+`"`); rec.Code != http.StatusNotModified {
		t.Fatalf("revalidated: %d", rec.Code)
	}

	if rec = do(r, http.MethodGet, "/api/v1/subscriptions?owner_id="+user.ID.String(), ""); rec.Code != http.StatusOK || f.gotOwner != user.ID {
		t.Fatalf("list by owner: %d", rec.Code)
	}
}
