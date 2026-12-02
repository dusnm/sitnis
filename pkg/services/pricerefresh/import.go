// Package pricerefresh imports the retail chains' price lists into the
// products used to categorize items, daily, straight from the chains'
// servers (Refresher, Scheduler).
package pricerefresh

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"

	"sitnis/pkg/pricelists"
	"sitnis/pkg/productname"
	"sitnis/pkg/repositories/products"
)

// Products replaces a source's products;
// *repositories/products.Repository implements it.
type Products interface {
	ReplaceSource(ctx context.Context, source string, list []products.Product) error
}

// Report describes one parsed price list.
type Report struct {
	// Rows and Skipped are the file's data rows and those without a
	// valid category or name.
	Rows, Skipped int
	// Products are the distinct products kept, WithGTIN those with a
	// valid barcode.
	Products, WithGTIN int
	// Ambiguous counts names the list puts in more than one category.
	Ambiguous int
	// Unmapped counts a registry retailer's rows by category names
	// the registry doesn't map.
	Unmapped map[string]int
}

// ParseResource reads a price list into products, deduplicated, and
// returns the file's SHA-256 (hex) for change detection: a rulebook
// chain's (rt nil) or a registry retailer's. A file in another layout
// gives pricelists.ErrNotPriceList.
func ParseResource(r io.Reader, rt *pricelists.Retailer) ([]products.Product, Report, string, error) {
	var rep Report

	h := sha256.New()
	tee := io.TeeReader(r, h)

	type key struct {
		gtin, name string
		code       int
	}

	seen := map[key]bool{}
	codes := map[string]map[int]bool{}
	var list []products.Product

	add := func(row pricelists.Row) error {
		name := productname.Normalize(row.Name).Key
		if name == "" {
			return nil
		}

		gtin, _ := pricelists.NormalizeGTIN(row.Barcode)
		k := key{gtin, name, row.Code}
		if seen[k] {
			return nil
		}

		seen[k] = true
		list = append(list, products.Product{GTIN: gtin, NameKey: name, Code: row.Code})
		if gtin != "" {
			rep.WithGTIN++
		}

		if codes[name] == nil {
			codes[name] = map[int]bool{}
		}

		codes[name][row.Code] = true

		return nil
	}

	var st pricelists.Stats
	var err error
	if rt == nil {
		st, err = pricelists.Parse(tee, add)
	} else {
		var rs pricelists.RetailerStats
		rs, err = pricelists.ParseRetailer(tee, *rt, add)
		st, rep.Unmapped = rs.Stats, rs.Unmapped
	}

	if err != nil {
		return nil, rep, "", err
	}

	// Hash anything the reader left unread (nothing, normally).
	if _, err := io.Copy(io.Discard, tee); err != nil {
		return nil, rep, "", err
	}

	rep.Rows, rep.Skipped, rep.Products = st.Rows, st.Skipped, len(list)
	for _, c := range codes {
		if len(c) > 1 {
			rep.Ambiguous++
		}
	}

	return list, rep, hex.EncodeToString(h.Sum(nil)), nil
}
