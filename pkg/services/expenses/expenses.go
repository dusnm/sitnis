// Package expenses implements recording and categorizing expenses.
package expenses

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	expensesrepo "sitnis/pkg/repositories/expenses"
)

var (
	// ErrNotFound means the expense or item does not exist or belongs to
	// someone else.
	ErrNotFound = errors.New("expense not found")

	// ErrCategoryNotOwned means a referenced category isn't the
	// household's.
	ErrCategoryNotOwned = errors.New("category does not belong to the user")

	// ErrGroupNotOwned means a referenced category group isn't the
	// household's.
	ErrGroupNotOwned = errors.New("category group does not belong to the household")

	// ErrHasItems means an expense with items can't be put in a group:
	// its items' categories say what it was spent on.
	ErrHasItems = errors.New("expense has items")

	// ErrDuplicateInvoice means a receipt with this invoice number was
	// already imported.
	ErrDuplicateInvoice = errors.New("receipt already imported")

	// ErrReceiptReadOnly means the expense was imported from a receipt:
	// its details come from the receipt and can't be edited. Its items'
	// categories can still be set.
	ErrReceiptReadOnly = errors.New("receipt expenses can't be edited")

	// ErrIDTaken means the expense or an item ID is already used by
	// another expense.
	ErrIDTaken = errors.New("ID already in use")
)

// Store persists expenses; *repositories/expenses.Repository implements it.
// Access is by household; missing rows are repositories.ErrNotFound.
type Store interface {
	Insert(ctx context.Context, s models.Scope, e models.Expense) error
	Get(ctx context.Context, householdID, id pgtype.UUID) (models.Expense, error)
	List(ctx context.Context, householdID pgtype.UUID, f models.ExpenseFilter) ([]models.Expense, models.Totals, error)
	Update(ctx context.Context, householdID pgtype.UUID, e models.Expense) error
	ReplaceItems(ctx context.Context, householdID, expenseID pgtype.UUID, items []models.Item) error
	SetItemCategory(ctx context.Context, householdID, itemID, categoryID pgtype.UUID) error
	SetGroup(ctx context.Context, householdID, id, groupID pgtype.UUID) error
	Delete(ctx context.Context, householdID, id pgtype.UUID) error
	ListItems(ctx context.Context, householdID pgtype.UUID, f models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error)
	GetItem(ctx context.Context, householdID, id pgtype.UUID) (models.ListedItem, error)
}

// Categories checks that a category or group is the household's;
// *repositories/categories.Repository implements it.
type Categories interface {
	Exists(ctx context.Context, householdID, id pgtype.UUID) (bool, error)
	GroupExists(ctx context.Context, householdID, id pgtype.UUID) (bool, error)
}

// Learner learns from members' category choices on receipt items;
// *services/categorize.Classifier implements it.
type Learner interface {
	Learn(ctx context.Context, householdID pgtype.UUID, item models.Item) error
}

// Service records and categorizes expenses. Every method acts for a
// member of a household (models.Scope) and sees all of the household's
// expenses, whoever added them; anything outside it is ErrNotFound.
type Service struct {
	store      Store
	categories Categories
	// Learner, when set, is told about category choices on receipt
	// items.
	Learner Learner
}

// New creates the service.
func New(store Store, categories Categories) *Service {
	return &Service{store: store, categories: categories}
}

// Create records an expense entered by hand, with its items, as the
// member's, in their household. Creating an existing ID again returns the
// stored expense, so client retries are safe. Receipts are imported by
// services/receipts instead, so an invoice number or link here is
// dropped.
func (s *Service) Create(ctx context.Context, sc models.Scope, e models.Expense) (models.Expense, error) {
	if err := s.check(ctx, sc.HouseholdID, e); err != nil {
		return models.Expense{}, err
	}

	e = manual(sc, e)
	if err := s.store.Insert(ctx, sc, e); err != nil {
		return models.Expense{}, translate(err)
	}

	return s.Get(ctx, sc, e.ID)
}

// Get returns one of the household's expenses with its items.
func (s *Service) Get(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Expense, error) {
	e, err := s.store.Get(ctx, sc.HouseholdID, id)

	return e, translate(err)
}

// List returns a page of the household's expenses, newest first, and how
// many match in all.
func (s *Service) List(ctx context.Context, sc models.Scope, f models.ExpenseFilter) ([]models.Expense, models.Totals, error) {
	return s.store.List(ctx, sc.HouseholdID, f)
}

// Update replaces an expense entered by hand, whoever added it: its time,
// total, currency, merchant and items (item IDs kept where given), or
// without items its group. A
// receipt expense is ErrReceiptReadOnly. Returns the stored expense.
func (s *Service) Update(ctx context.Context, sc models.Scope, e models.Expense) (models.Expense, error) {
	if err := s.check(ctx, sc.HouseholdID, e); err != nil {
		return models.Expense{}, err
	}

	e = manual(sc, e)
	if err := s.store.Update(ctx, sc.HouseholdID, e); err != nil {
		return models.Expense{}, translate(err)
	}

	return s.Get(ctx, sc, e.ID)
}

