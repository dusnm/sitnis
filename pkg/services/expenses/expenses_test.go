package expenses

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	expensesrepo "sitnis/pkg/repositories/expenses"
)

// fakeStore keeps expenses in memory; err, when set, fails every write.
type fakeStore struct {
	stored map[pgtype.UUID]models.Expense
	items  map[pgtype.UUID]models.ListedItem
	err    error
}

func newStore() *fakeStore { return &fakeStore{stored: map[pgtype.UUID]models.Expense{}} }

func (f *fakeStore) SetGroup(_ context.Context, _, id, groupID pgtype.UUID) error {
	e, ok := f.stored[id]
	switch {
	case f.err != nil:
		return f.err
	case !ok:
		return repositories.ErrNotFound
	case len(e.Items) > 0:
		return expensesrepo.ErrHasItems
	}

	e.GroupID = groupID
	f.stored[id] = e

	return nil
}

func (f *fakeStore) Insert(_ context.Context, _ models.Scope, e models.Expense) error {
	if f.err != nil {
		return f.err
	}

	if _, ok := f.stored[e.ID]; !ok {
		f.stored[e.ID] = e
	}

	return nil
}

func (f *fakeStore) Get(_ context.Context, householdID, id pgtype.UUID) (models.Expense, error) {
	e, ok := f.stored[id]
	if !ok || e.HouseholdID != householdID {
		return models.Expense{}, repositories.ErrNotFound
	}

	return e, nil
}

func (f *fakeStore) List(context.Context, pgtype.UUID, models.ExpenseFilter) ([]models.Expense, models.Totals, error) {
	return nil, models.Totals{}, nil
}

func (f *fakeStore) Update(_ context.Context, _ pgtype.UUID, e models.Expense) error {
	if f.err != nil {
		return f.err
	}

	f.stored[e.ID] = e

	return nil
}

func (f *fakeStore) ReplaceItems(context.Context, pgtype.UUID, pgtype.UUID, []models.Item) error {
	return f.err
}

func (f *fakeStore) SetItemCategory(_ context.Context, _, id, category pgtype.UUID) error {
	if it, ok := f.items[id]; ok {
		it.CategoryID, it.CategorySource = category, models.CategoryByUser
		f.items[id] = it
	}

	return f.err
}

func (f *fakeStore) Delete(context.Context, pgtype.UUID, pgtype.UUID) error { return f.err }

func (f *fakeStore) ListItems(context.Context, pgtype.UUID, models.ItemFilter, int, int) ([]models.ListedItem, models.Totals, error) {
	return nil, models.Totals{}, f.err
}

func (f *fakeStore) GetItem(_ context.Context, _, id pgtype.UUID) (models.ListedItem, error) {
	if f.err != nil {
		return models.ListedItem{}, f.err
	}

	if it, ok := f.items[id]; ok {
		return it, nil
	}

	return models.ListedItem{}, repositories.ErrNotFound
}

// fakeCategories owns the listed categories.
type fakeCategories struct {
	owned map[pgtype.UUID]bool
	calls int
}

func (f *fakeCategories) List(context.Context, pgtype.UUID) ([]models.Category, error) {
	return []models.Category{{ID: food, Name: "Hrana", Code: 1}}, nil
}

func (f *fakeCategories) Exists(_ context.Context, _, id pgtype.UUID) (bool, error) {
	f.calls++
	return f.owned[id], nil
}

func (f *fakeCategories) GroupExists(_ context.Context, _, id pgtype.UUID) (bool, error) {
	f.calls++
	return f.owned[id], nil
}

var (
	owner   = models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	food    = models.NewID()
	unknown = models.NewID()
)

func expense(categories ...pgtype.UUID) models.Expense {
	e := models.Expense{ID: models.NewID(), IssuedAt: time.Now(), Total: 100, Merchant: "Pijaca"}
	for _, c := range categories {
		e.Items = append(e.Items, models.Item{ID: models.NewID(), CategoryID: c, Name: "x", Quantity: 1000})
	}

	return e
}

func TestCreate(t *testing.T) {
	store, cats := newStore(), &fakeCategories{owned: map[pgtype.UUID]bool{food: true}}
	svc := New(store, cats)

	// Receipt fields are dropped; owner and currency are set.
	e := expense(food, food, pgtype.UUID{})
	e.InvoiceNumber, e.URL, e.TaxID = "X-Y-1", "https://example.com", "100000001"

	got, err := svc.Create(t.Context(), owner, e)
	if err != nil {
		t.Fatal(err)
	}

	if got.OwnerID != owner.UserID || got.HouseholdID != owner.HouseholdID || got.Currency != "RSD" || got.InvoiceNumber != "" ||
		got.URL != "" || got.TaxID != "" || got.Items[0].OwnerID != owner.UserID || got.Items[0].HouseholdID != owner.HouseholdID ||
		got.Items[0].ExpenseID != e.ID {
		t.Fatalf("created %+v", got)
	}

	// One lookup per distinct category.
	if cats.calls != 1 {
		t.Fatalf("%d category lookups", cats.calls)
	}

	// A retry returns what's stored, not what was sent.
	retry := e
	retry.Merchant = "Changed"
	if got, err := svc.Create(t.Context(), owner, retry); err != nil || got.Merchant != "Pijaca" {
		t.Fatalf("retry = %+v, %v", got, err)
	}

	if _, err := svc.Create(t.Context(), owner, expense(unknown)); !errors.Is(err, ErrCategoryNotOwned) {
		t.Fatalf("unknown category: %v", err)
	}
}

