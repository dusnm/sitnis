package receipts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/pricelists"
	"sitnis/pkg/services/httpclient"
	"sitnis/pkg/verificationurl"
)

// PortalHost is the Tax Administration's receipt verification host; the
// QR code on every fiscal receipt links to it.
const PortalHost = verificationurl.Host

var (
	// ErrReceiptNotFound means the portal doesn't know the receipt.
	ErrReceiptNotFound = errors.New("receipt not found on the tax administration portal")

	// ErrInvalidReceipt means the portal answered, but the receipt is
	// invalid or its data can't be used.
	ErrInvalidReceipt = errors.New("invalid receipt data from the tax administration portal")
)

// Portal fetches receipt details from the Tax Administration portal. The
// verification page answers with JSON when asked for it.
type Portal struct {
	client httpclient.Client
	// host is the only host Portal requests, so a link stored by a user
	// can never make the server fetch anything else (SSRF).
	host   string
	scheme string
}

// forgetter drops one cached answer; *httpclient.Cached implements it.
type forgetter interface {
	Forget(url string, header http.Header)
}

// NewPortal creates a fetcher using client. A cached client suits it:
// receipts don't change once issued. Answers that aren't final yet (no
// such receipt, or one without its items) are dropped from a cache that
// can forget, so retrying asks the portal again.
func NewPortal(client httpclient.Client) *Portal {
	return &Portal{client: client, host: PortalHost, scheme: "https"}
}

// CheckLink reports whether link is a receipt verification link on the
// portal: https://suf.purs.gov.rs/v/?vl=…
func (p *Portal) CheckLink(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != p.scheme || u.Host != p.host || u.User != nil ||
		u.Path != "/v/" || u.Query().Get("vl") == "" {
		return ErrInvalidQR
	}

	return nil
}

// portalReceipt is the part of the portal's JSON that sitnis uses. Numbers
// are kept as written (json.Number) so amounts convert exactly.
type portalReceipt struct {
	IsValid        bool `json:"isValid"`
	InvoiceRequest struct {
		TaxID           string `json:"taxId"`
		BusinessName    string `json:"businessName"`
		LocationName    string `json:"locationName"`
		TransactionType int    `json:"transactionType"`
		Payments        []struct {
			PaymentType int         `json:"paymentType"`
			Amount      json.Number `json:"amount"`
		} `json:"payments"`
		Items []struct {
			Name       string      `json:"name"`
			Quantity   json.Number `json:"quantity"`
			UnitPrice  json.Number `json:"unitPrice"`
			TotalPrice json.Number `json:"totalPrice"`
			GTIN       looseString `json:"gtin"`
		} `json:"items"`
	} `json:"invoiceRequest"`
	InvoiceResult struct {
		TotalAmount   json.Number `json:"totalAmount"`
		InvoiceNumber string      `json:"invoiceNumber"`
		SDCTime       time.Time   `json:"sdcTime"`
	} `json:"invoiceResult"`
	// Journal is the receipt's text as the till printed it, 40 columns,
	// lines ending in "\r\n".
	Journal string `json:"journal"`
}

// transactionRefund marks a refund receipt (0 is a sale).
const transactionRefund = 1

// paymentTypes maps the portal's payment codes to how a receipt was paid.
// Cash (1), card (2) and transfer (4) are seen on real receipts; the
// others follow the ESIR specification. An unknown code counts as other.
var paymentTypes = map[int]string{
	0: models.PaymentOther,
	1: models.PaymentCash,
	2: models.PaymentCard,
	3: models.PaymentCheque,
	4: models.PaymentTransfer,
	5: models.PaymentVoucher,
	6: models.PaymentInstant,
}

// Fetch gets a receipt's details. A receipt the portal has but whose
// items it hasn't received yet comes back with no items. Errors are
// ErrInvalidQR (not a portal link), ErrReceiptNotFound (often not on the
// portal yet), ErrInvalidReceipt (worth no retry), or ErrPortalUnavailable
// (retry later).
func (p *Portal) Fetch(ctx context.Context, link string) (models.Receipt, error) {
	if err := p.CheckLink(link); err != nil {
		return models.Receipt{}, err
	}

	var r portalReceipt
	if err := p.client.GetJSON(ctx, link, nil, &r); err != nil {
		err = classify(err)
		if errors.Is(err, ErrReceiptNotFound) {
			p.forget(link)
		}

		return models.Receipt{}, err
	}

	rc, err := r.toModel()
	if err == nil && len(rc.Items) == 0 {
		p.forget(link)
	}

	return rc, err
}

// forget drops the cached answer for link, when the client caches.
func (p *Portal) forget(link string) {
	if f, ok := p.client.(forgetter); ok {
		f.Forget(link, nil)
	}
}

