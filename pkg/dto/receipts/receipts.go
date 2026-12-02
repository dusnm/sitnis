// Package receipts holds the API types for importing fiscal receipts.
package receipts

import (
	"net/url"

	"github.com/dusnm/sienna"

	"sitnis/pkg/verificationurl"
)

// VerificationHost is the Tax Administration host in receipt QR codes.
const VerificationHost = verificationurl.Host

// ImportRequest is the body of a receipt import: the link from the QR code.
// The response is the created expense (dto/expenses.Expense).
type ImportRequest struct {
	URL string `json:"url"`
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

	return v.Err()
}
