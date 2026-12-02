package receipts

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// testPayload builds a synthetic verification link (no real receipt data)
// and the portal answer that matches it.
type testPayload struct {
	requestedBy, signedBy string
	totalCounter          uint32
	totalAmount           uint64 // × 10000
	issuedAt              time.Time
	invoiceType           models.VPInvoiceType
	transactionType       models.VPTransactionType
	badChecksum           bool
}

func validPayload() testPayload {
	return testPayload{
		requestedBy:  "AB12CD34",
		signedBy:     "EF56GH78",
		totalCounter: 42,
		totalAmount:  4500000, // 450.00
		issuedAt:     time.Date(2026, 11, 25, 18, 30, 52, 123_000_000, time.UTC),
	}
}

func (p testPayload) link() string {
	b := []byte{3}
	b = append(b, p.requestedBy...)
	b = append(b, p.signedBy...)
	b = binary.LittleEndian.AppendUint32(b, p.totalCounter)
	b = binary.LittleEndian.AppendUint32(b, p.totalCounter)
	b = binary.LittleEndian.AppendUint64(b, p.totalAmount)
	b = binary.BigEndian.AppendUint64(b, uint64(p.issuedAt.UnixMilli()))
	b = append(b, byte(p.invoiceType), byte(p.transactionType), 0)
	b = append(b, bytes.Repeat([]byte{0xEE}, 256)...)
	b = append(b, bytes.Repeat([]byte{0x5A}, 256)...)

	sum := md5.Sum(b)
	if p.badChecksum {
		sum[0] ^= 0xFF
	}

	b = append(b, sum[:]...)

	return "https://" + PortalHost + "/v/?vl=" + url.QueryEscape(base64.StdEncoding.EncodeToString(b))
}

// receipt is the portal's matching answer.
func (p testPayload) receipt() models.Receipt {
	total := models.Amount((p.totalAmount + 50) / 100)
	if p.transactionType == models.VPTransactionRefund {
		total = -total
	}

	return models.Receipt{
		InvoiceNumber: "AB12CD34-EF56GH78-42",
		IssuedAt:      p.issuedAt,
		Total:         total,
		Merchant:      "P",
		Items:         []models.Item{{Name: "x", Quantity: 1000, Total: total}},
	}
}

func TestFetchItemsRejectsUndecodableLinks(t *testing.T) {
	bad := validPayload()
	bad.badChecksum = true

	for name, link := range map[string]string{
		"truncated payload": "https://" + PortalHost + "/v/?vl=A1o4WENFV0JCWjhY",
		"not base64":        "https://" + PortalHost + "/v/?vl=%25%25%25",
		"bad checksum":      bad.link(),
	} {
		t.Run(name, func(t *testing.T) {
			store, portal := &fakeStore{link: link}, &fakePortal{rc: validPayload().receipt()}

			err := New(nil, store, portal, nil, nil, nil).FetchItems(t.Context(), models.NewID(), models.NewID())
			if !errors.Is(err, ErrInvalidQR) {
				t.Fatalf("error %v, want ErrInvalidQR", err)
			}

			if portal.calls != 0 || store.applied != nil {
				t.Fatalf("portal called %d times, applied %+v", portal.calls, store.applied)
			}
		})
	}
}

func TestFetchItemsMatchesPayload(t *testing.T) {
	cases := map[string]struct {
		payload func(*testPayload)
		answer  func(*models.Receipt)
		want    error
	}{
		"match":                 {},
		"time printed in CET":   {answer: func(r *models.Receipt) { r.IssuedAt = r.IssuedAt.In(time.FixedZone("CET", 3600)) }},
		"time without millis":   {answer: func(r *models.Receipt) { r.IssuedAt = r.IssuedAt.Truncate(time.Second) }},
		"refund":                {payload: func(p *testPayload) { p.transactionType = models.VPTransactionRefund }},
		"sub-para total rounds": {payload: func(p *testPayload) { p.totalAmount = 4500050 }}, // 450.005 → 450.01
		"other invoice number": {
			answer: func(r *models.Receipt) { r.InvoiceNumber = "AB12CD34-EF56GH78-43" },
			want:   ErrInvalidReceipt,
		},
		"other total": {
			answer: func(r *models.Receipt) { r.Total++ },
			want:   ErrInvalidReceipt,
		},
		"refund answered as a sale": {
			payload: func(p *testPayload) { p.transactionType = models.VPTransactionRefund },
			answer:  func(r *models.Receipt) { r.Total = -r.Total },
			want:    ErrInvalidReceipt,
		},
		"other time": {
			answer: func(r *models.Receipt) { r.IssuedAt = r.IssuedAt.Add(2 * time.Second) },
			want:   ErrInvalidReceipt,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := validPayload()
			if c.payload != nil {
				c.payload(&p)
			}

			rc := p.receipt()
			if c.answer != nil {
				c.answer(&rc)
			}

			store, portal := &fakeStore{link: p.link()}, &fakePortal{rc: rc}

			err := New(nil, store, portal, nil, nil, nil).FetchItems(t.Context(), models.NewID(), models.NewID())
			if !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}

			if (store.applied != nil) != (c.want == nil) {
				t.Fatalf("applied %+v with error %v", store.applied, err)
			}
		})
	}
}

// fakeCategorizer puts every item in one category, or fails.
type fakeCategorizer struct {
	category pgtype.UUID
	err      error
}

func (f fakeCategorizer) Apply(_ context.Context, _ pgtype.UUID, items []models.Item, _ models.Shop) ([]models.Item, error) {
	if f.err != nil {
		return nil, f.err
	}

	out := make([]models.Item, len(items))
	for i, it := range items {
		it.CategoryID, it.CategorySource = f.category, models.CategoryByPriceList
		out[i] = it
	}

	return out, nil
}

// Fetched items are categorized before they're stored; a categorizer
// error stores them uncategorized rather than failing the job.
func TestFetchItemsCategorizes(t *testing.T) {
	p := validPayload()
	category := models.NewID()

	store := &fakeStore{link: p.link()}
	err := New(nil, store, &fakePortal{rc: p.receipt()}, nil, fakeCategorizer{category: category}, nil).
		FetchItems(t.Context(), models.NewID(), models.NewID())
	if err != nil || store.applied.Items[0].CategoryID != category || store.applied.Items[0].CategorySource != models.CategoryByPriceList {
		t.Fatalf("applied %+v, %v", store.applied, err)
	}

	store = &fakeStore{link: p.link()}
	err = New(nil, store, &fakePortal{rc: p.receipt()}, nil, fakeCategorizer{err: errors.New("down")}, nil).
		FetchItems(t.Context(), models.NewID(), models.NewID())
	if err != nil || store.applied == nil || store.applied.Items[0].CategoryID.Valid {
		t.Fatalf("with a failing categorizer: applied %+v, %v", store.applied, err)
	}
}
