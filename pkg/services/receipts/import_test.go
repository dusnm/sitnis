package receipts

import (
	"errors"
	"math"
	"strings"
	"testing"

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

	e, err := New(nil, store, portal, queue, nil, nil).Import(t.Context(), owner, p.link())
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

	if len(*queue) != 1 || (*queue)[0] != (models.ReceiptRef{HouseholdID: owner.HouseholdID, ExpenseID: e.ID}) {
		t.Fatalf("queued %+v", *queue)
	}

	// Decoded offline: the portal is never asked.
	if portal.calls != 0 {
		t.Fatalf("portal called %d times", portal.calls)
	}
}

// Some issuers (Maxi) print the default port; the link is stored without it.
func TestImportDefaultPort(t *testing.T) {
	p := validPayload()
	store := &fakeStore{}
	withPort := strings.Replace(p.link(), PortalHost+"/", PortalHost+":443/", 1)

	e, err := New(nil, store, &fakePortal{}, &queueSpy{}, nil, nil).Import(t.Context(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}, withPort)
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

			e, err := New(nil, &fakeStore{}, &fakePortal{}, nil, nil, nil).Import(t.Context(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}, p.link())
			if err != nil || e.Total != c.want {
				t.Fatalf("total %d, %v; want %d", e.Total, err, c.want)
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

			_, err := New(nil, store, &fakePortal{}, queue, nil, nil).Import(t.Context(), models.Scope{UserID: models.NewID(), HouseholdID: models.NewID()}, c.link)
			if !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}

			if len(store.inserted) != 0 || len(*queue) != 0 {
				t.Fatalf("inserted %d, queued %d", len(store.inserted), len(*queue))
			}
		})
	}
}
