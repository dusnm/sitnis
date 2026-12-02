package shops

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"sitnis/pkg/productname"
)

// RegisterURL is APR's open data API for registered companies: every
// company with its registered activity, updated monthly.
const RegisterURL = "https://openapi.apr.gov.rs/api/opendata/companies"

// ErrNotRegister means the file isn't the register's JSON.
var ErrNotRegister = errors.New("not the APR company register")

// Company is one registered company.
type Company struct {
	// MB is the registration number (matični broj).
	MB           string
	Name         string
	Municipality string
	// Activity is the registered activity, a KD2025 code.
	Activity string
}

// record is one company in the register's JSON.
type record struct {
	PoslovnoIme     string
	NazivOpstine    string
	NazivStatus     string
	SifraDelatnosti string
}

// ParseRegister reads the register's JSON ({"DatumPreseka": "...",
// "Podaci": {"<MB>": {...}, ...}}), entry by entry, and calls fn for each
// active company. It returns the register's date.
func ParseRegister(r io.Reader, fn func(Company) error) (string, error) {
	dec := json.NewDecoder(r)

	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return "", ErrNotRegister
	}

	date, sawData := "", false
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return date, err
		}

		switch t {
		case "DatumPreseka":
			if err := dec.Decode(&date); err != nil {
				return date, fmt.Errorf("%w: %w", ErrNotRegister, err)
			}
		case "Podaci":
			sawData = true
			if err := parseCompanies(dec, fn); err != nil {
				return date, err
			}
		default:
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return date, err
			}
		}
	}

	if !sawData {
		return date, ErrNotRegister
	}

	return date, nil
}

func parseCompanies(dec *json.Decoder, fn func(Company) error) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return ErrNotRegister
	}

	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}

		mb, ok := t.(string)
		if !ok {
			return ErrNotRegister
		}

		var rec record
		if err := dec.Decode(&rec); err != nil {
			return fmt.Errorf("company %s: %w", mb, err)
		}

		if productname.Normalize(rec.NazivStatus).Key != "aktivan" || rec.PoslovnoIme == "" {
			continue
		}

		if err := fn(Company{MB: mb, Name: rec.PoslovnoIme, Municipality: rec.NazivOpstine, Activity: rec.SifraDelatnosti}); err != nil {
			return err
		}
	}

	_, err := dec.Token() // the closing }

	return err
}
