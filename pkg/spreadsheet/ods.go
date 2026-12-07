package spreadsheet

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"io"
	"strconv"
	"strings"
	"time"
)

// An OpenDocument spreadsheet is a zip of XML files: "mimetype" first and
// uncompressed, a manifest, the content (cells and their styles), and
// settings (frozen header rows).
const (
	odsMime = "application/vnd.oasis.opendocument.spreadsheet"

	odsNamespaces = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"` +
		` xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"` +
		` xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
		` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"` +
		` xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"` +
		` xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"` +
		` xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"`

	odsManifest = `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">
 <manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + odsMime + `"/>
 <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
 <manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>
 <manifest:file-entry manifest:full-path="settings.xml" manifest:media-type="text/xml"/>
</manifest:manifest>
`

	odsStyles = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + odsNamespaces + ` office:version="1.3"><office:styles/></office:document-styles>
`
)

func writeODS(w io.Writer, sheets []Sheet) error {
	z := zip.NewWriter(w)

	// The mimetype entry first and stored, so the file type can be read
	// at a fixed offset. Its size and checksum go in its own header, with
	// no data descriptor after it: LibreOffice reports a stored entry
	// with one as a corrupt file.
	m, err := z.CreateRaw(&zip.FileHeader{
		Name:               "mimetype",
		Method:             zip.Store,
		CRC32:              crc32.ChecksumIEEE([]byte(odsMime)),
		CompressedSize64:   uint64(len(odsMime)),
		UncompressedSize64: uint64(len(odsMime)),
	})
	if err != nil {
		return err
	}

	if _, err := io.WriteString(m, odsMime); err != nil {
		return err
	}

	for _, part := range []struct {
		name  string
		write func(io.Writer) error
	}{
		{"META-INF/manifest.xml", func(w io.Writer) error { _, err := io.WriteString(w, odsManifest); return err }},
		{"styles.xml", func(w io.Writer) error { _, err := io.WriteString(w, odsStyles); return err }},
		{"settings.xml", func(w io.Writer) error { return odsSettings(w, sheets) }},
		{"content.xml", func(w io.Writer) error { return odsContent(w, sheets) }},
	} {
		f, err := z.Create(part.name)
		if err != nil {
			return err
		}

		if err := part.write(f); err != nil {
			return fmt.Errorf("ods %s: %w", part.name, err)
		}
	}

	return z.Close()
}

// odsContent writes content.xml: the styles the cells use, then the
// sheets.
func odsContent(w io.Writer, sheets []Sheet) error {
	b := bufio.NewWriter(w)

	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<office:document-content ` + odsNamespaces + ` office:version="1.3"><office:automatic-styles>`)

	// Data styles: numbers by their decimals, the date (7.12.2026.) and
	// the time (09:05); cell styles using them, and a bold header.
	decimals := map[int]bool{}
	for _, s := range sheets {
		for _, c := range s.Columns {
			if c.Kind == Number {
				decimals[c.Decimals] = true
			}
		}
	}

	for d := range decimals {
		fmt.Fprintf(b, `<number:number-style style:name="N%d"><number:number number:decimal-places="%d" number:min-decimal-places="%d" number:min-integer-digits="1" number:grouping="true"/></number:number-style>`, d, d, d)
		fmt.Fprintf(b, `<style:style style:name="num%d" style:family="table-cell" style:data-style-name="N%d"/>`, d, d)
	}

	b.WriteString(`<number:date-style style:name="Ndate"><number:day/><number:text>.</number:text><number:month/><number:text>.</number:text><number:year number:style="long"/><number:text>.</number:text></number:date-style>`)
	b.WriteString(`<number:time-style style:name="Ntime"><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/></number:time-style>`)
	b.WriteString(`<style:style style:name="date" style:family="table-cell" style:data-style-name="Ndate"/>`)
	b.WriteString(`<style:style style:name="time" style:family="table-cell" style:data-style-name="Ntime"/>`)
	b.WriteString(`<style:style style:name="head" style:family="table-cell"><style:text-properties fo:font-weight="bold"/></style:style>`)

	// Column widths, one style per sheet and column.
	for i, s := range sheets {
		for c, col := range s.Columns {
			// About 0.21 cm per character.
			fmt.Fprintf(b, `<style:style style:name="co%d_%d" style:family="table-column"><style:table-column-properties style:column-width="%.2fcm"/></style:style>`, i, c, col.width()*0.21)
		}
	}

	b.WriteString(`</office:automatic-styles><office:body><office:spreadsheet>`)

	for i, s := range sheets {
		fmt.Fprintf(b, `<table:table table:name="%s">`, escape(s.Name))
		for c := range s.Columns {
			fmt.Fprintf(b, `<table:table-column table:style-name="co%d_%d"/>`, i, c)
		}

		b.WriteString(`<table:table-header-rows><table:table-row>`)
		for _, col := range s.Columns {
			fmt.Fprintf(b, `<table:table-cell table:style-name="head" office:value-type="string"><text:p>%s</text:p></table:table-cell>`, escape(col.Title))
		}
		b.WriteString(`</table:table-row></table:table-header-rows>`)

		for _, row := range s.Rows {
			b.WriteString(`<table:table-row>`)
			for c := range s.Columns {
				var v any
				if c < len(row) {
					v = row[c]
				}

				odsCell(b, s.Columns[c], v)
			}
			b.WriteString(`</table:table-row>`)
		}

		b.WriteString(`</table:table>`)
	}

	// Filter buttons on header rows: each sheet's AutoFilter, under the
	// name LibreOffice gives it (a range named otherwise is a database
	// range, which it doesn't carry over to .xlsx as a filter).
	var ranges []string
	for i, s := range sheets {
		if s.Filter && len(s.Columns) > 0 {
			ranges = append(ranges, fmt.Sprintf(`<table:database-range table:name="__Anonymous_Sheet_DB__%d" table:target-range-address="%s.A1:%s.%s%d" table:display-filter-buttons="true"/>`,
				i, quoteSheet(s.Name), quoteSheet(s.Name), columnName(len(s.Columns)), len(s.Rows)+1))
		}
	}

	if len(ranges) > 0 {
		b.WriteString(`<table:database-ranges>` + strings.Join(ranges, "") + `</table:database-ranges>`)
	}

	b.WriteString(`</office:spreadsheet></office:body></office:document-content>`)

	return b.Flush()
}

