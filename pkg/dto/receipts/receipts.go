// Package receipts holds the API types for importing fiscal receipts.
package receipts

import (
	"net/url"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/verificationurl"
)

// VerificationHost is the Tax Administration host in receipt QR codes.
const VerificationHost = verificationurl.Host

// ImportRequest is the body of a receipt import: the link from the QR code.
// The response is the created expense (dto/expenses.Expense).
type ImportRequest struct {
	URL string `json:"url"`
	// OwnerID is the household member the expense is for, who is
	// notified; optional, the signed-in user by default.
	OwnerID string `json:"owner_id,omitempty" format:"uuid"`
}

// Validate implements sienna.Validator.
func (r ImportRequest) Validate() error {
	var v sienna.ValidationError

	// The same site with its default port (…gov.rs:443) is accepted;
	// the service stores the canonical form.
	link, err := verificationurl.Canonical(r.URL)
	switch {
	case r.URL == "":
		v.Add("/url", "is required")
	case err != nil:
		v.Add("/url", "must be a https://"+VerificationHost+" verification link")
	default:
		if u, _ := url.Parse(link); u.Query().Get("vl") == "" {
			v.Add("/url", "is missing the vl parameter")
		}
	}

	if _, err := dto.ParseID(r.OwnerID); err != nil {
		v.Add("/owner_id", "must be a UUID")
	}

	return v.Err()
}

// Journal is a fiscal receipt as the till printed it, in GET
// /api/v1/expenses/{id}/journal: to print a copy with its QR code.
type Journal struct {
	// Journal is the receipt's text, 40 columns a line, lines separated
	// by "\n"; Cyrillic as printed. The QR code isn't in it.
	Journal string `json:"journal" example:"============ ФИСКАЛНИ РАЧУН ============\n..."`
	// URL is the verification link the receipt's QR code holds.
	URL string `json:"url" example:"https://suf.purs.gov.rs/v/?vl=A1o4WENF..."`
} //	@name	ReceiptJournal
