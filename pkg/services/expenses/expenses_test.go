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
// Owners must be in members (the scope's user always is), as the
// database's foreign key requires.
type fakeStore struct {
	stored  map[pgtype.UUID]models.Expense
	items   map[pgtype.UUID]models.ListedItem
	members map[pgtype.UUID]bool
	err     error

	currencies []string
	searched   models.SearchFilter
	purchases  []models.Purchase
}

func newStore() *fakeStore {
	return &fakeStore{stored: map[pgtype.UUID]models.Expense{}, members: map[pgtype.UUID]bool{owner.UserID: true, other: true}}
}

// own sets e's and its items' owner as the repository does.
func own(e models.Expense, ownerID pgtype.UUID) models.Expense {
	e.OwnerID = ownerID
	for i := range e.Items {
		e.Items[i].OwnerID = ownerID
	}

	return e
}

func (f *fakeStore) SetOwner(_ context.Context, _, id, ownerID pgtype.UUID) (pgtype.UUID, error) {
	e, ok := f.stored[id]
	switch {
	case f.err != nil:
		return pgtype.UUID{}, f.err
	case !ok:
		return pgtype.UUID{}, repositories.ErrNotFound
	case !f.members[ownerID]:
		return pgtype.UUID{}, expensesrepo.ErrNotMember
	}

	f.stored[id] = own(e, ownerID)

	return e.OwnerID, nil
}

// SetSplit stores the split with equal amounts (enough for the service's
// tests) and returns who was in it before.
func (f *fakeStore) SetSplit(_ context.Context, _, id pgtype.UUID, mode string, parts []models.SplitPart, _ []models.ItemSplit) ([]pgtype.UUID, error) {
	e, ok := f.stored[id]
	switch {
	case f.err != nil:
		return nil, f.err
	case !ok:
		return nil, repositories.ErrNotFound
	case e.Total <= 0:
		return nil, expensesrepo.ErrSplitNotAllowed
	case len(parts) < 2:
		return nil, expensesrepo.ErrSplitInvalid
	}

	var before []pgtype.UUID
	if e.Split != nil {
		for _, p := range e.Split.Parts {
			before = append(before, p.UserID)
		}
	}

	sp := &models.Split{Mode: mode}
	for _, p := range parts {
		if !f.members[p.UserID] {
			return nil, expensesrepo.ErrNotMember
		}
		p.Amount = e.Total / models.Amount(len(parts))
		sp.Parts = append(sp.Parts, p)
	}

	e.Split = sp
	f.stored[id] = e

	return before, nil
}

func (f *fakeStore) SetBookmark(_ context.Context, _, _, id pgtype.UUID) (models.Bookmark, error) {
	if _, ok := f.stored[id]; !ok {
		return models.Bookmark{}, repositories.ErrNotFound
	}

	return models.Bookmark{CreatedAt: time.Now()}, nil
}

func (f *fakeStore) DeleteBookmark(_ context.Context, _, _, id pgtype.UUID) error {
	if _, ok := f.stored[id]; !ok {
		return repositories.ErrNotFound
	}

	return nil
}

func (f *fakeStore) Bookmarks(context.Context, pgtype.UUID, []models.Expense) error { return nil }
func (f *fakeStore) ShopLogos(context.Context, []models.Expense) error              { return nil }

func (f *fakeStore) SetOutside(_ context.Context, _, id pgtype.UUID, amount models.Amount, _ []models.OutsideLine) error {
	if f.err != nil {
		return f.err
	}

	e, ok := f.stored[id]
	if !ok {
		return repositories.ErrNotFound
	}

	e.Outside = amount
	f.stored[id] = e

	return nil
}

func (f *fakeStore) ClearOutside(_ context.Context, _, id pgtype.UUID) error {
	if f.err != nil {
		return f.err
	}

	e, ok := f.stored[id]
	if !ok {
		return repositories.ErrNotFound
	}

	e.Outside = 0
	f.stored[id] = e

	return nil
}

func (f *fakeStore) DeleteSplit(_ context.Context, _, id pgtype.UUID) error {
	e, ok := f.stored[id]
	if !ok {
		return repositories.ErrNotFound
	}

	e.Split = nil
	f.stored[id] = e

	return nil
}

// SetPlan stores the plan as given (enough for the service's tests).
func (f *fakeStore) SetPlan(_ context.Context, _, id pgtype.UUID, p models.Plan) error {
	e, ok := f.stored[id]
	switch {
	case f.err != nil:
		return f.err
	case !ok:
		return repositories.ErrNotFound
	case e.Total <= 0:
		return expensesrepo.ErrPlanNotAllowed
	case len(p.Installments) == 0:
		return expensesrepo.ErrPlanInvalid
	}

	e.Plan = &p
	f.stored[id] = e

	return nil
}

