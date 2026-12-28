package expenses_test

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

	dtoexpenses "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/expenses"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/expenses"
)

// fakeService answers from one stored expense; err fails every call.
type fakeService struct {
	fakeCreator
	err         error
	stored      models.Expense
	gotFilter   models.ExpenseFilter
	gotUpdate   models.Expense
	gotCategory pgtype.UUID
	gotGroup    pgtype.UUID
	gotOwner    pgtype.UUID

	gotItemFilter       models.ItemFilter
	gotLimit, gotOffset int
	gotPlan             models.Plan
	outsideLines        []models.OutsideLine
	gotOwnerFilter      pgtype.UUID
	gotSearch           models.SearchQuery
}

func (f *fakeService) SetBookmark(_ context.Context, _ models.Scope, _ pgtype.UUID) (models.Bookmark, error) {
	if f.err != nil {
		return models.Bookmark{}, f.err
	}

	return models.Bookmark{CreatedAt: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}, nil
}

func (f *fakeService) DeleteBookmark(context.Context, models.Scope, pgtype.UUID) error {
	return f.err
}

func (f *fakeService) Search(_ context.Context, _ models.Scope, q models.SearchQuery) (models.SearchResults, error) {
	f.gotSearch = q
	if f.err != nil {
		return models.SearchResults{}, f.err
	}

	return models.SearchResults{
		Merchants:  []models.SearchName{{Name: "MAXI DOO", Count: 3, LastAt: time.Date(2026, 11, 25, 18, 30, 0, 0, time.UTC)}},
		Items:      []models.SearchName{},
		Categories: []models.SearchCategory{{ID: f.stored.ID, Name: "Čokolade", GroupID: f.stored.ID, GroupName: "Namirnice"}},
		Groups:     []models.SearchGroup{},
	}, nil
}

func (f *fakeService) SetGroup(_ context.Context, _ models.Scope, _, groupID pgtype.UUID) error {
	f.gotGroup = groupID
	return f.err
}

func (f *fakeService) SetOwner(_ context.Context, _ models.Scope, _, ownerID pgtype.UUID) error {
	f.gotOwner = ownerID
	return f.err
}

func (f *fakeService) SetSplit(_ context.Context, _ models.Scope, _ pgtype.UUID, mode string, parts []models.SplitPart, _ []models.ItemSplit) (models.Expense, error) {
	if f.err != nil {
		return models.Expense{}, f.err
	}

	e := f.stored
	e.Split = &models.Split{Mode: mode, Parts: parts}

	return e, nil
}

func (f *fakeService) DeleteSplit(context.Context, models.Scope, pgtype.UUID) error {
	return f.err
}

func (f *fakeService) SetOutside(_ context.Context, _ models.Scope, _ pgtype.UUID, amount models.Amount, lines []models.OutsideLine) (models.Expense, error) {
	if f.err != nil {
		return models.Expense{}, f.err
	}

	f.outsideLines = lines
	e := f.stored
	e.Outside = amount

	return e, nil
}

func (f *fakeService) ClearOutside(context.Context, models.Scope, pgtype.UUID) (models.Expense, error) {
	return f.stored, f.err
}

func (f *fakeService) Get(_ context.Context, _ models.Scope, id pgtype.UUID) (models.Expense, error) {
	if f.err != nil {
		return models.Expense{}, f.err
	}

	if id != f.stored.ID {
		return models.Expense{}, svc.ErrNotFound
	}

	return f.stored, nil
}

func (f *fakeService) List(_ context.Context, _ models.Scope, filter models.ExpenseFilter) ([]models.Expense, models.Totals, error) {
	f.gotFilter = filter
	return []models.Expense{f.stored}, testTotals(41), f.err
}

func (f *fakeService) Update(_ context.Context, _ models.Scope, e models.Expense) (models.Expense, error) {
	f.gotUpdate = e
	return e, f.err
}

func (f *fakeService) SetItemCategory(_ context.Context, _ models.Scope, _, categoryID pgtype.UUID) error {
	f.gotCategory = categoryID
	return f.err
}

func (f *fakeService) Delete(context.Context, models.Scope, pgtype.UUID) error { return f.err }

func (f *fakeService) ListItems(_ context.Context, _ models.Scope, filter models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error) {
	f.gotItemFilter, f.gotLimit, f.gotOffset = filter, limit, offset
	if f.err != nil {
		return nil, models.Totals{}, f.err
	}

	return []models.ListedItem{listedItem(f.stored)}, testTotals(120), nil
}

