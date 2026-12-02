package pricelists

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"sitnis/pkg/taxonomy"
)

// Layout says how a retailer's price list is read.
type Layout string

const (
	// LayoutGovernment is the rulebook's layout and codebook (Parse).
	LayoutGovernment Layout = "government"
	// LayoutOwnCategories numbers the retailer's own categories in the
	// same columns; Retailer.Categories maps their names to codes.
	LayoutOwnCategories Layout = "own-categories"
	// LayoutSingleCategory has no categories: every product gets
	// Retailer.Code (a specialist shop).
	LayoutSingleCategory Layout = "single-category"
)

// Retailer is a price list on data.gov.rs outside the rulebook's chains,
// from retailers.json: where to find it and how to read it.
type Retailer struct {
	// Key names the retailer and its sources (key, key-1, ...).
	Key  string `json:"key"`
	Name string `json:"name"`
	// Dataset is the data.gov.rs dataset ID; or Organization, whose
	// newest dataset is used (for a retailer publishing a new one
	// each month).
	Dataset      string `json:"dataset,omitempty"`
	Organization string `json:"organization,omitempty"`
	// Format is "csv" or "xlsx".
	Format  string  `json:"format"`
	Layout  Layout  `json:"layout"`
	Columns Columns `json:"columns"`
	// Categories maps the retailer's category names to taxonomy codes
	// (LayoutOwnCategories); names are compared as fold does.
	Categories map[string]int `json:"categories,omitempty"`
	// Otherwise is the code for a category Categories doesn't name; 0
	// skips those rows (and reports them).
	Otherwise int `json:"otherwise,omitempty"`
	// Code is every product's code (LayoutSingleCategory).
	Code int `json:"code,omitempty"`

	folded map[string]int
}

// Columns names a retailer's header columns, compared as fold does.
type Columns struct {
	Name     string `json:"name"`
	Barcode  string `json:"barcode,omitempty"`
	Category string `json:"category,omitempty"`
}

//go:embed retailers.json
var retailersJSON []byte

var retailers = mustLoadRetailers(retailersJSON)

// Retailers returns the registry, in file order.
func Retailers() []Retailer {
	out := make([]Retailer, len(retailers))
	copy(out, retailers)

	return out
}

func mustLoadRetailers(b []byte) []Retailer {
	list, err := loadRetailers(b)
	if err != nil {
		panic("pricelists: retailers.json: " + err.Error())
	}

	return list
}

// loadRetailers parses and checks a registry.
func loadRetailers(b []byte) ([]Retailer, error) {
	var list []Retailer
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&list); err != nil {
		return nil, err
	}

	keys := map[string]bool{}
	for i := range list {
		r := &list[i]
		if err := r.check(); err != nil {
			return nil, fmt.Errorf("%q: %w", r.Key, err)
		}

		if keys[r.Key] {
			return nil, fmt.Errorf("%q: duplicate key", r.Key)
		}

		keys[r.Key] = true

		r.folded = map[string]int{}
		for name, code := range r.Categories {
			k := fold(name)
			if prev, dup := r.folded[k]; dup && prev != code {
				return nil, fmt.Errorf("%q: category %q mapped twice", r.Key, name)
			}

			r.folded[k] = code
		}
	}

	return list, nil
}

func (r *Retailer) check() error {
	switch {
	case r.Key == "" || strings.ContainsAny(r.Key, " /"):
		return errors.New("needs a key without spaces or slashes")
	case (r.Dataset == "") == (r.Organization == ""):
		return errors.New("needs exactly one of dataset and organization")
	case r.Format != "csv" && r.Format != "xlsx":
		return fmt.Errorf("format %q is not csv or xlsx", r.Format)
	}

	switch r.Layout {
	case LayoutGovernment:
		if r.Format != "csv" {
			return errors.New("government lists are csv")
		}
	case LayoutOwnCategories:
		if r.Columns.Name == "" || r.Columns.Category == "" || len(r.Categories) == 0 {
			return errors.New("needs name and category columns and a category map")
		}

		for name, code := range r.Categories {
			if !taxonomy.Valid(code) {
				return fmt.Errorf("category %q: invalid code %d", name, code)
			}
		}

		if r.Otherwise != 0 && !taxonomy.Valid(r.Otherwise) {
			return fmt.Errorf("invalid otherwise code %d", r.Otherwise)
		}
	case LayoutSingleCategory:
		if r.Columns.Name == "" || !taxonomy.Valid(r.Code) {
			return errors.New("needs a name column and a valid code")
		}
	default:
		return fmt.Errorf("unknown layout %q", r.Layout)
	}

	return nil
}

