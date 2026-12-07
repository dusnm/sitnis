package spreadsheet

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// writeXLSX writes the sheets with excelize's streaming writer.
func writeXLSX(w io.Writer, sheets []Sheet) (err error) {
	f := excelize.NewFile()
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()

	header, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return err
	}

	date, err := numberStyle(f, "d.m.yyyy.")
	if err != nil {
		return err
	}

	clock, err := numberStyle(f, "hh:mm")
	if err != nil {
		return err
	}

	numbers := map[int]int{}
	for i, s := range sheets {
		if i == 0 {
			if err := f.SetSheetName(f.GetSheetName(0), s.Name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(s.Name); err != nil {
			return err
		}

		sw, err := f.NewStreamWriter(s.Name)
		if err != nil {
			return err
		}

		styles := make([]int, len(s.Columns))
		for c, col := range s.Columns {
			if err := sw.SetColWidth(c+1, c+1, col.width()); err != nil {
				return err
			}

			switch col.Kind {
			case Date:
				styles[c] = date
			case Time:
				styles[c] = clock
			case Number:
				id, ok := numbers[col.Decimals]
				if !ok {
					format := "#,##0"
					if col.Decimals > 0 {
						format += "." + strings.Repeat("0", col.Decimals)
					}
					if id, err = numberStyle(f, format); err != nil {
						return err
					}
					numbers[col.Decimals] = id
				}
				styles[c] = id
			}
		}

		if s.FreezeHeader {
			if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
				return err
			}
		}

		titles := make([]any, len(s.Columns))
		for c, col := range s.Columns {
			titles[c] = excelize.Cell{StyleID: header, Value: col.Title}
		}

		if err := sw.SetRow("A1", titles); err != nil {
			return err
		}

		for r, row := range s.Rows {
			cells := make([]any, len(row))
			for c, v := range row {
				switch v := v.(type) {
				case nil:
					cells[c] = nil
				case time.Time:
					// The wall clock time, whatever the location.
					wall := time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), v.Minute(), v.Second(), 0, time.UTC)
					if s.Columns[c].Kind == Time {
						// A time of day is a fraction of a day.
						cells[c] = excelize.Cell{StyleID: styles[c], Value: float64(wall.Hour()*3600+wall.Minute()*60+wall.Second()) / 86400}
					} else {
						// A date is the day alone.
						day := time.Date(wall.Year(), wall.Month(), wall.Day(), 0, 0, 0, 0, time.UTC)
						cells[c] = excelize.Cell{StyleID: styles[c], Value: day}
					}
				default:
					cells[c] = excelize.Cell{StyleID: styles[c], Value: v}
				}
			}

			cell, err := excelize.CoordinatesToCellName(1, r+2)
			if err != nil {
				return err
			}

			if err := sw.SetRow(cell, cells); err != nil {
				return err
			}
		}

		// Filter buttons: the streaming writer gives them through a table
		// (unstyled), which needs a row under the header.
		if s.Filter && len(s.Columns) > 0 && len(s.Rows) > 0 {
			last, err := excelize.CoordinatesToCellName(len(s.Columns), len(s.Rows)+1)
			if err != nil {
				return err
			}

			stripes := false
			if err := sw.AddTable(&excelize.Table{Range: "A1:" + last, Name: fmt.Sprintf("Tabela%d", i+1), ShowRowStripes: &stripes}); err != nil {
				return fmt.Errorf("filter on %q: %w", s.Name, err)
			}
		}

		if err := sw.Flush(); err != nil {
			return err
		}
	}

	f.SetActiveSheet(0)

	_, err = f.WriteTo(w)

	return err
}

func numberStyle(f *excelize.File, format string) (int, error) {
	return f.NewStyle(&excelize.Style{CustomNumFmt: &format})
}
