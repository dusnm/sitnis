package categories_test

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

	"sitnis/pkg/handlers/categories"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/categories"
	svc "sitnis/pkg/services/categories"
)

var user = identity.User{ID: models.NewID(), HouseholdID: models.NewID()}

// fakeService records what it was asked; err fails every call.
type fakeService struct {
	err     error
	gotID   pgtype.UUID
	gotName string
	gotHH   pgtype.UUID
}

func (f *fakeService) List(_ context.Context, s models.Scope) ([]models.Category, error) {
	f.gotHH = s.HouseholdID
	return []models.Category{{ID: models.NewID(), Name: "Hrana", Code: 1, Items: 3}, {ID: models.NewID(), Name: "Ljubimci"}}, f.err
}

func (f *fakeService) Create(_ context.Context, s models.Scope, name string) (models.Category, error) {
	f.gotHH, f.gotName = s.HouseholdID, name
	return models.Category{ID: models.NewID(), HouseholdID: s.HouseholdID, Name: name}, f.err
}

func (f *fakeService) Rename(_ context.Context, s models.Scope, id pgtype.UUID, name string) error {
	f.gotHH, f.gotID, f.gotName = s.HouseholdID, id, name
	return f.err
}

func (f *fakeService) Delete(_ context.Context, s models.Scope, id pgtype.UUID) error {
	f.gotHH, f.gotID = s.HouseholdID, id
	return f.err
}

func router(s categories.Service, p auth.Principal) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/categories", categories.List(s))
		api.Post("/categories", categories.Create(s))
		api.Put("/categories/{id}", categories.Rename(s))
		api.Delete("/categories/{id}", categories.Delete(s))
	})

	return r
}

func do(r http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

func TestStatuses(t *testing.T) {
	id := "/api/v1/categories/" + models.NewID().String()
	for _, c := range []struct {
		name, method, target, body string
		svcErr                     error
		anonymous                  bool
		status                     int
		code                       string
	}{
		{"list", http.MethodGet, "/api/v1/categories", "", nil, false, http.StatusOK, ""},
		{"list anonymous", http.MethodGet, "/api/v1/categories", "", nil, true, http.StatusUnauthorized, ""},
		{"create", http.MethodPost, "/api/v1/categories", `{"name": "Ljubimci"}`, nil, false, http.StatusCreated, ""},
		{"create anonymous", http.MethodPost, "/api/v1/categories", `{"name": "Ljubimci"}`, nil, true, http.StatusUnauthorized, ""},
		{"create blank", http.MethodPost, "/api/v1/categories", `{"name": "  "}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create too long", http.MethodPost, "/api/v1/categories", `{"name": "` + strings.Repeat("ž", 61) + `"}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create taken", http.MethodPost, "/api/v1/categories", `{"name": "Hrana"}`, repo.ErrNameTaken, false, http.StatusConflict, "category_exists"},
		{"rename", http.MethodPut, id, `{"name": "Mlečno"}`, nil, false, http.StatusNoContent, ""},
		{"rename taken", http.MethodPut, id, `{"name": "Hrana"}`, repo.ErrNameTaken, false, http.StatusConflict, "category_exists"},
		{"rename unknown", http.MethodPut, id, `{"name": "Hrana"}`, repositories.ErrNotFound, false, http.StatusNotFound, ""},
		{"rename malformed id", http.MethodPut, "/api/v1/categories/nope", `{"name": "Hrana"}`, nil, false, http.StatusNotFound, ""},
		{"delete", http.MethodDelete, id, "", nil, false, http.StatusNoContent, ""},
		{"delete default", http.MethodDelete, id, "", repo.ErrDefault, false, http.StatusConflict, "category_default"},
		{"delete unknown", http.MethodDelete, id, "", repositories.ErrNotFound, false, http.StatusNotFound, ""},
		{"create invalid name from service", http.MethodPost, "/api/v1/categories", `{"name": "x"}`, svc.ErrInvalidName, false, http.StatusUnprocessableEntity, "invalid_category_name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var p auth.Principal = user
			if c.anonymous {
				p = nil
			}

			rec := do(router(&fakeService{err: c.svcErr}, p), c.method, c.target, c.body)
			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}

			if c.code != "" && !strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
				t.Fatalf("body has no code %q: %s", c.code, rec.Body.String())
			}
		})
	}
}

func TestPassesScopeAndBody(t *testing.T) {
	s := &fakeService{}
	id := models.NewID()
	if rec := do(router(s, user), http.MethodPut, "/api/v1/categories/"+id.String(), `{"name": "Mlečno"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	if s.gotHH != user.HouseholdID || s.gotID != id || s.gotName != "Mlečno" {
		t.Fatalf("got %+v", s)
	}

	rec := do(router(s, user), http.MethodGet, "/api/v1/categories", "")
	var body struct {
		Data []struct {
			Name  string `json:"name"`
			Code  int    `json:"code"`
			Items int    `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 2 || body.Data[0].Items != 3 || body.Data[0].Code != 1 || body.Data[1].Code != 0 {
		t.Fatalf("list %+v", body.Data)
	}
}
