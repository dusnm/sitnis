// Package pricelists reads the price lists that large Serbian retail
// chains publish as open data under "Pravilnik o uslovima, sadržaju i
// načinu objavljivanja cenovnika" (Sl. glasnik RS 76/2026): CSV files
// with one row per product, its barcode and one of 25 government
// categories (taxonomy codes 1-25). sitnis uses them to categorize receipt items; prices are
// ignored.
//
// The standard header is
//
//	KATEGORIJA;NAZIV KATEGORIJE;Naziv proizvoda;Robna marka;Barkod proizvoda;
//	Jedinica mere;Naziv trgovca - formata;Datum cenovnika;Redovna cena;…
//
// Columns are found by name, so their order, case and diacritics don't
// matter, and a byte order mark is skipped.
package pricelists

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"sitnis/pkg/productname"
	"sitnis/pkg/taxonomy"
)

// codebookNames are the government categories as the rulebook's
// codebook ("Šifarnik klasifikacija") names them, which the price lists
// write; taxonomy's display names may differ (25).
var codebookNames = [taxonomy.MaxGovernment + 1]string{
	1:  "Mleko, mlečni i mešoviti proizvodi, jaja",
	2:  "Bezalkoholna pića, kafa, čaj",
	3:  "Sveže voće i povrće",
	4:  "Prerada voća i povrća",
	5:  "Hleb i peciva",
	6:  "Mahunarke",
	7:  "Smrznuti proizvodi",
	8:  "Sveže i prerađeno meso",
	9:  "Sveža i prerađena riba",
	10: "Slani konditori",
	11: "Slatki konditori i cerealije",
	12: "Šećer i med",
	13: "Brašno",
	14: "Testenine",
	15: "Ulja i masti",
	16: "Sirće",
	17: "Pirinač",
	18: "So i začini",
	19: "Kućna hemija",
	20: "Papirna i kuhinjska galanterija",
	21: "Lična higijena i kozmetika",
	22: "Hrana za bebe",
	23: "Pelene",
	24: "Alkoholna pića",
	25: "Hrana za kućne ljubimce",
}

// longNames are the wordings the chains use for some government
// categories: the rulebook's list of product groups (Article 2), longer
// than its codebook. Either is accepted.
var longNames = map[int]string{
	4:  "Prerada voća i povrća i biljni namazi",
	13: "Brašno, dodaci za pečenje i kolače i praškasti proizvodi",
	14: "Testenine i kore",
	17: "Pirinač i druge žitarice",
	18: "Supe, so, začini i prilozi jelima",
}

// categoryKeys maps each government code to its accepted names, folded.
var categoryKeys = func() map[int][]string {
	m := map[int][]string{}
	for code := 1; code <= taxonomy.MaxGovernment; code++ {
		m[code] = []string{fold(codebookNames[code])}
		if long, ok := longNames[code]; ok {
			m[code] = append(m[code], fold(long))
		}
	}

	return m
}()

var (
	// ErrNotPriceList means the file lacks the category or product name
	// column, e.g. a chain's own export in another layout.
	ErrNotPriceList = errors.New("not a price list: no KATEGORIJA or Naziv proizvoda column")

	// ErrForeignCategories means most rows' category names don't match
	// the government codebook: a retailer numbering its own categories in
	// the same layout (e.g. "13;Rasveta", where 13 is Brašno). Its
	// numbers can't be trusted, so the file is refused.
	ErrForeignCategories = errors.New("not a government price list: category numbers don't match their names")
)

// Row is one product of a price list.
type Row struct {
	// Code is the government category, 1 to taxonomy.MaxGovernment.
	Code    int
	Name    string
	Brand   string
	Barcode string
}

// Stats counts what Parse read.
type Stats struct {
	// Rows is every data row; Skipped those without a valid category
	// code or a name.
	Rows, Skipped int
	// Foreign counts rows whose category name contradicts their code;
	// they are skipped too.
	Foreign int
}

// columns are the header names Parse looks for, folded.
const (
	colCode     = "kategorija"
	colCodeName = "naziv kategorije"
	colName     = "naziv proizvoda"
	colBrand    = "robna marka"
	colBarcode  = "barkod proizvoda"
)

// Parse reads a price list and calls fn for each usable row, in order. It
// stops at the first error from fn or from reading the file.
//
// A row's category number counts only if its category name (NAZIV
// KATEGORIJE) agrees with the codebook, case and diacritics aside; rows
// that disagree are skipped. When most do, Parse returns
// ErrForeignCategories after reading the whole file: callers must not
// keep what fn received.
func Parse(r io.Reader, fn func(Row) error) (Stats, error) {
	var st Stats

	br := bufio.NewReader(r)
	if bom, _ := br.Peek(3); bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}

	cr := csv.NewReader(br)
	cr.Comma = ';'
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return st, ErrNotPriceList
	}

	if err != nil {
		return st, fmt.Errorf("reading the header: %w", err)
	}

	col := map[string]int{}
	for i, h := range header {
		if k := foldHeader(h); k != "" {
			if _, dup := col[k]; !dup {
				col[k] = i
			}
		}
	}

	codeAt, okCode := col[colCode]
	nameAt, okName := col[colName]
	codeNameAt, checkNames := col[colCodeName]
	if !okCode || !okName {
		return st, ErrNotPriceList
	}

	field := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}

		return text(rec[i])
	}

	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			if st.Foreign*2 > st.Rows {
				return st, ErrForeignCategories
			}

			return st, nil
		}

		if err != nil {
			return st, fmt.Errorf("line %d: %w", st.Rows+2, err)
		}

		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue // blank line
		}

		st.Rows++

		var row Row
		if codeAt < len(rec) {
			row.Code, _ = strconv.Atoi(strings.TrimSpace(rec[codeAt]))
		}

		if nameAt < len(rec) {
			row.Name = text(rec[nameAt])
		}

		if !taxonomy.IsGovernment(row.Code) || row.Name == "" {
			st.Skipped++
			continue
		}

		if checkNames && codeNameAt < len(rec) && !agrees(row.Code, rec[codeNameAt]) {
			st.Skipped++
			st.Foreign++

			continue
		}

		row.Brand = field(rec, colBrand)
		row.Barcode = field(rec, colBarcode)

		if err := fn(row); err != nil {
			return st, err
		}
	}
}

// text trims a field and decodes it from Windows-1250 when it isn't
// UTF-8, the other encoding Serbian spreadsheets export.
func text(s string) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		if d, err := charmap.Windows1250.NewDecoder().String(s); err == nil {
			s = d
		}
	}

	return s
}

// foldHeader folds a header name: Cyrillic to Latin, lowercase, Serbian
// diacritics folded, spaces collapsed. "Barkod proizvoda", "BARKOD
// PROIZVODA" and "Баркод производа" match.
func foldHeader(s string) string {
	return fold(s)
}

// fold folds text for comparison as productname does for product names.
func fold(s string) string {
	return productname.Normalize(text(s)).Key
}

// agrees reports whether a row's category name matches its code. An
// empty name agrees: some lists leave it out.
func agrees(code int, name string) bool {
	k := fold(name)
	if k == "" {
		return true
	}

	for _, want := range categoryKeys[code] {
		if k == want {
			return true
		}
	}

	return false
}
