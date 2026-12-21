// Package receipts imports Serbian fiscal receipts from their QR codes.
//
// Import decodes the QR link offline (invoice number, total, time) and
// records the expense right away; FetchItems, run as a background job,
// fetches the merchant and items from the Tax Administration portal.
// A receipt is stored as an expense; there is no separate receipt record.
package receipts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/verificationurl"
)

var (
	// ErrInvalidQR means the link is not a valid fiscal receipt link.
	ErrInvalidQR = errors.New("invalid fiscal receipt link")

	// ErrPortalUnavailable means the portal could not be reached; retry later.
	ErrPortalUnavailable = errors.New("tax administration portal unavailable")

	// ErrNotFound means the expense does not exist or belongs to someone
	// else.
	ErrNotFound = errors.New("expense not found")

	// ErrNotAReceipt means the expense was entered by hand and has no
	// receipt link to fetch.
	ErrNotAReceipt = errors.New("expense has no receipt link")

	// ErrNotAPurchase means the receipt records no purchase: a training,
	// pro forma or copy receipt.
	ErrNotAPurchase = errors.New("receipt is not a purchase")

	// ErrNotReady means the portal has the receipt but not its items yet,
	// which usually arrive within minutes; retry soon.
	ErrNotReady = errors.New("receipt items not on the tax administration portal yet")

	// ErrNoJournal means the portal has the receipt without its printed
	// text.
	ErrNoJournal = errors.New("receipt text not on the tax administration portal")
)

// Expenses records imported receipts; *services/expenses.Service
// implements it.
type Expenses interface {
	Create(ctx context.Context, s models.Scope, e models.Expense) (models.Expense, error)
	Get(ctx context.Context, s models.Scope, id pgtype.UUID) (models.Expense, error)
	ReplaceItems(ctx context.Context, s models.Scope, expenseID pgtype.UUID, items []models.Item) error
}

// Store records imported receipts, reads their links and stores fetched
// details; *repositories/expenses.Repository implements it.
type Store interface {
	// Insert fails with repositories/expenses.ErrDuplicateInvoice for an
	// invoice number the owner already has.
	Insert(ctx context.Context, s models.Scope, e models.Expense) error
	ReceiptState(ctx context.Context, householdID, id pgtype.UUID) (models.ReceiptState, error)
	ApplyReceipt(ctx context.Context, householdID, id pgtype.UUID, rc models.Receipt) error
	// SetJournal stores a fetched receipt's journal alone, its items
	// (and their categories) left as they are.
	SetJournal(ctx context.Context, householdID, id pgtype.UUID, journal string) error
}

// Fetcher checks receipt links and gets a receipt's details from the
// portal; *Portal implements it.
type Fetcher interface {
	CheckLink(link string) error
	Fetch(ctx context.Context, link string) (models.Receipt, error)
}

// Queue schedules fetching a receipt's details; *Jobs implements it.
type Queue interface {
	Enqueue(ref models.ReceiptRef) bool
}

// QueueFunc adapts a function to Queue.
type QueueFunc func(ref models.ReceiptRef) bool

// Enqueue implements Queue.
func (f QueueFunc) Enqueue(ref models.ReceiptRef) bool { return f(ref) }

// Categorizer sets items' categories automatically;
// *services/categorize.Classifier implements it.
type Categorizer interface {
	Apply(ctx context.Context, householdID pgtype.UUID, items []models.Item, shop models.Shop) ([]models.Item, error)
}

// Notifier tells a member that another imported a receipt for them;
// *services/notifications.Service implements it.
type Notifier interface {
	ExpenseAssigned(ctx context.Context, e models.Expense, actorID pgtype.UUID)
}

// Service imports receipts.
type Service struct {
	expenses    Expenses
	store       Store
	portal      Fetcher
	queue       Queue
	categorizer Categorizer
	logger      *slog.Logger
	// Notifier, when set, is told about receipts imported for another
	// member.
	Notifier Notifier
}

