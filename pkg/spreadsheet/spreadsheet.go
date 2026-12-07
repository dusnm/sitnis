// Package spreadsheet writes simple workbooks (sheets of typed columns,
// a header row, no formulas) as Office Open XML (.xlsx) or OpenDocument
// (.ods) files.
//
// Cells are typed, not text: numbers, dates and times are stored as
// values, so a spreadsheet application shows them in its own locale
// (e.g. a decimal comma in Serbian) and can sum and sort them.
package spreadsheet

import (
	"errors"
	"fmt"
	"io"
	"time"
)

// Format is a file format.
type Format string

const (
	// XLSX is Office Open XML (Excel).
	XLSX Format = "xlsx"
	// ODS is OpenDocument Spreadsheet (LibreOffice).
	ODS Format = "ods"
)

// ContentType is the file's media type.
func (f Format) ContentType() string {
	if f == ODS {
		return "application/vnd.oasis.opendocument.spreadsheet"
	}

	return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
}

// ParseFormat reads "xlsx" or "ods".
func ParseFormat(s string) (Format, error) {
	switch f := Format(s); f {
	case XLSX, ODS:
		return f, nil
	}

	return "", fmt.Errorf("unknown spreadsheet format %q", s)
}

// Kind is what a column holds.
type Kind int

const (
	// Text cells hold strings.
	Text Kind = iota
	// Number cells hold float64, shown with the column's Decimals and
	// thousands grouping.
	Number
	// Date cells hold a time.Time, shown as its calendar date.
	Date
	// Time cells hold a time.Time, shown as its hours and minutes.
	Time
)

// Column is one column of a sheet.
type Column struct {
	Title string
	Kind  Kind
	// Decimals is how many decimal places a Number shows.
	Decimals int
	// Width is in characters; 0 is a default.
	Width float64
}

// Sheet is a header row of column titles, then rows of cells. A cell is
// nil (empty), or matches its column: string for Text, float64 for
// Number, time.Time for Date and Time (written as the wall clock time it
// holds, in its own location).
type Sheet struct {
	Name    string
	Columns []Column
	Rows    [][]any
	// Filter puts filter buttons on the header row.
	Filter bool
	// FreezeHeader keeps the header row in view.
	FreezeHeader bool
}

// ErrCell means a cell's value doesn't match its column.
var ErrCell = errors.New("cell does not match its column")

// check reports the first cell that doesn't match its column.
func (s Sheet) check() error {
	for r, row := range s.Rows {
		if len(row) > len(s.Columns) {
			return fmt.Errorf("%w: sheet %q row %d has %d cells for %d columns", ErrCell, s.Name, r+1, len(row), len(s.Columns))
		}

		for c, v := range row {
			ok := v == nil
			switch v.(type) {
			case string:
				ok = s.Columns[c].Kind == Text
			case float64:
				ok = s.Columns[c].Kind == Number
			case time.Time:
				ok = s.Columns[c].Kind == Date || s.Columns[c].Kind == Time
			}

			if !ok {
				return fmt.Errorf("%w: sheet %q row %d column %q holds %T", ErrCell, s.Name, r+1, s.Columns[c].Title, v)
			}
		}
	}

	return nil
}

// Write writes the sheets as a workbook in the format.
func Write(w io.Writer, format Format, sheets ...Sheet) error {
	if len(sheets) == 0 {
		return errors.New("a workbook needs a sheet")
	}

	for _, s := range sheets {
		if err := s.check(); err != nil {
			return err
		}
	}

	switch format {
	case XLSX:
		return writeXLSX(w, sheets)
	case ODS:
		return writeODS(w, sheets)
	}

	return fmt.Errorf("unknown spreadsheet format %q", format)
}

// width is a column's width in characters.
func (c Column) width() float64 {
	if c.Width > 0 {
		return c.Width
	}

	switch c.Kind {
	case Date:
		return 12
	case Time:
		return 7
	case Number:
		return 12
	}

	return 16
}
