// Package expenses implements recording and categorizing expenses.
package expenses

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	expensesrepo "sitnis/pkg/repositories/expenses"
	ratesvc "sitnis/pkg/services/rates"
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

	// ErrOwnerNotMember means the member an expense is for isn't in the
	// household.
	ErrOwnerNotMember = errors.New("owner is not a member of the household")

	// ErrSplitNotMember means a member a bill is split with isn't in the
	// household.
	ErrSplitNotMember = errors.New("split member is not in the household")

	// ErrSplitInvalid means a split's parts don't fit its mode: fewer
	// than two or more than twenty members, a member twice, or values
	// that aren't positive or don't add up.
	ErrSplitInvalid = errors.New("invalid split")

	// ErrSplitNotAllowed means the bill can't be split: a refund.
	ErrSplitNotAllowed = errors.New("expense can't be split")

	// ErrPlanInvalid means a payment plan doesn't fit the rules of
	// plan.Check: an unknown method, fewer than one or more than 36
	// installments, or typed amounts that don't add up to the total.
	ErrPlanInvalid = errors.New("invalid payment plan")

	// ErrPlanNotAllowed means the expense can't be paid in installments:
	// a refund, or a bill people outside the household had part of.
	ErrPlanNotAllowed = errors.New("expense can't have a payment plan")

	// ErrOutsideNotAllowed means people outside the household can't have
	// a part of the bill: a refund, or a bill paid in installments.
	ErrOutsideNotAllowed = errors.New("expense can't have an outside share")

	// ErrOutsideInvalid means an outside share doesn't fit the bill: an
	// item that isn't its or is named twice, more of a line than it has,
	// an amount for a bill with items (or items for one without), or not
	// less than the whole bill.
	ErrOutsideInvalid = errors.New("invalid outside share")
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
	SetOwner(ctx context.Context, householdID, id, ownerID pgtype.UUID) (previous pgtype.UUID, err error)
	SetSplit(ctx context.Context, householdID, id pgtype.UUID, mode string, parts []models.SplitPart, items []models.ItemSplit) (before []pgtype.UUID, err error)
	DeleteSplit(ctx context.Context, householdID, id pgtype.UUID) error
	SetOutside(ctx context.Context, householdID, id pgtype.UUID, amount models.Amount, lines []models.OutsideLine) error
	ClearOutside(ctx context.Context, householdID, id pgtype.UUID) error
	SetBookmark(ctx context.Context, householdID, userID, id pgtype.UUID) (models.Bookmark, error)
	DeleteBookmark(ctx context.Context, householdID, userID, id pgtype.UUID) error
	// Bookmarks fills in the member's bookmarks on list.
	Bookmarks(ctx context.Context, userID pgtype.UUID, list []models.Expense) error
	ShopLogos(ctx context.Context, list []models.Expense) error
	SetPlan(ctx context.Context, householdID, id pgtype.UUID, p models.Plan) error
	DeletePlan(ctx context.Context, householdID, id pgtype.UUID) error
	SetUncashed(ctx context.Context, householdID, id pgtype.UUID, n int, uncashed bool) error
	Obligations(ctx context.Context, householdID, owner pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error)
	Delete(ctx context.Context, householdID, id pgtype.UUID) error
	ListItems(ctx context.Context, householdID pgtype.UUID, f models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error)
	GetItem(ctx context.Context, householdID, id pgtype.UUID) (models.ListedItem, error)
	Purchases(ctx context.Context, householdID, id pgtype.UUID) ([]models.Purchase, error)
	Search(ctx context.Context, householdID pgtype.UUID, f models.SearchFilter, limit int) (models.SearchResults, error)
	// Currencies are the currencies of the household's expenses.
	Currencies(ctx context.Context, householdID pgtype.UUID) ([]string, error)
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