// New creates the service. queue may be nil: imported receipts are then
// left for the jobs' next sweep. categorizer may be nil: items are then
// stored uncategorized. logger may be nil.
func New(expenses Expenses, store Store, portal Fetcher, queue Queue, categorizer Categorizer, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	return &Service{expenses: expenses, store: store, portal: portal, queue: queue, categorizer: categorizer, logger: logger}
}

// Import records the expense for a QR link and queues fetching its
// merchant and items. Everything it stores comes from the link, decoded
// offline: the portal isn't contacted, so importing works while it's
// down. Until the details arrive the expense has no merchant ("") and no
// items.
//
// The expense is the member's, or with a valid ownerID another member's,
// who is then notified.
//
// Training, pro forma and copy receipts are refused with ErrNotAPurchase;
// a refund is recorded with a negative total. Errors are ErrInvalidQR,
// ErrNotAPurchase, repositories/expenses.ErrDuplicateInvoice when the
// household already imported the receipt, or
// repositories/expenses.ErrNotMember for an owner outside it.
func (s *Service) Import(ctx context.Context, sc models.Scope, link string, ownerID pgtype.UUID) (models.Expense, error) {
	if !ownerID.Valid {
		ownerID = sc.UserID
	}

	// Store, decode and later fetch the one canonical form of the link
	// (e.g. without an explicit :443), which CheckLink then accepts.
	canonical, err := verificationurl.Canonical(link)
	if err != nil {
		return models.Expense{}, fmt.Errorf("%w: %w", ErrInvalidQR, err)
	}

	link = canonical
	if err := s.portal.CheckLink(link); err != nil {
		return models.Expense{}, err
	}

	p, err := decodeLink(link)
	if err != nil {
		return models.Expense{}, err
	}

	if !purchase(p.InvoiceType) {
		return models.Expense{}, fmt.Errorf("%w: a %s receipt", ErrNotAPurchase, p.InvoiceType)
	}

	invoiceType := p.InvoiceType
	e := models.Expense{
		ID:            models.NewID(),
		OwnerID:       ownerID,
		AddedBy:       sc.UserID,
		HouseholdID:   sc.HouseholdID,
		InvoiceNumber: invoiceNumber(p),
		IssuedAt:      p.DateAndTime,
		Total:         receiptTotal(p),
		Currency:      models.DefaultCurrency,
		URL:           link,
		InvoiceType:   &invoiceType,
	}

	if err := s.store.Insert(ctx, sc, e); err != nil {
		return models.Expense{}, err
	}

	if s.queue != nil {
		// A full queue drops the job; the next sweep picks it up.
		s.queue.Enqueue(models.ReceiptRef{HouseholdID: sc.HouseholdID, ExpenseID: e.ID})
	}

	if s.Notifier != nil && ownerID != sc.UserID {
		s.Notifier.ExpenseAssigned(ctx, e, sc.UserID)
	}

	return e, nil
}

// categorize sets the items' categories automatically where it can. It
// never fails the fetch: on an error the items are stored uncategorized,
// and the next price list import's sweep categorizes them.
func (s *Service) categorize(ctx context.Context, householdID, expenseID pgtype.UUID, items []models.Item, shop models.Shop) []models.Item {
	if s.categorizer == nil {
		return items
	}

	done, err := s.categorizer.Apply(ctx, householdID, items, shop)
	if err != nil {
		s.logger.WarnContext(ctx, "categorizing receipt items; storing them uncategorized",
			slog.String("expense", expenseID.String()), slog.Any("error", err))

		return items
	}

	return done
}