// testTotals is count rows: all but one in RSD, with matched items, and
// one in EUR.
func testTotals(count int) models.Totals {
	m := models.Amount(5000)
	return models.Totals{Count: count, Sums: []models.CurrencySum{
		{Currency: "RSD", Count: count - 1, Total: 1234500, Matched: &m},
		{Currency: "EUR", Count: 1, Total: 1999},
	}}
}

func (f *fakeService) GetItem(_ context.Context, _ models.Scope, id pgtype.UUID) (models.ListedItem, error) {
	if f.err != nil {
		return models.ListedItem{}, f.err
	}

	if id != f.stored.Items[0].ID {
		return models.ListedItem{}, svc.ErrNotFound
	}

	return listedItem(f.stored), nil
}

func (f *fakeService) PriceHistory(ctx context.Context, s models.Scope, id pgtype.UUID) (models.PriceHistory, error) {
	it, err := f.GetItem(ctx, s, id)
	if err != nil {
		return models.PriceHistory{}, err
	}

	prev := models.Amount(18999)

	return models.PriceHistory{Item: it, Purchases: []models.Purchase{
		{ItemID: it.ID, ExpenseID: it.ExpenseID, IssuedAt: it.IssuedAt, Currency: "RSD", Quantity: 2000, Total: 39998, UnitPrice: 19999, Previous: &prev},
	}}, nil
}

func listedItem(e models.Expense) models.ListedItem {
	it := e.Items[0]
	it.ExpenseID = e.ID

	return models.ListedItem{Item: it, IssuedAt: e.IssuedAt, Currency: e.Currency, InvoiceNumber: "AB-CD-1",
		Merchant: models.Merchant{Name: "NIS A.D. NOVI SAD", TaxID: "104052135", Location: "1001-Pumpa"}}
}

func manageRouter(s expenses.Service, p auth.Principal) *sienna.Router {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}

		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/expenses", expenses.List(s))
		api.Get("/expenses/{id}", expenses.Get(s))
		api.Put("/expenses/{id}", expenses.Update(s))
		api.Delete("/expenses/{id}", expenses.Delete(s))
		api.Get("/items", expenses.ListItems(s))
		api.Get("/items/{id}", expenses.GetItem(s))
		api.Get("/items/{id}/prices", expenses.ItemPrices(s))
		api.Get("/search", expenses.Search(s))
		api.Put("/items/{id}/category", expenses.SetItemCategory(s))
		api.Put("/expenses/{id}/group", expenses.SetGroup(s))
		api.Put("/expenses/{id}/owner", expenses.SetOwner(s))
		api.Put("/expenses/{id}/split", expenses.SetSplit(s))
		api.Delete("/expenses/{id}/split", expenses.DeleteSplit(s))
		api.Put("/expenses/{id}/outside", expenses.SetOutside(s))
		api.Delete("/expenses/{id}/outside", expenses.DeleteOutside(s))
		api.Put("/expenses/{id}/bookmark", expenses.SetBookmark(s))
		api.Delete("/expenses/{id}/bookmark", expenses.DeleteBookmark(s))
		api.Put("/expenses/{id}/plan", expenses.SetPlan(s))
		api.Delete("/expenses/{id}/plan", expenses.DeletePlan(s))
		api.Patch("/expenses/{id}/plan/installments/{n}", expenses.SetInstallment(s))
		api.Get("/obligations", expenses.Obligations(s, fakeSubscriptions{}))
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

func storedExpense() models.Expense {
	return models.Expense{ID: models.NewID(), IssuedAt: time.Date(2026, 11, 25, 18, 30, 52, 0, time.UTC), Total: 45000,
		Currency: "RSD", Merchant: "NIS", Items: []models.Item{{ID: models.NewID(), Name: "Gorivo", Quantity: 1000, Total: 45000,
			CategoryID: models.NewID(), CategoryName: "Gorivo i održavanje vozila", CategorySource: models.CategoryByShop}}}
}