// Notifier tells a member that another added an expense for them or gave
// them one; *services/notifications.Service implements it.
type Notifier interface {
	ExpenseAssigned(ctx context.Context, e models.Expense, actorID pgtype.UUID)
	// ExpenseSplit tells members that a bill was split with them.
	ExpenseSplit(ctx context.Context, e models.Expense, actorID pgtype.UUID, userIDs []pgtype.UUID)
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
	// Notifier, when set, is told about expenses added for or given to
	// another member.
	Notifier Notifier
	// Rates, when set, converts amounts searched for in another
	// currency; without it they're read in dinars.
	Rates Rates
	// DayRates and Users, when both set, convert lists' sums to the
	// user's currencies (see convertSums).
	DayRates DayRates
	Users    Users
	// Waker, when set, is woken by an expense dated before today, to
	// fetch that day's exchange rate list if missing.
	Waker interface{ Wake() }
}

// wake wakes Waker for an expense issued before today (in Belgrade).
func (s *Service) wake(e models.Expense) {
	if s.Waker != nil && ratesvc.Day(e.IssuedAt).Before(ratesvc.Day(time.Now())) {
		s.Waker.Wake()
	}
}

// New creates the service.
func New(store Store, categories Categories) *Service {
	return &Service{store: store, categories: categories}
}

// Create records an expense entered by hand, with its items, in the
// member's household: theirs, or with a valid e.OwnerID another member's,
// who is then notified. An owner outside the household is
// ErrOwnerNotMember. Creating an existing ID again returns the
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
	s.wake(e)

	stored, err := s.Get(ctx, sc, e.ID)
	if err != nil {
		return models.Expense{}, err
	}

	// Not for an ID another member had already stored.
	if stored.AddedBy == sc.UserID {
		s.notify(ctx, sc, stored)
	}

	return stored, nil
}

// Get returns one of the household's expenses with its items, and the
// member's bookmark on it.
func (s *Service) Get(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Expense, error) {
	e, err := s.store.Get(ctx, sc.HouseholdID, id)
	if err != nil {
		return e, translate(err)
	}

	one := []models.Expense{e}
	if err := s.store.Bookmarks(ctx, sc.UserID, one); err != nil {
		return models.Expense{}, err
	}

	if err := s.store.ShopLogos(ctx, one); err != nil {
		return models.Expense{}, err
	}

	return one[0], nil
}

// List returns a page of the household's expenses, newest first, and how
// many match in all.
func (s *Service) List(ctx context.Context, sc models.Scope, f models.ExpenseFilter) ([]models.Expense, models.Totals, error) {
	f.ViewerID = sc.UserID
	list, totals, err := s.store.List(ctx, sc.HouseholdID, f)
	if err != nil {
		return nil, models.Totals{}, err
	}

	if err := s.store.Bookmarks(ctx, sc.UserID, list); err != nil {
		return nil, models.Totals{}, err
	}

	if err := s.store.ShopLogos(ctx, list); err != nil {
		return nil, models.Totals{}, err
	}

	return list, totals, s.convertSums(ctx, sc, &totals)
}

// Update replaces an expense entered by hand, whoever added it: its time,
// total, currency, merchant and items (item IDs kept where given),
// without items its group, and with a valid e.OwnerID its owner (a new
// owner other than the member is notified). A receipt expense is
// ErrReceiptReadOnly. Returns the stored expense.
func (s *Service) Update(ctx context.Context, sc models.Scope, e models.Expense) (models.Expense, error) {
	if err := s.check(ctx, sc.HouseholdID, e); err != nil {
		return models.Expense{}, err
	}

	var before models.Expense
	if e.OwnerID.Valid {
		var err error
		if before, err = s.Get(ctx, sc, e.ID); err != nil {
			return models.Expense{}, err
		}
	}

	e = manual(sc, e)
	if err := s.store.Update(ctx, sc.HouseholdID, e); err != nil {
		return models.Expense{}, translate(err)
	}
	s.wake(e)

	stored, err := s.Get(ctx, sc, e.ID)
	if err != nil {
		return models.Expense{}, err
	}

	if before.ID.Valid && before.OwnerID != stored.OwnerID {
		s.notify(ctx, sc, stored)
	}

	return stored, nil
}