// RetailerStats counts what ParseRetailer read.
type RetailerStats struct {
	Stats
	// Unmapped counts rows by a category name the registry doesn't
	// map; they are skipped.
	Unmapped map[string]int
}

// headerSearchRows bounds the rows searched for the header: spreadsheets
// often start with a title or blank rows.
const headerSearchRows = 20

// ParseRetailer reads one of the retailer's price lists and calls fn for
// each usable row with its taxonomy code. A government-layout retailer is
// read by Parse.
func ParseRetailer(r io.Reader, rt Retailer, fn func(Row) error) (RetailerStats, error) {
	st := RetailerStats{Unmapped: map[string]int{}}

	if rt.Layout == LayoutGovernment {
		s, err := Parse(r, fn)
		st.Stats = s

		return st, err
	}

	next, err := rowsOf(r, rt.Format)
	if err != nil {
		return st, err
	}

	var col map[string]int
	for i := 0; i < headerSearchRows && col == nil; i++ {
		rec, err := next()
		if err != nil {
			return st, ErrNotPriceList
		}

		if c := columnsOf(rec); hasColumn(c, rt.Columns.Name) {
			col = c
		}
	}

	if col == nil || (rt.Layout == LayoutOwnCategories && !hasColumn(col, rt.Columns.Category)) {
		return st, ErrNotPriceList
	}

	cell := func(rec []string, name string) string {
		i, ok := col[fold(name)]
		if name == "" || !ok || i >= len(rec) {
			return ""
		}

		return text(rec[i])
	}

	for {
		rec, err := next()
		if errors.Is(err, io.EOF) {
			return st, nil
		}

		if err != nil {
			return st, fmt.Errorf("row %d: %w", st.Rows+2, err)
		}

		if blank(rec) {
			continue
		}

		st.Rows++

		row := Row{Name: cell(rec, rt.Columns.Name), Brand: "", Barcode: cell(rec, rt.Columns.Barcode)}
		if row.Name == "" {
			st.Skipped++
			continue
		}

		switch rt.Layout {
		case LayoutSingleCategory:
			row.Code = rt.Code
		case LayoutOwnCategories:
			name := cell(rec, rt.Columns.Category)

			code, ok := rt.folded[fold(name)]
			if !ok {
				code = rt.Otherwise
			}

			if code == 0 {
				st.Skipped++
				st.Unmapped[name]++

				continue
			}

			row.Code = code
		}

		if err := fn(row); err != nil {
			return st, err
		}
	}
}

// rowsOf returns a function yielding a file's rows, then io.EOF.
func rowsOf(r io.Reader, format string) (func() ([]string, error), error) {
	if format == "xlsx" {
		f, err := excelize.OpenReader(r)
		if err != nil {
			return nil, fmt.Errorf("reading the spreadsheet: %w", err)
		}

		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, ErrNotPriceList
		}

		rows, err := f.Rows(sheets[0])
		if err != nil {
			return nil, err
		}

		return func() ([]string, error) {
			if !rows.Next() {
				if err := rows.Error(); err != nil {
					return nil, err
				}

				return nil, io.EOF
			}

			return rows.Columns()
		}, nil
	}

	br := bufio.NewReader(r)
	if bom, _ := br.Peek(3); bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}

	// The delimiter is whichever of ; and , the first line uses more.
	first, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	cr := csv.NewReader(io.MultiReader(strings.NewReader(first), br))
	cr.Comma = ';'
	if strings.Count(first, ",") > strings.Count(first, ";") {
		cr.Comma = ','
	}

	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1

	return cr.Read, nil
}

// columnsOf maps a header row's folded column names to their indexes.
func columnsOf(rec []string) map[string]int {
	col := map[string]int{}
	for i, h := range rec {
		if k := foldHeader(h); k != "" {
			if _, dup := col[k]; !dup {
				col[k] = i
			}
		}
	}

	return col
}

func hasColumn(col map[string]int, name string) bool {
	_, ok := col[fold(name)]
	return name != "" && ok
}

func blank(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}

	return true
}
