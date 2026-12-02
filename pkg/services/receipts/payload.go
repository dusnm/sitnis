package receipts

import (
	"fmt"
	"strings"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/verificationurl"
)

// issuedAtTolerance absorbs the portal printing the receipt's time with
// less precision than the payload's milliseconds.
const issuedAtTolerance = time.Second

// decodeLink decodes a stored receipt link offline. A link that doesn't
// decode, or whose checksum doesn't match, is ErrInvalidQR: the portal is
// never asked about it.
func decodeLink(link string) (models.VerificationPayload, error) {
	p, err := verificationurl.Decode(link)
	if err != nil {
		return models.VerificationPayload{}, fmt.Errorf("%w: %w", ErrInvalidQR, err)
	}

	if !p.Checksum.Valid {
		return models.VerificationPayload{}, fmt.Errorf("%w: checksum mismatch", ErrInvalidQR)
	}

	return p, nil
}

// invoiceNumber is the payload's invoice number as the portal and the
// printed receipt show it: requestedBy-signedBy-totalCounter.
func invoiceNumber(p models.VerificationPayload) string {
	return fmt.Sprintf("%s-%s-%d", p.RequestedBy, p.SignedBy, p.TotalCounter)
}

// matchPayload checks the portal's answer against the QR code's payload:
// the same invoice number, total and time. A mismatch is ErrInvalidReceipt,
// so nothing is stored.
func matchPayload(p models.VerificationPayload, rc models.Receipt) error {
	var diffs []string

	if want := invoiceNumber(p); rc.InvoiceNumber != want {
		diffs = append(diffs, fmt.Sprintf("invoice number %q, QR code %q", rc.InvoiceNumber, want))
	}

	if want := receiptTotal(p); rc.Total != want {
		diffs = append(diffs, fmt.Sprintf("total %s, QR code %s (%s)", rc.Total, want, p.TransactionType))
	}

	if d := rc.IssuedAt.Sub(p.DateAndTime).Abs(); d > issuedAtTolerance {
		diffs = append(diffs, fmt.Sprintf("issued %s, QR code %s", rc.IssuedAt.UTC().Format(time.RFC3339), p.DateAndTime.Format(time.RFC3339)))
	}

	if len(diffs) > 0 {
		return fmt.Errorf("%w: the portal's answer doesn't match the QR code: %s", ErrInvalidReceipt, strings.Join(diffs, "; "))
	}

	return nil
}

// purchase reports whether a receipt of this type records money spent:
// a normal or advance receipt. Training and pro forma receipts record no
// payment, and a copy repeats a receipt the buyer already has.
func purchase(t models.VPInvoiceType) bool {
	return t == models.VPInvoiceNormal || t == models.VPInvoiceAdvance
}

// receiptTotal is the payload's total in para, rounded half away from
// zero as the portal's amounts are, and negative for a refund. The
// payload counts 1/10000 RSD and is never negative; any uint64 over 100
// fits an int64.
func receiptTotal(p models.VerificationPayload) models.Amount {
	para := p.TotalAmount / 100
	if p.TotalAmount%100 >= 50 {
		para++
	}

	if p.TransactionType == models.VPTransactionRefund {
		return -models.Amount(para)
	}

	return models.Amount(para)
}