// SetOwner gives one of the household's expenses, receipt or not, to
// another member, with its items; the new owner is notified unless it's
// the member acting. An owner outside the household is
// ErrOwnerNotMember.
func (s *Service) SetOwner(ctx context.Context, sc models.Scope, id, ownerID pgtype.UUID) error {
	previous, err := s.store.SetOwner(ctx, sc.HouseholdID, id, ownerID)
	if err != nil {
		return translate(err)
	}

	if previous == ownerID {
		return nil
	}

	e, err := s.Get(ctx, sc, id)
	if err != nil {
		return err
	}

	s.notify(ctx, sc, e)

	return nil
}

// SetSplit splits one of the household's bills among members by mode
// (split.ModeEqual, ModePercent, ModeAmounts, or ModeItems with who had
// which lines in items), replacing any earlier split, and returns it. Members who weren't part of it before are
// notified, except the member acting and the owner. Members outside the
// household are ErrSplitNotMember, parts that don't fit ErrSplitInvalid,
// a refund ErrSplitNotAllowed.
func (s *Service) SetSplit(ctx context.Context, sc models.Scope, id pgtype.UUID, mode string, parts []models.SplitPart, items []models.ItemSplit) (models.Expense, error) {
	before, err := s.store.SetSplit(ctx, sc.HouseholdID, id, mode, parts, items)
	switch {
	case errors.Is(err, expensesrepo.ErrNotMember):
		return models.Expense{}, ErrSplitNotMember
	case errors.Is(err, expensesrepo.ErrSplitInvalid):
		return models.Expense{}, ErrSplitInvalid
	case errors.Is(err, expensesrepo.ErrSplitNotAllowed):
		return models.Expense{}, ErrSplitNotAllowed
	case err != nil:
		return models.Expense{}, translate(err)
	}

	e, err := s.Get(ctx, sc, id)
	if err != nil {
		return models.Expense{}, err
	}

	if s.Notifier != nil && e.Split != nil {
		var added []pgtype.UUID
		for _, p := range e.Split.Parts {
			if p.UserID != sc.UserID && p.UserID != e.OwnerID && !slices.Contains(before, p.UserID) {
				added = append(added, p.UserID)
			}
		}

		if len(added) > 0 {
			s.Notifier.ExpenseSplit(ctx, e, sc.UserID, added)
		}
	}

	return e, nil
}

// SetBookmark bookmarks one of the household's expenses for the member;
// one already bookmarked stays as it is.
func (s *Service) SetBookmark(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Bookmark, error) {
	b, err := s.store.SetBookmark(ctx, sc.HouseholdID, sc.UserID, id)

	return b, translate(err)
}

// DeleteBookmark removes the member's bookmark from one of the
// household's expenses.
func (s *Service) DeleteBookmark(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	return translate(s.store.DeleteBookmark(ctx, sc.HouseholdID, sc.UserID, id))
}

// SetOutside records what people outside the household had of one of its
// bills and paid back, and returns the bill: of a bill with items how
// much of each line, of one without the amount. That part isn't the
// household's spending; the items keep their categories. Errors are
// ErrOutsideNotAllowed and ErrOutsideInvalid.
func (s *Service) SetOutside(ctx context.Context, sc models.Scope, id pgtype.UUID, amount models.Amount, lines []models.OutsideLine) (models.Expense, error) {
	err := s.store.SetOutside(ctx, sc.HouseholdID, id, amount, lines)
	switch {
	case errors.Is(err, expensesrepo.ErrOutsideNotAllowed):
		return models.Expense{}, ErrOutsideNotAllowed
	case errors.Is(err, expensesrepo.ErrOutsideInvalid):
		return models.Expense{}, ErrOutsideInvalid
	case err != nil:
		return models.Expense{}, translate(err)
	}

	return s.Get(ctx, sc, id)
}

// ClearOutside makes all of one of the household's bills its own again,
// and returns it.
func (s *Service) ClearOutside(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Expense, error) {
	if err := s.store.ClearOutside(ctx, sc.HouseholdID, id); err != nil {
		return models.Expense{}, translate(err)
	}

	return s.Get(ctx, sc, id)
}

// DeleteSplit ends a bill's split: all of it is its owner's again.
func (s *Service) DeleteSplit(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	return translate(s.store.DeleteSplit(ctx, sc.HouseholdID, id))
}