func (f *fakeStore) DeletePlan(_ context.Context, _, id pgtype.UUID) error {
	e, ok := f.stored[id]
	if !ok {
		return repositories.ErrNotFound
	}

	e.Plan = nil
	f.stored[id] = e

	return nil
}

func (f *fakeStore) SetUncashed(_ context.Context, _, id pgtype.UUID, n int, uncashed bool) error {
	e, ok := f.stored[id]
	if !ok || e.Plan == nil || n < 1 || n > len(e.Plan.Installments) {
		return repositories.ErrNotFound
	}

	e.Plan.Installments[n-1].Uncashed = uncashed

	return nil
}

func (f *fakeStore) Obligations(context.Context, pgtype.UUID, pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error) {
	return nil, nil, f.err
}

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

func (f *fakeStore) Insert(_ context.Context, s models.Scope, e models.Expense) error {
	if f.err != nil {
		return f.err
	}

	if !e.OwnerID.Valid {
		e.OwnerID = s.UserID
	}

	if !f.members[e.OwnerID] {
		return expensesrepo.ErrNotMember
	}

	if _, ok := f.stored[e.ID]; !ok {
		e.AddedBy = s.UserID
		f.stored[e.ID] = own(e, e.OwnerID)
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

	old := f.stored[e.ID]
	if !e.OwnerID.Valid {
		e.OwnerID = old.OwnerID
	}

	if !f.members[e.OwnerID] {
		return expensesrepo.ErrNotMember
	}

	e.AddedBy = old.AddedBy
	f.stored[e.ID] = own(e, e.OwnerID)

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

func (f *fakeStore) Search(_ context.Context, _ pgtype.UUID, sf models.SearchFilter, _ int) (models.SearchResults, error) {
	f.searched = sf
	return models.SearchResults{}, f.err
}

func (f *fakeStore) Currencies(context.Context, pgtype.UUID) ([]string, error) {
	return f.currencies, f.err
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

func (f *fakeStore) Purchases(context.Context, pgtype.UUID, pgtype.UUID) ([]models.Purchase, error) {
	return f.purchases, f.err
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

// notifier records the expenses it was told about, with their actors,
// and the members told about splits.
type notifier struct {
	told   []models.Expense
	actors []pgtype.UUID
	split  []pgtype.UUID
}

func (n *notifier) ExpenseAssigned(_ context.Context, e models.Expense, actorID pgtype.UUID) {
	n.told, n.actors = append(n.told, e), append(n.actors, actorID)
}

func (n *notifier) ExpenseSplit(_ context.Context, _ models.Expense, _ pgtype.UUID, userIDs []pgtype.UUID) {
	n.split = append(n.split, userIDs...)
}

var (
	owner = models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	// other is another member of owner's household.
	other   = models.NewID()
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

func TestCreateForAnotherMember(t *testing.T) {
	store, cats := newStore(), &fakeCategories{owned: map[pgtype.UUID]bool{food: true}}
	n := &notifier{}
	svc := New(store, cats)
	svc.Notifier = n

	// Your own: nobody is told.
	mine, err := svc.Create(t.Context(), owner, expense(food))
	if err != nil {
		t.Fatal(err)
	}

	if mine.OwnerID != owner.UserID || mine.AddedBy != owner.UserID || len(n.told) != 0 {
		t.Fatalf("own expense %+v, told %d", mine, len(n.told))
	}

	// For another member: theirs, with its items, added by you; they're
	// told.
	e := expense(food)
	e.OwnerID = other

	got, err := svc.Create(t.Context(), owner, e)
	if err != nil {
		t.Fatal(err)
	}

	if got.OwnerID != other || got.AddedBy != owner.UserID || got.Items[0].OwnerID != other {
		t.Fatalf("created %+v", got)
	}

	if len(n.told) != 1 || n.told[0].ID != e.ID || n.actors[0] != owner.UserID {
		t.Fatalf("told %+v by %v", n.told, n.actors)
	}

	// Not a member.
	e = expense()
	e.OwnerID = unknown
	if _, err := svc.Create(t.Context(), owner, e); !errors.Is(err, ErrOwnerNotMember) {
		t.Fatalf("non-member owner: %v", err)
	}
}

func TestUpdateOwner(t *testing.T) {
	store, cats := newStore(), &fakeCategories{owned: map[pgtype.UUID]bool{food: true}}
	n := &notifier{}
	svc := New(store, cats)
	svc.Notifier = n

	e, err := svc.Create(t.Context(), owner, expense(food))
	if err != nil {
		t.Fatal(err)
	}

	// Without an owner, it keeps the stored one.
	e.OwnerID, e.Merchant = pgtype.UUID{}, "Pekara"
	got, err := svc.Update(t.Context(), owner, e)
	if err != nil {
		t.Fatal(err)
	}

	if got.OwnerID != owner.UserID || got.Merchant != "Pekara" || len(n.told) != 0 {
		t.Fatalf("updated %+v, told %d", got, len(n.told))
	}

	// Given to another member, who is told.
	e.OwnerID = other
	if got, err = svc.Update(t.Context(), owner, e); err != nil {
		t.Fatal(err)
	}

	if got.OwnerID != other || got.Items[0].OwnerID != other || got.AddedBy != owner.UserID || len(n.told) != 1 {
		t.Fatalf("updated %+v, told %d", got, len(n.told))
	}

	// The same owner again tells nobody.
	if _, err = svc.Update(t.Context(), owner, e); err != nil || len(n.told) != 1 {
		t.Fatalf("same owner: %v, told %d", err, len(n.told))
	}

	e.OwnerID = unknown
	if _, err := svc.Update(t.Context(), owner, e); !errors.Is(err, ErrOwnerNotMember) {
		t.Fatalf("non-member owner: %v", err)
	}
}

func TestSetOwner(t *testing.T) {
	store, cats := newStore(), &fakeCategories{}
	n := &notifier{}
	svc := New(store, cats)
	svc.Notifier = n

	// A receipt, which can't be edited, can still be given away.
	receipt := own(models.Expense{ID: models.NewID(), HouseholdID: owner.HouseholdID, InvoiceNumber: "X-Y-1",
		AddedBy: owner.UserID}, owner.UserID)
	store.stored[receipt.ID] = receipt

	if err := svc.SetOwner(t.Context(), owner, receipt.ID, other); err != nil {
		t.Fatal(err)
	}

	if store.stored[receipt.ID].OwnerID != other || len(n.told) != 1 || n.told[0].OwnerID != other {
		t.Fatalf("stored %+v, told %+v", store.stored[receipt.ID], n.told)
	}

	// Giving it back to yourself, or to the owner it has, tells nobody.
	if err := svc.SetOwner(t.Context(), owner, receipt.ID, owner.UserID); err != nil {
		t.Fatal(err)
	}

	if err := svc.SetOwner(t.Context(), owner, receipt.ID, owner.UserID); err != nil || len(n.told) != 1 {
		t.Fatalf("no change: %v, told %d", err, len(n.told))
	}

	if err := svc.SetOwner(t.Context(), owner, receipt.ID, unknown); !errors.Is(err, ErrOwnerNotMember) {
		t.Fatalf("non-member owner: %v", err)
	}

	if err := svc.SetOwner(t.Context(), owner, models.NewID(), other); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown expense: %v", err)
	}
}

func TestSetSplit(t *testing.T) {
	store, cats := newStore(), &fakeCategories{}
	third := models.NewID()
	store.members[third] = true
	n := &notifier{}
	svc := New(store, cats)
	svc.Notifier = n

	e := own(models.Expense{ID: models.NewID(), HouseholdID: owner.HouseholdID, Total: 300}, owner.UserID)
	store.stored[e.ID] = e

	parts := []models.SplitPart{{UserID: owner.UserID, Weight: 1}, {UserID: other, Weight: 1}}
	got, err := svc.SetSplit(t.Context(), owner, e.ID, "equal", parts, nil)
	if err != nil || got.Split == nil || len(got.Split.Parts) != 2 {
		t.Fatalf("split %+v: %v", got.Split, err)
	}

	// The other member is told; the owner acting isn't.
	if len(n.split) != 1 || n.split[0] != other {
		t.Fatalf("told %v", n.split)
	}

	// Adding a third member tells only them.
	parts = append(parts, models.SplitPart{UserID: third, Weight: 1})
	if _, err := svc.SetSplit(t.Context(), owner, e.ID, "equal", parts, nil); err != nil {
		t.Fatal(err)
	}

	if len(n.split) != 2 || n.split[1] != third {
		t.Fatalf("told %v", n.split)
	}

	// Another member splitting it doesn't tell themself or the owner.
	n.split = nil
	if err := svc.DeleteSplit(t.Context(), owner, e.ID); err != nil {
		t.Fatal(err)
	}

	byOther := models.Scope{UserID: other, HouseholdID: owner.HouseholdID}
	if _, err := svc.SetSplit(t.Context(), byOther, e.ID, "equal", parts, nil); err != nil {
		t.Fatal(err)
	}

	if len(n.split) != 1 || n.split[0] != third {
		t.Fatalf("told %v", n.split)
	}

	if _, err := svc.SetSplit(t.Context(), owner, e.ID, "equal", []models.SplitPart{{UserID: owner.UserID, Weight: 1}, {UserID: unknown, Weight: 1}}, nil); !errors.Is(err, ErrSplitNotMember) {
		t.Fatalf("non-member: %v", err)
	}

	if _, err := svc.SetSplit(t.Context(), owner, e.ID, "equal", parts[:1], nil); !errors.Is(err, ErrSplitInvalid) {
		t.Fatalf("one member: %v", err)
	}

	refund := own(models.Expense{ID: models.NewID(), HouseholdID: owner.HouseholdID, Total: -100}, owner.UserID)
	store.stored[refund.ID] = refund
	if _, err := svc.SetSplit(t.Context(), owner, refund.ID, "equal", parts, nil); !errors.Is(err, ErrSplitNotAllowed) {
		t.Fatalf("refund: %v", err)
	}

	if _, err := svc.SetSplit(t.Context(), owner, models.NewID(), "equal", parts, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown expense: %v", err)
	}
}

func TestSetPlan(t *testing.T) {
	store := newStore()
	svc := New(store, &fakeCategories{})

	e := own(models.Expense{ID: models.NewID(), HouseholdID: owner.HouseholdID, Total: 300}, owner.UserID)
	store.stored[e.ID] = e

	p := models.Plan{Method: "card", Installments: []models.Installment{{N: 1}, {N: 2}}}
	got, err := svc.SetPlan(t.Context(), owner, e.ID, p)
	if err != nil || got.Plan == nil || len(got.Plan.Installments) != 2 {
		t.Fatalf("plan %+v: %v", got.Plan, err)
	}

	if got, err := svc.SetUncashed(t.Context(), owner, e.ID, 2, true); err != nil || !got.Plan.Installments[1].Uncashed {
		t.Fatalf("uncashed %+v: %v", got.Plan, err)
	}

	if _, err := svc.SetUncashed(t.Context(), owner, e.ID, 3, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no third installment: %v", err)
	}

	if _, err := svc.SetPlan(t.Context(), owner, e.ID, models.Plan{Method: "card"}); !errors.Is(err, ErrPlanInvalid) {
		t.Fatalf("no installments: %v", err)
	}

	refund := own(models.Expense{ID: models.NewID(), HouseholdID: owner.HouseholdID, Total: -100}, owner.UserID)
	store.stored[refund.ID] = refund
	if _, err := svc.SetPlan(t.Context(), owner, refund.ID, p); !errors.Is(err, ErrPlanNotAllowed) {
		t.Fatalf("refund: %v", err)
	}

	if _, err := svc.SetPlan(t.Context(), owner, models.NewID(), p); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown expense: %v", err)
	}

	if err := svc.DeletePlan(t.Context(), owner, e.ID); err != nil || store.stored[e.ID].Plan != nil {
		t.Fatalf("DeletePlan: %v", err)
	}
}

func TestSetBookmark(t *testing.T) {
	store := &fakeStore{stored: map[pgtype.UUID]models.Expense{}}
	s := New(store, nil)
	e := models.Expense{ID: models.NewID()}
	store.stored[e.ID] = e
	sc := models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}

	b, err := s.SetBookmark(context.Background(), sc, e.ID)
	if err != nil || b.CreatedAt.IsZero() {
		t.Fatalf("bookmark %+v, %v", b, err)
	}

	if _, err := s.SetBookmark(context.Background(), sc, models.NewID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown expense: %v", err)
	}

	if err := s.DeleteBookmark(context.Background(), sc, models.NewID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown: %v", err)
	}
}

func TestPriceHistory(t *testing.T) {
	id := models.NewID()
	store := newStore()
	store.items = map[pgtype.UUID]models.ListedItem{id: {Item: models.Item{ID: id, Name: "KAFA 200G", GTIN: "08600000000017"}}}
	store.purchases = []models.Purchase{{ItemID: id, UnitPrice: 39999}}
	s := New(store, &fakeCategories{})

	h, err := s.PriceHistory(context.Background(), owner, id)
	if err != nil || h.Item.ID != id || !h.ByBarcode || len(h.Purchases) != 1 {
		t.Fatalf("PriceHistory = %+v, %v", h, err)
	}

	if _, err := s.PriceHistory(context.Background(), owner, models.NewID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown item: %v", err)
	}
}