func TestManageStatuses(t *testing.T) {
	e := storedExpense()
	id, item := e.ID.String(), e.Items[0].ID.String()
	update := `{"issued_at": "2026-11-25T18:30:52Z", "total": 45000, "merchant": "NIS",
		"items": [{"id": "` + item + `", "name": "Gorivo", "quantity_milli": 1000, "total": 45000}]}`

	for _, c := range []struct {
		name, method, target, body string
		svcErr                     error
		anonymous                  bool
		status                     int
	}{
		{"list", http.MethodGet, "/api/v1/expenses", "", nil, false, http.StatusOK},
		{"list anonymous", http.MethodGet, "/api/v1/expenses", "", nil, true, http.StatusUnauthorized},
		{"list bad from", http.MethodGet, "/api/v1/expenses?from=yesterday", "", nil, false, http.StatusUnprocessableEntity},
		{"list limit too high", http.MethodGet, "/api/v1/expenses?limit=501", "", nil, false, http.StatusBadRequest},
		{"list to before from", http.MethodGet, "/api/v1/expenses?from=2026-11-26T00:00:00Z&to=2026-11-25T00:00:00Z", "", nil, false, http.StatusUnprocessableEntity},
		{"list bad sort", http.MethodGet, "/api/v1/expenses?sort=cheapest", "", nil, false, http.StatusUnprocessableEntity},
		{"list bad category", http.MethodGet, "/api/v1/expenses?category_id=food", "", nil, false, http.StatusUnprocessableEntity},
		{"list min above max", http.MethodGet, "/api/v1/expenses?min_total=500&max_total=100", "", nil, false, http.StatusUnprocessableEntity},
		{"list item-only filter", http.MethodGet, "/api/v1/expenses?currency=EUR", "", nil, false, http.StatusUnprocessableEntity},
		{"get", http.MethodGet, "/api/v1/expenses/" + id, "", nil, false, http.StatusOK},
		{"get unknown", http.MethodGet, "/api/v1/expenses/" + models.NewID().String(), "", nil, false, http.StatusNotFound},
		{"get malformed id", http.MethodGet, "/api/v1/expenses/nope", "", nil, false, http.StatusNotFound},
		{"update", http.MethodPut, "/api/v1/expenses/" + id, update, nil, false, http.StatusOK},
		{"update receipt", http.MethodPut, "/api/v1/expenses/" + id, update, svc.ErrReceiptReadOnly, false, http.StatusConflict},
		{"update invalid", http.MethodPut, "/api/v1/expenses/" + id, `{"total": 1}`, nil, false, http.StatusUnprocessableEntity},
		{"update unknown category", http.MethodPut, "/api/v1/expenses/" + id, update, svc.ErrCategoryNotOwned, false, http.StatusUnprocessableEntity},
		{"delete", http.MethodDelete, "/api/v1/expenses/" + id, "", nil, false, http.StatusNoContent},
		{"delete unknown", http.MethodDelete, "/api/v1/expenses/" + id, "", svc.ErrNotFound, false, http.StatusNotFound},
		{"categorize", http.MethodPut, "/api/v1/items/" + item + "/category", `{"category_id": "` + models.NewID().String() + `"}`, nil, false, http.StatusNoContent},
		{"clear category", http.MethodPut, "/api/v1/items/" + item + "/category", `{"category_id": null}`, nil, false, http.StatusNoContent},
		{"bad category", http.MethodPut, "/api/v1/items/" + item + "/category", `{"category_id": "food"}`, nil, false, http.StatusUnprocessableEntity},
		{"unknown item", http.MethodPut, "/api/v1/items/" + item + "/category", `{"category_id": ""}`, svc.ErrNotFound, false, http.StatusNotFound},
		{"group", http.MethodPut, "/api/v1/expenses/" + id + "/group", `{"category_group_id": "` + models.NewID().String() + `"}`, nil, false, http.StatusNoContent},
		{"clear group", http.MethodPut, "/api/v1/expenses/" + id + "/group", `{"category_group_id": null}`, nil, false, http.StatusNoContent},
		{"bad group", http.MethodPut, "/api/v1/expenses/" + id + "/group", `{"category_group_id": "food"}`, nil, false, http.StatusUnprocessableEntity},
		{"unknown group", http.MethodPut, "/api/v1/expenses/" + id + "/group", `{"category_group_id": ""}`, svc.ErrGroupNotOwned, false, http.StatusUnprocessableEntity},
		{"group with items", http.MethodPut, "/api/v1/expenses/" + id + "/group", `{"category_group_id": ""}`, svc.ErrHasItems, false, http.StatusConflict},
		{"group anonymous", http.MethodPut, "/api/v1/expenses/" + id + "/group", `{"category_group_id": ""}`, nil, true, http.StatusUnauthorized},
		{"owner", http.MethodPut, "/api/v1/expenses/" + id + "/owner", `{"owner_id": "` + models.NewID().String() + `"}`, nil, false, http.StatusNoContent},
		{"no owner", http.MethodPut, "/api/v1/expenses/" + id + "/owner", `{}`, nil, false, http.StatusUnprocessableEntity},
		{"bad owner", http.MethodPut, "/api/v1/expenses/" + id + "/owner", `{"owner_id": "milica"}`, nil, false, http.StatusUnprocessableEntity},
		{"owner not member", http.MethodPut, "/api/v1/expenses/" + id + "/owner", `{"owner_id": "` + models.NewID().String() + `"}`, svc.ErrOwnerNotMember, false, http.StatusUnprocessableEntity},
		{"owner unknown expense", http.MethodPut, "/api/v1/expenses/" + id + "/owner", `{"owner_id": "` + models.NewID().String() + `"}`, svc.ErrNotFound, false, http.StatusNotFound},
		{"owner anonymous", http.MethodPut, "/api/v1/expenses/" + id + "/owner", `{"owner_id": "` + models.NewID().String() + `"}`, nil, true, http.StatusUnauthorized},
		{"split", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("equal", 1, 1), nil, false, http.StatusOK},
		{"split by percent", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("percent", 6000, 4000), nil, false, http.StatusOK},
		{"split bad mode", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("shares", 1, 1), nil, false, http.StatusUnprocessableEntity},
		{"split one member", http.MethodPut, "/api/v1/expenses/" + id + "/split", `{"mode": "equal", "parts": [{"user_id": "` + models.NewID().String() + `"}]}`, nil, false, http.StatusUnprocessableEntity},
		{"split zero value", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("amounts", 45000, 0), nil, false, http.StatusUnprocessableEntity},
		{"split bad user", http.MethodPut, "/api/v1/expenses/" + id + "/split", `{"mode": "equal", "parts": [{"user_id": "x"}, {"user_id": "y"}]}`, nil, false, http.StatusUnprocessableEntity},
		{"split not member", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("equal", 1, 1), svc.ErrSplitNotMember, false, http.StatusUnprocessableEntity},
		{"split invalid", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("amounts", 1, 1), svc.ErrSplitInvalid, false, http.StatusUnprocessableEntity},
		{"split refund", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("equal", 1, 1), svc.ErrSplitNotAllowed, false, http.StatusUnprocessableEntity},
		{"split unknown expense", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("equal", 1, 1), svc.ErrNotFound, false, http.StatusNotFound},
		{"split by items", http.MethodPut, "/api/v1/expenses/" + id + "/split", itemsBody(`{"item_id": "` + item + `", "user_id": "` + userA + `"}, {"item_id": "` + item2 + `", "pieces": [{"user_id": "` + userA + `", "quantity_milli": 2000}, {"user_id": "` + userB + `", "quantity_milli": 1000}]}`), nil, false, http.StatusOK},
		{"split by items, lines shared", http.MethodPut, "/api/v1/expenses/" + id + "/split", itemsBody(``), nil, false, http.StatusOK},
		{"split by items, member and pieces", http.MethodPut, "/api/v1/expenses/" + id + "/split", itemsBody(`{"item_id": "` + item + `", "user_id": "` + userA + `", "pieces": [{"user_id": "` + userB + `", "quantity_milli": 1000}]}`), nil, false, http.StatusUnprocessableEntity},
		{"split by items, neither", http.MethodPut, "/api/v1/expenses/" + id + "/split", itemsBody(`{"item_id": "` + item + `"}`), nil, false, http.StatusUnprocessableEntity},
		{"split by items, no pieces", http.MethodPut, "/api/v1/expenses/" + id + "/split", itemsBody(`{"item_id": "` + item + `", "pieces": [{"user_id": "` + userA + `", "quantity_milli": 0}]}`), nil, false, http.StatusUnprocessableEntity},
		{"split equal with items", http.MethodPut, "/api/v1/expenses/" + id + "/split", `{"mode": "equal", "parts": [{"user_id": "` + userA + `"}, {"user_id": "` + userB + `"}], "items": [{"item_id": "` + item + `", "user_id": "` + userA + `"}]}`, nil, false, http.StatusUnprocessableEntity},
		{"split anonymous", http.MethodPut, "/api/v1/expenses/" + id + "/split", splitBody("equal", 1, 1), nil, true, http.StatusUnauthorized},
		{"unsplit", http.MethodDelete, "/api/v1/expenses/" + id + "/split", "", nil, false, http.StatusNoContent},
		{"outside items", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"items": [{"item_id": "` + item + `", "quantity_milli": 4000}]}`, nil, false, http.StatusOK},
		{"outside amount", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": 1800000}`, nil, false, http.StatusOK},
		{"outside both", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": 1, "items": [{"item_id": "` + item + `", "quantity_milli": 1}]}`, nil, false, http.StatusUnprocessableEntity},
		{"outside negative", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": -1}`, nil, false, http.StatusUnprocessableEntity},
		{"outside bad item", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"items": [{"item_id": "x", "quantity_milli": 1}]}`, nil, false, http.StatusUnprocessableEntity},
		{"outside invalid", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": 1}`, svc.ErrOutsideInvalid, false, http.StatusUnprocessableEntity},
		{"outside planned", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": 1}`, svc.ErrOutsideNotAllowed, false, http.StatusConflict},
		{"outside unknown", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": 1}`, svc.ErrNotFound, false, http.StatusNotFound},
		{"outside anonymous", http.MethodPut, "/api/v1/expenses/" + id + "/outside", `{"amount": 1}`, nil, true, http.StatusUnauthorized},
		{"outside cleared", http.MethodDelete, "/api/v1/expenses/" + id + "/outside", "", nil, false, http.StatusOK},
		{"unsplit unknown expense", http.MethodDelete, "/api/v1/expenses/" + id + "/split", "", svc.ErrNotFound, false, http.StatusNotFound},
		{"update bad owner", http.MethodPut, "/api/v1/expenses/" + id, strings.Replace(update, `"total"`, `"owner_id": "x", "total"`, 1), nil, false, http.StatusUnprocessableEntity},
		{"update owner not member", http.MethodPut, "/api/v1/expenses/" + id, update, svc.ErrOwnerNotMember, false, http.StatusUnprocessableEntity},
		{"bookmark", http.MethodPut, "/api/v1/expenses/" + id + "/bookmark", ``, nil, false, http.StatusOK},
		{"bookmark unknown expense", http.MethodPut, "/api/v1/expenses/" + id + "/bookmark", `{}`, svc.ErrNotFound, false, http.StatusNotFound},
		{"bookmark anonymous", http.MethodPut, "/api/v1/expenses/" + id + "/bookmark", `{}`, nil, true, http.StatusUnauthorized},
		{"unbookmark", http.MethodDelete, "/api/v1/expenses/" + id + "/bookmark", "", nil, false, http.StatusNoContent},
		{"unbookmark unknown expense", http.MethodDelete, "/api/v1/expenses/" + id + "/bookmark", "", svc.ErrNotFound, false, http.StatusNotFound},
		{"list bookmarked", http.MethodGet, "/api/v1/expenses?bookmarked=true", "", nil, false, http.StatusOK},
		{"list bad bookmarked", http.MethodGet, "/api/v1/expenses?bookmarked=maybe", "", nil, false, http.StatusUnprocessableEntity},
		{"list by group", http.MethodGet, "/api/v1/expenses?category_group_id=" + id, "", nil, false, http.StatusOK},
		{"list bad group", http.MethodGet, "/api/v1/items?category_group_id=food", "", nil, false, http.StatusUnprocessableEntity},
	} {
		t.Run(c.name, func(t *testing.T) {
			var p auth.Principal = user
			if c.anonymous {
				p = nil
			}

			rec := do(manageRouter(&fakeService{stored: e, err: c.svcErr}, p), c.method, c.target, c.body)
			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}
		})
	}
}

// itemsBody is a split by items between userA and userB with lines.
func itemsBody(lines string) string {
	return `{"mode": "items", "parts": [{"user_id": "` + userA + `"}, {"user_id": "` + userB + `"}], "items": [` + lines + `]}`
}

var (
	userA, userB = models.NewID().String(), models.NewID().String()
	item, item2  = models.NewID().String(), models.NewID().String()
)

// splitBody is a split request between two new members with values a
// and b.
func splitBody(mode string, a, b int64) string {
	return fmt.Sprintf(`{"mode": %q, "parts": [{"user_id": %q, "value": %d}, {"user_id": %q, "value": %d}]}`,
		mode, models.NewID().String(), a, models.NewID().String(), b)
}

func TestListQuery(t *testing.T) {
	s := &fakeService{stored: storedExpense()}
	rec := do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses?from=2026-11-01T00:00:00%2B01:00&limit=10&offset=20", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	if !s.gotFilter.From.Equal(time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC)) || !s.gotFilter.To.IsZero() || s.gotFilter.Limit != 10 || s.gotFilter.Offset != 20 {
		t.Fatalf("filter %+v", s.gotFilter)
	}

	var body struct {
		Data []struct {
			ID    string `json:"id"`
			Items []struct {
				CategoryID     string `json:"category_id"`
				CategoryName   string `json:"category_name"`
				CategorySource string `json:"category_source"`
			} `json:"items"`
		} `json:"data"`
		Meta struct {
			Total, Limit, Offset int
			Sums                 []map[string]any
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Data) != 1 || body.Data[0].ID != s.stored.ID.String() || len(body.Data[0].Items) != 1 ||
		body.Meta.Total != 41 || body.Meta.Limit != 10 || body.Meta.Offset != 20 {
		t.Fatalf("body %s, %v", rec.Body.String(), err)
	}

	if sums := fmt.Sprint(body.Meta.Sums); sums != "[map[count:40 currency:RSD matched_total:5000 total:1.2345e+06] map[count:1 currency:EUR total:1999]]" {
		t.Fatalf("sums %s", sums)
	}

	if it := body.Data[0].Items[0]; it.CategoryID != s.stored.Items[0].CategoryID.String() || it.CategoryName != "Gorivo i održavanje vozila" || it.CategorySource != "shop" {
		t.Fatalf("item category %+v", it)
	}

	// The filters shared with the items list.
	cat := models.NewID()
	rec = do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses?merchant=+Maxi+&q=mleko&category_id="+cat.String()+"&uncategorized=true&min_total=100&max_total=5000&sort=total_desc&owner_id="+user.ID.String(), "")
	f := s.gotFilter
	if rec.Code != http.StatusOK || f.Merchant != "Maxi" || f.Query != "mleko" || len(f.CategoryIDs) != 1 || f.CategoryIDs[0] != cat || !f.Uncategorized ||
		f.MinTotal == nil || *f.MinTotal != 100 || f.MaxTotal == nil || *f.MaxTotal != 5000 || f.Sort != models.ItemsTotalDesc || f.OwnerID != user.ID {
		t.Fatalf("filters %d %+v", rec.Code, f)
	}

	// matched_total on an expense only when the service set Matched.
	if strings.Contains(rec.Body.String(), `"total":45000,"currency":"RSD","matched_total"`) || strings.Contains(rec.Body.String(), `}],"matched_total"`) {
		t.Fatalf("matched_total without Matched: %s", rec.Body.String())
	}

	m := models.Amount(1234)
	s.stored.Matched = &m
	rec = do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses?q=mleko", "")
	if !strings.Contains(rec.Body.String(), `"matched_total":1234`) {
		t.Fatalf("no matched_total: %s", rec.Body.String())
	}

	// No limit: the default.
	do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses", "")
	if s.gotFilter.Limit != 20 || s.gotFilter.Offset != 0 {
		t.Fatalf("default limit %d", s.gotFilter.Limit)
	}
}

func TestUpdatePassesPathID(t *testing.T) {
	s := &fakeService{stored: storedExpense()}
	id := models.NewID()
	body := `{"issued_at": "2026-11-25T18:30:52Z", "total": 100, "currency": "eur", "merchant": "Café",
		"items": [{"name": "Kafa", "quantity_milli": 1000, "total": 100}]}`

	if rec := do(manageRouter(s, user), http.MethodPut, "/api/v1/expenses/"+id.String(), body); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	if s.gotUpdate.ID != id || s.gotUpdate.Currency != "EUR" || len(s.gotUpdate.Items) != 1 || !s.gotUpdate.Items[0].ID.Valid {
		t.Fatalf("service got %+v", s.gotUpdate)
	}
}

func TestItemRoutes(t *testing.T) {
	e := storedExpense()
	item := e.Items[0].ID.String()

	for _, c := range []struct {
		name, target string
		svcErr       error
		anonymous    bool
		status       int
	}{
		{"list", "/api/v1/items", nil, false, http.StatusOK},
		{"list filtered", "/api/v1/items?category_source=shop&min_total=100&sort=total_desc&limit=10&offset=20", nil, false, http.StatusOK},
		{"list anonymous", "/api/v1/items", nil, true, http.StatusUnauthorized},
		{"bad filter", "/api/v1/items?sort=price", nil, false, http.StatusUnprocessableEntity},
		{"bad limit", "/api/v1/items?limit=501", nil, false, http.StatusBadRequest},
		{"get", "/api/v1/items/" + item, nil, false, http.StatusOK},
		{"get unknown", "/api/v1/items/" + models.NewID().String(), nil, false, http.StatusNotFound},
		{"get malformed", "/api/v1/items/nope", nil, false, http.StatusNotFound},
		{"prices", "/api/v1/items/" + item + "/prices", nil, false, http.StatusOK},
		{"prices unknown", "/api/v1/items/" + models.NewID().String() + "/prices", nil, false, http.StatusNotFound},
		{"prices anonymous", "/api/v1/items/" + item + "/prices", nil, true, http.StatusUnauthorized},
	} {
		t.Run(c.name, func(t *testing.T) {
			var p auth.Principal = user
			if c.anonymous {
				p = nil
			}

			if rec := do(manageRouter(&fakeService{stored: e, err: c.svcErr}, p), http.MethodGet, c.target, ""); rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}
		})
	}
}