// FetchItems fetches the receipt behind an expense's URL and stores its
// merchant, items and journal, with item names exactly as printed and
// categories set automatically where the price lists know the product.
// For a receipt with items but no journal (fetched before 1.6.0) it
// stores only the journal. Safe to run more than once.
//
// The link is decoded first, offline: one that doesn't decode is never
// sent to the portal. The portal's answer must then match the QR code's
// invoice number, total and time, or nothing is stored.
//
// A receipt the portal has without its items yet gets its merchant
// stored, so lists can name it, and ErrNotReady.
//
// Errors are ErrNotFound, ErrNotAReceipt, ErrInvalidQR or ErrInvalidReceipt
// (permanent); ErrReceiptNotFound or ErrNotReady (not on the portal yet:
// retry soon); or ErrPortalUnavailable (retry later).
func (s *Service) FetchItems(ctx context.Context, householdID, expenseID pgtype.UUID) error {
	st, err := s.state(ctx, householdID, expenseID)
	if err != nil {
		return err
	}

	if st.Fetched && st.Journal != nil {
		return nil
	}

	rc, err := s.fetch(ctx, st.Link)
	if err != nil {
		return err
	}

	if st.Fetched {
		return s.setJournal(ctx, householdID, expenseID, rc.Journal)
	}

	rc.Items = s.categorize(ctx, householdID, expenseID, rc.Items, models.Shop{TaxID: rc.TaxID, Name: rc.Merchant})

	err = s.store.ApplyReceipt(ctx, householdID, expenseID, rc)
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		// Deleted while the portal answered.
		return ErrNotFound
	case err != nil:
		return err
	case len(rc.Items) == 0:
		// The merchant is stored; the expense stays pending (it has no
		// items), so it's fetched again.
		return ErrNotReady
	}

	return nil
}

// Journal returns the receipt behind an expense as the till printed it,
// and the link its QR code holds. It's the journal stored with the items;
// one not stored yet (the jobs haven't caught up) is fetched from the
// portal, checked against the link's invoice number, total and time, and
// stored.
//
// Errors are ErrNotFound, ErrNotAReceipt, ErrInvalidQR, ErrInvalidReceipt,
// ErrReceiptNotFound, ErrNoJournal or ErrPortalUnavailable.
func (s *Service) Journal(ctx context.Context, householdID, expenseID pgtype.UUID) (journal, link string, err error) {
	st, err := s.state(ctx, householdID, expenseID)
	if err != nil {
		return "", "", err
	}

	if st.Journal != nil && *st.Journal != "" {
		return *st.Journal, st.Link, nil
	}

	rc, err := s.fetch(ctx, st.Link)
	if err != nil {
		return "", "", err
	}

	// Stored for next time when the items are; otherwise FetchItems
	// stores it with them.
	if st.Fetched {
		if err := s.setJournal(ctx, householdID, expenseID, rc.Journal); err != nil {
			return "", "", err
		}
	}

	if rc.Journal == "" {
		return "", "", ErrNoJournal
	}

	return rc.Journal, st.Link, nil
}

// state reads a receipt expense's stored details: ErrNotFound for an
// unknown expense, ErrNotAReceipt for one entered by hand.
func (s *Service) state(ctx context.Context, householdID, expenseID pgtype.UUID) (models.ReceiptState, error) {
	st, err := s.store.ReceiptState(ctx, householdID, expenseID)
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		return models.ReceiptState{}, ErrNotFound
	case err != nil:
		return models.ReceiptState{}, err
	case st.Link == "":
		return models.ReceiptState{}, ErrNotAReceipt
	}

	return st, nil
}

// fetch gets the receipt behind link from the portal. The link is decoded
// first, offline: one that doesn't decode is never sent. The answer must
// match the QR code's invoice number, total and time.
func (s *Service) fetch(ctx context.Context, link string) (models.Receipt, error) {
	payload, err := decodeLink(link)
	if err != nil {
		return models.Receipt{}, err
	}

	rc, err := s.portal.Fetch(ctx, link)
	if err != nil {
		return models.Receipt{}, err
	}

	if err := matchPayload(payload, rc); err != nil {
		return models.Receipt{}, err
	}

	return rc, nil
}

// setJournal stores a fetched receipt's journal alone.
func (s *Service) setJournal(ctx context.Context, householdID, expenseID pgtype.UUID, journal string) error {
	err := s.store.SetJournal(ctx, householdID, expenseID, journal)
	if errors.Is(err, repositories.ErrNotFound) {
		// Deleted while the portal answered.
		return ErrNotFound
	}

	return err
}
