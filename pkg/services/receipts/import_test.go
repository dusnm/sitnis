package receipts

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	expensesrepo "sitnis/pkg/repositories/expenses"
)

// queueSpy records what Import queues.
type queueSpy []models.ReceiptRef

func (q *queueSpy) Enqueue(ref models.ReceiptRef) bool {
	*q = append(*q, ref)
	return true
}

func TestImport(t *testing.T) {
	p := validPayload()
	store, portal, queue := &fakeStore{}, &fakePortal{}, &queueSpy{}
	owner := models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}

	e, err := New(nil, store, portal, queue, nil, nil).Import(t.Context(), owner, p.link(), pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}

	if e.InvoiceNumber != "AB12CD34-EF56GH78-42" || e.Total != 45000 || e.Currency != "RSD" ||
		!e.IssuedAt.Equal(p.issuedAt) || e.URL != p.link() || e.OwnerID != owner.UserID || e.HouseholdID != owner.HouseholdID || !e.ID.Valid ||
		e.Merchant != "" || len(e.Items) != 0 {
		t.Fatalf("expense %+v", e)
	}

	if len(store.inserted) != 1 || store.inserted[0].ID != e.ID {
		t.Fatalf("inserted %+v", store.inserted)
	}

	// The invoice type is stored from the QR code; how it was paid comes
	// with the details.
	if it := store.inserted[0].InvoiceType; it == nil || *it != models.VPInvoiceNormal || store.inserted[0].PaymentMethods != nil {
		t.Fatalf("invoice type %v, paid by %v", it, store.inserted[0].PaymentMethods)
	}

	if len(*queue) != 1 || (*queue)[0] != (models.ReceiptRef{HouseholdID: owner.HouseholdID, ExpenseID: e.ID}) {
		t.Fatalf("queued %+v", *queue)
	}

	// Decoded offline: the portal is never asked.
	if portal.calls != 0 {
		t.Fatalf("portal called %d times", portal.calls)
	}
}

// notifier records the expenses it was told about.
type notifier []models.Expense

func (n *notifier) ExpenseAssigned(_ context.Context, e models.Expense, _ pgtype.UUID) {
	*n = append(*n, e)
}

func TestImportForAnotherMember(t *testing.T) {
	p := validPayload()
	store, told := &fakeStore{}, &notifier{}
	scanner := models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}
	member := models.NewID()

	svc := New(nil, store, &fakePortal{}, nil, nil, nil)
	svc.Notifier = told

	e, err := svc.Import(t.Context(), scanner, p.link(), member)
	if err != nil {
		t.Fatal(err)
	}

	if e.OwnerID != member || e.AddedBy != scanner.UserID || store.inserted[0].OwnerID != member {
		t.Fatalf("expense %+v", e)
	}

	if len(*told) != 1 || (*told)[0].ID != e.ID {
		t.Fatalf("told %+v", *told)
	}

	// Your own: nobody is told.
	if _, err := svc.Import(t.Context(), scanner, p.link(), scanner.UserID); err != nil || len(*told) != 1 {
		t.Fatalf("own receipt: %v, told %d", err, len(*told))
	}

	// The store refuses an owner outside the household; nobody is told.
	store.insertErr = expensesrepo.ErrNotMember
	if _, err := svc.Import(t.Context(), scanner, p.link(), models.NewID()); !errors.Is(err, expensesrepo.ErrNotMember) || len(*told) != 1 {
		t.Fatalf("non-member: %v, told %d", err, len(*told))
	}
}

// Some issuers (Maxi) print the default port; the link is stored without it.
func TestImportDefaultPort(t *testing.T) {
	p := validPayload()
	store := &fakeStore{}
	withPort := strings.Replace(p.link(), PortalHost+"/", PortalHost+":443/", 1)

	e, err := New(nil, store, &fakePortal{}, &queueSpy{}, nil, nil).Import(t.Context(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}, withPort, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}

	if e.URL != p.link() || len(store.inserted) != 1 || store.inserted[0].URL != p.link() {
		t.Fatalf("stored %q, want %q", e.URL, p.link())
	}
}

func TestImportTotals(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*testPayload)
		want   models.Amount
	}{
		"refund is negative":    {func(p *testPayload) { p.transactionType = models.VPTransactionRefund }, -45000},
		"advance is a purchase": {func(p *testPayload) { p.invoiceType = models.VPInvoiceAdvance }, 45000},
		"sub-para rounds up":    {func(p *testPayload) { p.totalAmount = 4500050 }, 45001},
		"sub-para rounds down":  {func(p *testPayload) { p.totalAmount = 4500049 }, 45000},
		"largest total":         {func(p *testPayload) { p.totalAmount = math.MaxUint64 }, 184467440737095516},
	} {
		t.Run(name, func(t *testing.T) {
			p := validPayload()
			c.change(&p)

			e, err := New(nil, &fakeStore{}, &fakePortal{}, nil, nil, nil).Import(t.Context(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}, p.link(), pgtype.UUID{})
			if err != nil || e.Total != c.want {
				t.Fatalf("total %d, %v; want %d", e.Total, err, c.want)
			}

			if e.InvoiceType == nil || *e.InvoiceType != p.invoiceType {
				t.Fatalf("invoice type %v; want %s", e.InvoiceType, p.invoiceType)
			}
		})
	}
}

func TestImportRefuses(t *testing.T) {
	withType := func(it models.VPInvoiceType) string {
		p := validPayload()
		p.invoiceType = it
		return p.link()
	}

	bad := validPayload()
	bad.badChecksum = true

	for name, c := range map[string]struct {
		link      string
		insertErr error
		want      error
	}{
		"other port":   {link: strings.Replace(validPayload().link(), PortalHost+"/", PortalHost+":8443/", 1), want: ErrInvalidQR},
		"other host":   {link: "https://example.com/v/?vl=" + validPayload().link()[len("https://"+PortalHost+"/v/?vl="):], want: ErrInvalidQR},
		"bad checksum": {link: bad.link(), want: ErrInvalidQR},
		"training":     {link: withType(models.VPInvoiceTraining), want: ErrNotAPurchase},
		"pro forma":    {link: withType(models.VPInvoiceProForma), want: ErrNotAPurchase},
		"copy":         {link: withType(models.VPInvoiceCopy), want: ErrNotAPurchase},
		"duplicate":    {link: validPayload().link(), insertErr: expensesrepo.ErrDuplicateInvoice, want: expensesrepo.ErrDuplicateInvoice},
	} {
		t.Run(name, func(t *testing.T) {
			store, queue := &fakeStore{insertErr: c.insertErr}, &queueSpy{}

			_, err := New(nil, store, &fakePortal{}, queue, nil, nil).Import(t.Context(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}, c.link, pgtype.UUID{})
			if !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}

			if len(store.inserted) != 0 || len(*queue) != 0 {
				t.Fatalf("inserted %d, queued %d", len(store.inserted), len(*queue))
			}
		})
	}
}