// classify maps client errors to the service's: transient ones become
// ErrPortalUnavailable, a 404 ErrReceiptNotFound, the rest ErrInvalidReceipt.
func classify(err error) error {
	var status *httpclient.StatusError
	switch {
	case errors.Is(err, httpclient.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%w: %w", ErrPortalUnavailable, err)
	case errors.As(err, &status) && (status.StatusCode == http.StatusNotFound || status.StatusCode == http.StatusGone):
		return fmt.Errorf("%w: %w", ErrReceiptNotFound, err)
	case errors.As(err, &status) && (status.StatusCode >= 500 || status.StatusCode == http.StatusTooManyRequests):
		return fmt.Errorf("%w: %w", ErrPortalUnavailable, err)
	}

	return fmt.Errorf("%w: %w", ErrInvalidReceipt, err)
}

func (r portalReceipt) toModel() (models.Receipt, error) {
	if !r.IsValid {
		return models.Receipt{}, fmt.Errorf("%w: the portal marks it invalid", ErrInvalidReceipt)
	}

	sign := int64(1)
	if r.InvoiceRequest.TransactionType == transactionRefund {
		sign = -1
	}

	total, err := minorUnits(r.InvoiceResult.TotalAmount, 2)
	if err != nil {
		return models.Receipt{}, fmt.Errorf("%w: total: %w", ErrInvalidReceipt, err)
	}

	out := models.Receipt{
		InvoiceNumber: r.InvoiceResult.InvoiceNumber,
		IssuedAt:      r.InvoiceResult.SDCTime,
		Total:         models.Amount(sign * total),
		TaxID:         strings.TrimSpace(r.InvoiceRequest.TaxID),
		Merchant:      strings.TrimSpace(r.InvoiceRequest.BusinessName),
		Location:      strings.TrimSpace(r.InvoiceRequest.LocationName),
		Journal:       strings.TrimRight(strings.ReplaceAll(r.Journal, "\r\n", "\n"), "\n"),
	}

	if out.Merchant == "" || out.InvoiceNumber == "" || out.IssuedAt.IsZero() {
		return models.Receipt{}, fmt.Errorf("%w: missing merchant, invoice number or time", ErrInvalidReceipt)
	}

	out.PaymentMethods = r.paymentMethods()

	lines := make([]line, 0, len(r.InvoiceRequest.Items))
	for i, it := range r.InvoiceRequest.Items {
		qty, err := minorUnits(it.Quantity, 3)
		if err != nil || qty == 0 {
			return models.Receipt{}, fmt.Errorf("%w: item %d quantity %q", ErrInvalidReceipt, i, it.Quantity)
		}

		itemTotal, err := minorUnits(it.TotalPrice, 2)
		if err != nil {
			return models.Receipt{}, fmt.Errorf("%w: item %d total: %w", ErrInvalidReceipt, i, err)
		}

		// Matching voided lines only; a line without a readable unit
		// price simply matches nothing.
		unit, _ := minorUnits(it.UnitPrice, 2)

		// Names are kept exactly as printed, leading spaces and all.
		if strings.TrimSpace(it.Name) == "" {
			return models.Receipt{}, fmt.Errorf("%w: item %d has no name", ErrInvalidReceipt, i)
		}

		// An invalid or store-internal barcode is dropped.
		gtin, _ := pricelists.NormalizeGTIN(strings.TrimSpace(string(it.GTIN)))

		lines = append(lines, line{name: it.Name, gtin: gtin, unit: unit, qty: qty, total: itemTotal})
	}

	for _, l := range cancelVoids(lines) {
		out.Items = append(out.Items, models.Item{
			Name:     l.name,
			Quantity: models.Quantity(l.qty),
			Total:    models.Amount(sign * l.total),
			GTIN:     l.gtin,
		})
	}

	return out, nil
}

// line is one item of a receipt as the portal lists it: quantity in
// thousandths and totals in minor units, both signed.
type line struct {
	name  string
	gtin  string
	unit  int64
	qty   int64
	total int64
}

// cancelVoids nets out lines a till voided on the receipt itself: a line
// with a negative quantity takes back that much of other lines with the
// same name and unit price, wherever they are, and a line taken back
// entirely is dropped. What can't be matched stays, as a positive
// quantity with a negative total, the way a refund's items are kept.
// Every quantity it returns is positive.
func cancelVoids(lines []line) []line {
	for i := range lines {
		if lines[i].qty >= 0 {
			continue
		}

		qty, total := -lines[i].qty, -lines[i].total
		for j := range lines {
			if qty == 0 {
				break
			}

			l := &lines[j]
			if l.qty <= 0 || l.name != lines[i].name || l.unit != lines[i].unit {
				continue
			}

			take := min(l.qty, qty)
			t := total
			if take < qty {
				t = total * take / qty
			}

			l.qty -= take
			l.total -= t
			qty -= take
			total -= t
		}

		lines[i].qty, lines[i].total = qty, -total
	}

	out := lines[:0]
	for _, l := range lines {
		if l.qty != 0 {
			out = append(out, l)
		}
	}

	return out
}

// paymentMethods lists how the receipt was paid, each method once, in
// the receipt's order. Payments of zero (a till may print "Gotovina:
// 0,00" next to the card) and unreadable amounts are left out.
func (r portalReceipt) paymentMethods() []string {
	var out []string
	for _, p := range r.InvoiceRequest.Payments {
		amount, err := minorUnits(p.Amount, 2)
		if err != nil || amount == 0 {
			continue
		}

		m, ok := paymentTypes[p.PaymentType]
		if !ok {
			m = models.PaymentOther
		}

		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}

	return out
}

// looseString reads a JSON string or number as text: barcodes may come
// either way.
type looseString string

func (l *looseString) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*l = ""
		return nil
	}

	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*l = looseString(s)
		return nil
	}

	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}

	*l = looseString(n.String())

	return nil
}

// minorUnits converts a decimal such as "450.0" or "1.234" to an integer
// count of 10^-scale units (45000 para, 1234 thousandths), rounding half
// away from zero beyond scale. It works on the decimal text, so no
// precision is lost to floating point.
func minorUnits(n json.Number, scale int) (int64, error) {
	r, ok := new(big.Rat).SetString(string(n))
	if !ok {
		return 0, fmt.Errorf("%q is not a number", string(n))
	}

	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)))

	// Round half away from zero: add or subtract 1/2, then truncate.
	half := big.NewRat(1, 2)
	if r.Sign() < 0 {
		r.Sub(r, half)
	} else {
		r.Add(r, half)
	}

	i := new(big.Int).Quo(r.Num(), r.Denom())
	if !i.IsInt64() {
		return 0, fmt.Errorf("%q is out of range", string(n))
	}

	return i.Int64(), nil
}