func TestErrorsTranslated(t *testing.T) {
	ctx := t.Context()
	cats := &fakeCategories{owned: map[pgtype.UUID]bool{food: true}}

	for name, c := range map[string]struct {
		storeErr error
		call     func(*Service) error
		want     error
	}{
		"get unknown": {nil, func(s *Service) error { _, err := s.Get(ctx, owner, models.NewID()); return err }, ErrNotFound},
		"update receipt": {expensesrepo.ErrReceiptReadOnly, func(s *Service) error {
			_, err := s.Update(ctx, owner, expense())
			return err
		}, ErrReceiptReadOnly},
		"update unknown":  {repositories.ErrNotFound, func(s *Service) error { _, err := s.Update(ctx, owner, expense()); return err }, ErrNotFound},
		"update category": {nil, func(s *Service) error { _, err := s.Update(ctx, owner, expense(unknown)); return err }, ErrCategoryNotOwned},
		"create ID taken": {expensesrepo.ErrIDTaken, func(s *Service) error { _, err := s.Create(ctx, owner, expense()); return err }, ErrIDTaken},
		"delete unknown":  {repositories.ErrNotFound, func(s *Service) error { return s.Delete(ctx, owner, models.NewID()) }, ErrNotFound},
		"categorize unknown item": {repositories.ErrNotFound, func(s *Service) error {
			return s.SetItemCategory(ctx, owner, models.NewID(), food)
		}, ErrNotFound},
		"categorize with another user's category": {nil, func(s *Service) error {
			return s.SetItemCategory(ctx, owner, models.NewID(), unknown)
		}, ErrCategoryNotOwned},
		"clear category":        {nil, func(s *Service) error { return s.SetItemCategory(ctx, owner, models.NewID(), pgtype.UUID{}) }, nil},
		"replace items unknown": {repositories.ErrNotFound, func(s *Service) error { return s.ReplaceItems(ctx, owner, models.NewID(), nil) }, ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			store := newStore()
			store.err = c.storeErr

			if err := c.call(New(store, cats)); !errors.Is(err, c.want) || (c.want == nil && err != nil) {
				t.Fatalf("error %v, want %v", err, c.want)
			}
		})
	}
}

type fakeLearner struct{ learned []models.Item }

func (f *fakeLearner) Learn(_ context.Context, _ pgtype.UUID, it models.Item) error {
	f.learned = append(f.learned, it)
	return nil
}

// A choice on a receipt item is learned from; one on an expense entered
// by hand isn't.
func TestSetItemCategoryLearns(t *testing.T) {
	receipt, manual := models.NewID(), models.NewID()
	store := newStore()
	store.items = map[pgtype.UUID]models.ListedItem{
		receipt: {Item: models.Item{ID: receipt, Name: "JOGURT"}, InvoiceNumber: "ABC-1"},
		manual:  {Item: models.Item{ID: manual, Name: "Jogurt"}},
	}
	l := &fakeLearner{}
	s := New(store, &fakeCategories{owned: map[pgtype.UUID]bool{food: true}})
	s.Learner = l

	for _, id := range []pgtype.UUID{receipt, manual} {
		if err := s.SetItemCategory(t.Context(), owner, id, food); err != nil {
			t.Fatal(err)
		}
	}

	if len(l.learned) != 1 || l.learned[0].ID != receipt || l.learned[0].CategoryID != food {
		t.Fatalf("learned %+v", l.learned)
	}
}

// An expense without items may be put in a group the household owns; one
// with items may not.
func TestWholeBillGroup(t *testing.T) {
	ctx := t.Context()
	group := models.NewID()
	store, cats := newStore(), &fakeCategories{owned: map[pgtype.UUID]bool{food: true, group: true}}
	svc := New(store, cats)

	bill := expense()
	bill.GroupID = group
	got, err := svc.Create(ctx, owner, bill)
	if err != nil || got.GroupID != group {
		t.Fatalf("created %+v, %v", got, err)
	}

	bill = expense()
	bill.GroupID = unknown
	if _, err := svc.Create(ctx, owner, bill); !errors.Is(err, ErrGroupNotOwned) {
		t.Fatalf("unknown group: %v", err)
	}

	// The group isn't checked on an expense with items; the store drops it.
	itemized := expense(food)
	itemized.GroupID = unknown
	if _, err := svc.Create(ctx, owner, itemized); err != nil {
		t.Fatalf("itemized: %v", err)
	}

	if err := svc.SetGroup(ctx, owner, got.ID, pgtype.UUID{}); err != nil || store.stored[got.ID].GroupID.Valid {
		t.Fatalf("cleared %+v, %v", store.stored[got.ID], err)
	}

	if err := svc.SetGroup(ctx, owner, got.ID, unknown); !errors.Is(err, ErrGroupNotOwned) {
		t.Fatalf("unknown group: %v", err)
	}

	if err := svc.SetGroup(ctx, owner, itemized.ID, group); !errors.Is(err, ErrHasItems) {
		t.Fatalf("with items: %v", err)
	}

	if err := svc.SetGroup(ctx, owner, models.NewID(), group); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown expense: %v", err)
	}
}