// ReplaceItems replaces an expense's items with ones a member gave;
// categories they set are marked as their choice.
func (s *Service) ReplaceItems(ctx context.Context, sc models.Scope, expenseID pgtype.UUID, items []models.Item) error {
	if err := s.checkCategories(ctx, sc.HouseholdID, items); err != nil {
		return err
	}

	return translate(s.store.ReplaceItems(ctx, sc.HouseholdID, expenseID, userCategories(items)))
}

// SetGroup puts an expense without items in one of the household's
// category groups, or takes it out of any (invalid groupID); it works on
// receipt expenses too. An expense with items is ErrHasItems.
func (s *Service) SetGroup(ctx context.Context, sc models.Scope, id, groupID pgtype.UUID) error {
	if err := s.checkGroup(ctx, sc.HouseholdID, groupID); err != nil {
		return err
	}

	return translate(s.store.SetGroup(ctx, sc.HouseholdID, id, groupID))
}

// SetItemCategory sets or clears (invalid categoryID) an item's category;
// it works on receipt expenses too.
func (s *Service) SetItemCategory(ctx context.Context, sc models.Scope, itemID, categoryID pgtype.UUID) error {
	if err := s.checkCategory(ctx, sc.HouseholdID, categoryID); err != nil {
		return err
	}

	if err := s.store.SetItemCategory(ctx, sc.HouseholdID, itemID, categoryID); err != nil {
		return translate(err)
	}

	// A choice on a receipt item teaches automatic categorization; on an
	// expense entered by hand, every item's category is chosen anyway.
	if s.Learner == nil {
		return nil
	}

	it, err := s.store.GetItem(ctx, sc.HouseholdID, itemID)
	if err != nil {
		return translate(err)
	}

	if it.InvoiceNumber == "" {
		return nil
	}

	return s.Learner.Learn(ctx, sc.HouseholdID, it.Item)
}

// Delete removes one of the household's expenses and its items.
func (s *Service) Delete(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	return translate(s.store.Delete(ctx, sc.HouseholdID, id))
}

// ListItems returns one page of the household's items matching f, with
// their expense's date, currency and merchant, and how many match in all.
func (s *Service) ListItems(ctx context.Context, sc models.Scope, f models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error) {
	return s.store.ListItems(ctx, sc.HouseholdID, f, limit, offset)
}

// GetItem returns one of the household's items with its expense's
// details.
func (s *Service) GetItem(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.ListedItem, error) {
	it, err := s.store.GetItem(ctx, sc.HouseholdID, id)

	return it, translate(err)
}

// manual prepares an expense entered by hand for storing: the member's,
// in their household, with no receipt fields. (An update keeps the
// stored owner.)
func manual(sc models.Scope, e models.Expense) models.Expense {
	e.OwnerID, e.HouseholdID = sc.UserID, sc.HouseholdID
	e.InvoiceNumber, e.URL, e.TaxID, e.Location = "", "", "", ""

	if e.Currency == "" {
		e.Currency = models.DefaultCurrency
	}

	e.Items = userCategories(e.Items)
	for i := range e.Items {
		e.Items[i].ExpenseID, e.Items[i].OwnerID, e.Items[i].HouseholdID = e.ID, sc.UserID, sc.HouseholdID
	}

	return e
}

// userCategories marks the categories the client sent as the user's
// choice; items without one stay open to automatic categorization.
func userCategories(items []models.Item) []models.Item {
	for i := range items {
		items[i].CategorySource = ""
		if items[i].CategoryID.Valid {
			items[i].CategorySource = models.CategoryByUser
		}
	}

	return items
}

// checkCategories checks each distinct category the items name.
// check checks that what e refers to is the household's: its items'
// categories, or its group.
func (s *Service) check(ctx context.Context, householdID pgtype.UUID, e models.Expense) error {
	if err := s.checkCategories(ctx, householdID, e.Items); err != nil {
		return err
	}

	if len(e.Items) > 0 {
		return nil
	}

	return s.checkGroup(ctx, householdID, e.GroupID)
}

func (s *Service) checkGroup(ctx context.Context, householdID, id pgtype.UUID) error {
	if !id.Valid {
		return nil
	}

	ok, err := s.categories.GroupExists(ctx, householdID, id)
	if err != nil {
		return err
	}

	if !ok {
		return ErrGroupNotOwned
	}

	return nil
}

func (s *Service) checkCategories(ctx context.Context, householdID pgtype.UUID, items []models.Item) error {
	seen := map[pgtype.UUID]bool{}
	for _, it := range items {
		if !it.CategoryID.Valid || seen[it.CategoryID] {
			continue
		}

		seen[it.CategoryID] = true
		if err := s.checkCategory(ctx, householdID, it.CategoryID); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) checkCategory(ctx context.Context, householdID, id pgtype.UUID) error {
	if !id.Valid {
		return nil
	}

	ok, err := s.categories.Exists(ctx, householdID, id)
	if err != nil {
		return err
	}

	if !ok {
		return ErrCategoryNotOwned
	}

	return nil
}

// translate maps repository errors to the service's.
func translate(err error) error {
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, expensesrepo.ErrDuplicateInvoice):
		return ErrDuplicateInvoice
	case errors.Is(err, expensesrepo.ErrReceiptReadOnly):
		return ErrReceiptReadOnly
	case errors.Is(err, expensesrepo.ErrIDTaken):
		return ErrIDTaken
	case errors.Is(err, expensesrepo.ErrHasItems):
		return ErrHasItems
	}

	return err
}