// odsCell writes one cell: a typed value, with its text as shown in
// Serbian for applications that only read the text.
func odsCell(b *bufio.Writer, col Column, v any) {
	switch v := v.(type) {
	case nil:
		b.WriteString(`<table:table-cell/>`)
	case string:
		fmt.Fprintf(b, `<table:table-cell office:value-type="string"><text:p>%s</text:p></table:table-cell>`, escape(v))
	case float64:
		fmt.Fprintf(b, `<table:table-cell table:style-name="num%d" office:value-type="float" office:value="%s"><text:p>%s</text:p></table:table-cell>`,
			col.Decimals, strconv.FormatFloat(v, 'f', -1, 64), strings.Replace(strconv.FormatFloat(v, 'f', col.Decimals, 64), ".", ",", 1))
	case time.Time:
		if col.Kind == Time {
			fmt.Fprintf(b, `<table:table-cell table:style-name="time" office:value-type="time" office:time-value="PT%02dH%02dM%02dS"><text:p>%s</text:p></table:table-cell>`,
				v.Hour(), v.Minute(), v.Second(), v.Format("15:04"))
		} else {
			fmt.Fprintf(b, `<table:table-cell table:style-name="date" office:value-type="date" office:date-value="%s"><text:p>%s</text:p></table:table-cell>`,
				v.Format("2006-01-02"), v.Format("2.1.2006."))
		}
	}
}

// odsSettings writes settings.xml, which freezes header rows.
func odsSettings(w io.Writer, sheets []Sheet) error {
	b := bufio.NewWriter(w)
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<office:document-settings ` + odsNamespaces + ` office:version="1.3"><office:settings>`)
	b.WriteString(`<config:config-item-set config:name="ooo:view-settings"><config:config-item-map-indexed config:name="Views"><config:config-item-map-entry>`)
	b.WriteString(`<config:config-item config:name="ViewId" config:type="string">view1</config:config-item>`)
	b.WriteString(`<config:config-item-map-named config:name="Tables">`)

	for _, s := range sheets {
		if !s.FreezeHeader {
			continue
		}

		fmt.Fprintf(b, `<config:config-item-map-entry config:name="%s">`, escape(s.Name))
		for _, item := range []struct {
			name, kind, value string
		}{
			{"VerticalSplitMode", "short", "2"},
			{"VerticalSplitPosition", "int", "1"},
			{"ActiveSplitRange", "short", "2"},
			{"PositionTop", "int", "0"},
			{"PositionBottom", "int", "1"},
		} {
			fmt.Fprintf(b, `<config:config-item config:name="%s" config:type="%s">%s</config:config-item>`, item.name, item.kind, item.value)
		}
		b.WriteString(`</config:config-item-map-entry>`)
	}

	b.WriteString(`</config:config-item-map-named></config:config-item-map-entry></config:config-item-map-indexed></config:config-item-set>`)
	b.WriteString(`</office:settings></office:document-settings>`)

	return b.Flush()
}

// escape makes text safe in XML.
func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))

	return b.String()
}

// quoteSheet quotes a sheet name for a cell range address.
func quoteSheet(name string) string {
	return "'" + escape(strings.ReplaceAll(name, "'", "''")) + "'"
}

// columnName is the letters of a 1-based column: 1 → A, 27 → AA.
func columnName(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}

	return s
}