// SetPlan makes one of the household's expenses, receipt or manual, paid
// by a plan, replacing any earlier one, and returns the expense. Each
// installment's Weight is the amount the user typed for it, or 0 to
// spread the total equally. A plan that doesn't fit is ErrPlanInvalid, a
// refund ErrPlanNotAllowed.
func (s *Service) SetPlan(ctx context.Context, sc models.Scope, id pgtype.UUID, p models.Plan) (models.Expense, error) {
	err := s.store.SetPlan(ctx, sc.HouseholdID, id, p)
	switch {
	case errors.Is(err, expensesrepo.ErrPlanInvalid):
		return models.Expense{}, ErrPlanInvalid
	case errors.Is(err, expensesrepo.ErrPlanNotAllowed):
		return models.Expense{}, ErrPlanNotAllowed
	case err != nil:
		return models.Expense{}, translate(err)
	}

	return s.Get(ctx, sc, id)
}

// DeletePlan ends an expense's plan: it counts as paid when it was
// issued again.
func (s *Service) DeletePlan(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	return translate(s.store.DeletePlan(ctx, sc.HouseholdID, id))
}

// SetUncashed marks installment n of an expense's plan as a cheque not
// yet cashed, or clears the mark, and returns the expense. An expense
// without such an installment is ErrNotFound.
func (s *Service) SetUncashed(ctx context.Context, sc models.Scope, id pgtype.UUID, n int, uncashed bool) (models.Expense, error) {
	if err := s.store.SetUncashed(ctx, sc.HouseholdID, id, n, uncashed); err != nil {
		return models.Expense{}, translate(err)
	}

	return s.Get(ctx, sc, id)
}

// Obligations lists the household's open installments, soonest first,
// and what is left to pay by currency; with a valid owner, only that
// member's parts.
func (s *Service) Obligations(ctx context.Context, sc models.Scope, owner pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error) {
	return s.store.Obligations(ctx, sc.HouseholdID, owner)
}

// notify tells e's owner the member added it for them or gave it to them,
// when they're someone else.
func (s *Service) notify(ctx context.Context, sc models.Scope, e models.Expense) {
	if s.Notifier != nil && e.OwnerID != sc.UserID {
		s.Notifier.ExpenseAssigned(ctx, e, sc.UserID)
	}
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
	f.ViewerID = sc.UserID
	list, totals, err := s.store.ListItems(ctx, sc.HouseholdID, f, limit, offset)
	if err != nil {
		return nil, models.Totals{}, err
	}

	return list, totals, s.convertSums(ctx, sc, &totals)
}

// GetItem returns one of the household's items with its expense's
// details.
func (s *Service) GetItem(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.ListedItem, error) {
	it, err := s.store.GetItem(ctx, sc.HouseholdID, id)

	return it, translate(err)
}

// PriceHistory returns what the household paid for the product that item
// id is, purchase by purchase; ErrNotFound when the item isn't theirs.
func (s *Service) PriceHistory(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.PriceHistory, error) {
	it, err := s.store.GetItem(ctx, sc.HouseholdID, id)
	if err != nil {
		return models.PriceHistory{}, translate(err)
	}

	list, err := s.store.Purchases(ctx, sc.HouseholdID, id)
	if err != nil {
		return models.PriceHistory{}, err
	}

	return models.PriceHistory{Item: it, ByBarcode: it.GTIN != "", Purchases: list}, nil
}

// manual prepares an expense entered by hand for storing: in the member's
// household, with no receipt fields. Without a valid OwnerID, a new
// expense is the member's and an update keeps the stored owner; the store
// sets the items' owner.
func manual(sc models.Scope, e models.Expense) models.Expense {
	e.HouseholdID, e.AddedBy = sc.HouseholdID, pgtype.UUID{}
	e.InvoiceNumber, e.URL, e.TaxID, e.Location = "", "", "", ""

	if e.Currency == "" {
		e.Currency = models.DefaultCurrency
	}

	e.Items = userCategories(e.Items)
	for i := range e.Items {
		e.Items[i].ExpenseID, e.Items[i].OwnerID, e.Items[i].HouseholdID = e.ID, e.OwnerID, sc.HouseholdID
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
	case errors.Is(err, expensesrepo.ErrNotMember):
		return ErrOwnerNotMember
	}

	return err
}
