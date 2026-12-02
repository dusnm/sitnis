// Package verificationurl decodes the binary payload (the "vl" query
// parameter) of a fiscal receipt's verification URL, the link in its QR
// code: https://suf.purs.gov.rs/v/?vl=…
//
// The format is specified by the Tax Administration in "Create
// Verification URL":
// https://tap.suf.purs.gov.rs/help/view/1920647237/Create-Verification-URL/en-US
//
// The payload itself is decoded by models.NewVerificationPayload; this
// package gets it out of the link.
package verificationurl

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"sitnis/pkg/models"
)

// Host is the Tax Administration's receipt verification host.
const Host = "suf.purs.gov.rs"

var (
	// ErrInvalidURL means the link can't be parsed as a URL.
	ErrInvalidURL = errors.New("verification URL: not a URL")

	// ErrNoPayload means the link has no "vl" query parameter.
	ErrNoPayload = errors.New("verification URL: no vl parameter")

	// ErrEncoding means the "vl" parameter isn't standard, padded base64.
	ErrEncoding = errors.New("verification URL: vl is not base64")

	// ErrNotPortal means the link isn't on https://suf.purs.gov.rs.
	ErrNotPortal = errors.New("verification URL: not the Tax Administration's portal")
)

// Canonical returns a verification link in its one canonical form, the
// same site written the way the portal itself writes it: https, the host
// in lowercase and without a port. Some issuers print the default port
// (https://suf.purs.gov.rs:443/v/?vl=…), which is the same origin, so it
// is accepted and dropped; any other port, user info or scheme is
// ErrNotPortal. The path and query are kept exactly as written.
func Canonical(link string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}

	// url.Parse lowercases the scheme.
	if u.Scheme != "https" || u.User != nil || u.Opaque != "" ||
		!strings.EqualFold(u.Hostname(), Host) || (u.Port() != "" && u.Port() != "443") {
		return "", ErrNotPortal
	}

	u.Host = Host

	return u.String(), nil
}

// Decode extracts the "vl" parameter from a verification URL, decodes its
// base64 and returns the payload. It checks the payload, not the link's
// host: use the receipts portal's CheckLink before fetching anything.
//
// Errors are ErrInvalidURL, ErrNoPayload or ErrEncoding, or one of the
// models.ErrVP… errors for a payload that isn't well formed.
func Decode(link string) (models.VerificationPayload, error) {
	u, err := url.Parse(link)
	if err != nil {
		return models.VerificationPayload{}, fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}

	// The format is standard base64 with padding, percent-encoded for
	// the URL; Query undoes the percent-encoding.
	vl := u.Query().Get("vl")
	if vl == "" {
		return models.VerificationPayload{}, ErrNoPayload
	}

	raw, err := base64.StdEncoding.DecodeString(vl)
	if err != nil {
		return models.VerificationPayload{}, fmt.Errorf("%w: %w", ErrEncoding, err)
	}

	return models.NewVerificationPayload(raw)
}