func TestListItemsResponse(t *testing.T) {
	s := &fakeService{stored: storedExpense()}
	rec := do(manageRouter(s, user), http.MethodGet, "/api/v1/items?category_source=shop&limit=10&offset=20&sort=total_asc", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	if s.gotLimit != 10 || s.gotOffset != 20 || s.gotItemFilter.Sort != models.ItemsTotalAsc || len(s.gotItemFilter.Sources) != 1 {
		t.Fatalf("service got %+v, %d, %d", s.gotItemFilter, s.gotLimit, s.gotOffset)
	}

	var body struct {
		Data []struct {
			ID           string `json:"id"`
			ExpenseID    string `json:"expense_id"`
			CategoryName string `json:"category_name"`
			Currency     string `json:"currency"`
			IssuedAt     string `json:"issued_at"`
			Merchant     struct {
				Name  string `json:"name"`
				TaxID string `json:"tax_id"`
			} `json:"merchant"`
		} `json:"data"`
		Meta struct {
			Total, Limit, Offset int
			Sums                 []map[string]any
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Data) != 1 {
		t.Fatalf("body %s, %v", rec.Body.String(), err)
	}

	d := body.Data[0]
	if d.ExpenseID != s.stored.ID.String() || d.CategoryName != "Gorivo i održavanje vozila" || d.Currency != "RSD" ||
		d.IssuedAt != "2026-11-25T18:30:52Z" || d.Merchant.Name != "NIS A.D. NOVI SAD" || d.Merchant.TaxID != "104052135" {
		t.Fatalf("item %+v", d)
	}

	if body.Meta.Total != 120 || body.Meta.Limit != 10 || body.Meta.Offset != 20 || len(body.Meta.Sums) != 2 || body.Meta.Sums[0]["count"] != 119.0 {
		t.Fatalf("meta %+v", body.Meta)
	}

	link := rec.Header().Get("Link")
	if !strings.Contains(link, `rel="next"`) || !strings.Contains(link, "offset=30") || !strings.Contains(link, "category_source=shop") {
		t.Fatalf("Link %q", link)
	}
}

// A group filter reaches the service; an expense without items is listed
// as one row marked missing_items, without an item ID.
func TestGroupFilterAndMissingItems(t *testing.T) {
	group := models.NewID()
	s := &fakeService{stored: storedExpense()}
	do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses?category_group_id="+group.String()+"&uncategorized=true", "")
	if len(s.gotFilter.GroupIDs) != 1 || s.gotFilter.GroupIDs[0] != group || !s.gotFilter.Uncategorized {
		t.Fatalf("expense filter %+v", s.gotFilter)
	}

	do(manageRouter(s, user), http.MethodGet, "/api/v1/items?category_group_id="+group.String(), "")
	if len(s.gotItemFilter.GroupIDs) != 1 || s.gotItemFilter.GroupIDs[0] != group {
		t.Fatalf("item filter %+v", s.gotItemFilter)
	}

	expense := models.NewID()
	got, _ := json.Marshal(dtoexpenses.FromListedItem(models.ListedItem{
		Item:     models.Item{ID: expense, ExpenseID: expense, Total: 50000},
		IssuedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), Currency: "RSD", Merchant: models.Merchant{Name: "Lidl"},
		Missing: true, GroupID: group, GroupName: "Namirnice",
	}))
	var row map[string]any
	_ = json.Unmarshal(got, &row)
	if row["missing_items"] != true || row["id"] != nil || row["expense_id"] != expense.String() || row["total"] != 50000.0 ||
		row["category_group_id"] != group.String() || row["category_group_name"] != "Namirnice" || row["name"] != "" {
		t.Fatalf("missing items row %s", got)
	}
}

// Search trims what was typed, needs 2 to 100 letters, and answers with
// every list, empty ones included.
func TestSearch(t *testing.T) {
	s := &fakeService{stored: storedExpense()}
	rec := do(manageRouter(s, user), http.MethodGet, "/api/v1/search?q=+%C4%8Dok+", "")
	if rec.Code != http.StatusOK || s.gotSearch.Text != "čok" || s.gotSearch.Price != nil {
		t.Fatalf("status %d, searched %q: %s", rec.Code, s.gotSearch.Text, rec.Body.String())
	}

	var body struct {
		Data map[string][]map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	m, c := body.Data["merchants"], body.Data["categories"]
	if len(m) != 1 || m[0]["name"] != "MAXI DOO" || m[0]["count"] != 3.0 || m[0]["last_at"] != "2026-11-25T18:30:00Z" {
		t.Fatalf("merchants %v", m)
	}

	if len(c) != 1 || c[0]["group_name"] != "Namirnice" || c[0]["id"] != s.stored.ID.String() {
		t.Fatalf("categories %v", c)
	}

	if items, ok := body.Data["items"]; !ok || items == nil || len(items) != 0 {
		t.Fatalf("items %v (%s)", items, rec.Body.String())
	}

	for _, q := range []string{"", "q=", "q=a", "q=+a+", "q=" + strings.Repeat("ž", 101)} {
		s := &fakeService{}
		if rec := do(manageRouter(s, user), http.MethodGet, "/api/v1/search?"+q, ""); rec.Code != http.StatusUnprocessableEntity || s.gotSearch.Text != "" {
			t.Errorf("%q: status %d, searched %q", q, rec.Code, s.gotSearch.Text)
		}
	}

	// An amount, in the currency amounts are shown in.
	s = &fakeService{}
	rec = do(manageRouter(s, user), http.MethodGet, "/api/v1/search?q=maxi+%3E+3.000&currency=eur", "")
	if p := s.gotSearch.Price; rec.Code != http.StatusOK || s.gotSearch.Text != "maxi" || s.gotSearch.Currency != "EUR" ||
		p == nil || p.Min.RatString() != "3000" || !p.MinExclusive || p.Max != nil {
		t.Fatalf("amount: status %d, searched %+v: %s", rec.Code, s.gotSearch, rec.Body.String())
	}

	for _, q := range []string{"q=%3D3000+%3E1000", "q=%3E3000&currency=euro"} {
		if rec := do(manageRouter(&fakeService{}, user), http.MethodGet, "/api/v1/search?"+q, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: status %d", q, rec.Code)
		}
	}

	if rec := do(manageRouter(&fakeService{}, nil), http.MethodGet, "/api/v1/search?q=maxi", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", rec.Code)
	}
}

func TestBookmark(t *testing.T) {
	s := &fakeService{stored: storedExpense()}
	rec := do(manageRouter(s, user), http.MethodPut, "/api/v1/expenses/"+s.stored.ID.String()+"/bookmark", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created_at":"2026-12-25T10:00:00Z"`) {
		t.Fatalf("bookmark %d %s", rec.Code, rec.Body.String())
	}

	// The list passes the filter on, and shows your bookmark.
	do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses?bookmarked=true", "")
	if !s.gotFilter.Bookmarked {
		t.Fatalf("filter %+v", s.gotFilter)
	}

	if rec := do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses", ""); strings.Contains(rec.Body.String(), `"bookmark"`) {
		t.Fatalf("bookmark without one: %s", rec.Body.String())
	}

	s.stored.Bookmark = &models.Bookmark{CreatedAt: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	if rec := do(manageRouter(s, user), http.MethodGet, "/api/v1/expenses/"+s.stored.ID.String(), ""); !strings.Contains(rec.Body.String(), `"bookmark":{"created_at":"2026-12-25T10:00:00Z"}`) {
		t.Fatalf("no bookmark: %s", rec.Body.String())
	}

	do(manageRouter(s, user), http.MethodGet, "/api/v1/items?bookmarked=1", "")
	if !s.gotItemFilter.Bookmarked {
		t.Fatalf("item filter %+v", s.gotItemFilter)
	}
}

func TestItemPricesResponse(t *testing.T) {
	e := storedExpense()
	rec := do(manageRouter(&fakeService{stored: e}, user), http.MethodGet, "/api/v1/items/"+e.Items[0].ID.String()+"/prices", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data struct {
			Item struct {
				ID string `json:"id"`
			} `json:"item"`
			Purchases []struct {
				QuantityMilli     int64  `json:"quantity_milli"`
				UnitPrice         int64  `json:"unit_price"`
				PreviousUnitPrice *int64 `json:"previous_unit_price"`
			} `json:"purchases"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	d := body.Data
	if d.Item.ID != e.Items[0].ID.String() || len(d.Purchases) != 1 {
		t.Fatalf("body %s", rec.Body.String())
	}

	if p := d.Purchases[0]; p.QuantityMilli != 2000 || p.UnitPrice != 19999 || p.PreviousUnitPrice == nil || *p.PreviousUnitPrice != 18999 {
		t.Fatalf("purchase %+v", p)
	}
}
