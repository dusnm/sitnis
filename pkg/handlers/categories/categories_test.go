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
	err      error
	gotID    pgtype.UUID
	gotName  string
	gotHH    pgtype.UUID
	gotGroup pgtype.UUID
	calls    []string
}

func (f *fakeService) List(_ context.Context, s models.Scope) ([]models.Category, error) {
	f.gotHH = s.HouseholdID
	return []models.Category{{ID: models.NewID(), Name: "Hrana", Code: 1, Items: 3}, {ID: models.NewID(), Name: "Ljubimci"}}, f.err
}

func (f *fakeService) Create(_ context.Context, s models.Scope, name string, groupID pgtype.UUID) (models.Category, error) {
	f.gotHH, f.gotName, f.gotGroup = s.HouseholdID, name, groupID
	return models.Category{ID: models.NewID(), HouseholdID: s.HouseholdID, Name: name}, f.err
}

func (f *fakeService) Rename(_ context.Context, s models.Scope, id pgtype.UUID, name string) error {
	f.gotHH, f.gotID, f.gotName = s.HouseholdID, id, name
	f.calls = append(f.calls, "rename")
	return f.err
}

func (f *fakeService) Move(_ context.Context, s models.Scope, id, groupID pgtype.UUID) error {
	f.gotHH, f.gotID, f.gotGroup = s.HouseholdID, id, groupID
	f.calls = append(f.calls, "move")
	return f.err
}

func (f *fakeService) Groups(_ context.Context, s models.Scope) ([]models.CategoryGroup, error) {
	f.gotHH = s.HouseholdID
	return []models.CategoryGroup{{ID: models.NewID(), Name: "Namirnice", Code: 1}, {ID: models.NewID(), Name: "Auto"}}, f.err
}

func (f *fakeService) CreateGroup(_ context.Context, s models.Scope, name string) (models.CategoryGroup, error) {
	f.gotHH, f.gotName = s.HouseholdID, name
	return models.CategoryGroup{ID: models.NewID(), HouseholdID: s.HouseholdID, Name: name}, f.err
}

func (f *fakeService) RenameGroup(_ context.Context, s models.Scope, id pgtype.UUID, name string) error {
	f.gotHH, f.gotID, f.gotName = s.HouseholdID, id, name
	return f.err
}

func (f *fakeService) DeleteGroup(_ context.Context, s models.Scope, id pgtype.UUID) error {
	f.gotHH, f.gotID = s.HouseholdID, id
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
		api.Put("/categories/{id}", categories.Update(s))
		api.Delete("/categories/{id}", categories.Delete(s))
		api.Get("/category-groups", categories.Groups(s))
		api.Post("/category-groups", categories.CreateGroup(s))
		api.Put("/category-groups/{id}", categories.RenameGroup(s))
		api.Delete("/category-groups/{id}", categories.DeleteGroup(s))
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
	gid := "/api/v1/category-groups/" + models.NewID().String()
	group := `"group_id": "` + models.NewID().String() + `"`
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
		{"create in a group", http.MethodPost, "/api/v1/categories", `{"name": "Ljubimci", ` + group + `}`, nil, false, http.StatusCreated, ""},
		{"create bad group id", http.MethodPost, "/api/v1/categories", `{"name": "Ljubimci", "group_id": "nope"}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create unknown group", http.MethodPost, "/api/v1/categories", `{"name": "Ljubimci", ` + group + `}`, repo.ErrGroupNotFound, false, http.StatusUnprocessableEntity, "group_not_found"},
		{"move", http.MethodPut, id, `{` + group + `}`, nil, false, http.StatusNoContent, ""},
		{"update empty", http.MethodPut, id, `{}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"update blank name", http.MethodPut, id, `{"name": "  "}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"move unknown group", http.MethodPut, id, `{` + group + `}`, repo.ErrGroupNotFound, false, http.StatusUnprocessableEntity, "group_not_found"},
		{"groups", http.MethodGet, "/api/v1/category-groups", "", nil, false, http.StatusOK, ""},
		{"groups anonymous", http.MethodGet, "/api/v1/category-groups", "", nil, true, http.StatusUnauthorized, ""},
		{"create group", http.MethodPost, "/api/v1/category-groups", `{"name": "Auto"}`, nil, false, http.StatusCreated, ""},
		{"create group blank", http.MethodPost, "/api/v1/category-groups", `{"name": " "}`, nil, false, http.StatusUnprocessableEntity, "validation_error"},
		{"create group taken", http.MethodPost, "/api/v1/category-groups", `{"name": "Prevoz"}`, repo.ErrGroupNameTaken, false, http.StatusConflict, "group_exists"},
		{"rename group", http.MethodPut, gid, `{"name": "Auto"}`, nil, false, http.StatusNoContent, ""},
		{"rename group unknown", http.MethodPut, gid, `{"name": "Auto"}`, repositories.ErrNotFound, false, http.StatusNotFound, ""},
		{"rename group malformed id", http.MethodPut, "/api/v1/category-groups/nope", `{"name": "Auto"}`, nil, false, http.StatusNotFound, ""},
		{"delete group", http.MethodDelete, gid, "", nil, false, http.StatusNoContent, ""},
		{"delete Ostalo", http.MethodDelete, gid, "", repo.ErrGroupDefault, false, http.StatusConflict, "group_default"},
		{"invalid group name from service", http.MethodPost, "/api/v1/category-groups", `{"name": "x"}`, svc.ErrInvalidGroupName, false, http.StatusUnprocessableEntity, "invalid_group_name"},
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

func TestUpdateMovesAndRenames(t *testing.T) {
	s := &fakeService{}
	id, group := models.NewID(), models.NewID()
	body := `{"name": "Mačke", "group_id": "` + group.String() + `"}`
	if rec := do(router(s, user), http.MethodPut, "/api/v1/categories/"+id.String(), body); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	if s.gotID != id || s.gotGroup != group || s.gotName != "Mačke" || strings.Join(s.calls, ",") != "move,rename" {
		t.Fatalf("got %+v", s)
	}

	s = &fakeService{}
	do(router(s, user), http.MethodPut, "/api/v1/categories/"+id.String(), `{"group_id": "`+group.String()+`"}`)
	if strings.Join(s.calls, ",") != "move" {
		t.Fatalf("move only: %v", s.calls)
	}

	rec := do(router(s, user), http.MethodGet, "/api/v1/category-groups", "")
	if !strings.Contains(rec.Body.String(), `"name":"Namirnice","code":1`) || strings.Contains(rec.Body.String(), `"name":"Auto","code"`) {
		t.Fatalf("groups: %s", rec.Body.String())
	}
}
