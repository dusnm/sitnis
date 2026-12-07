package spreadsheet

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

var belgrade, _ = time.LoadLocation("Europe/Belgrade")

func sample() []Sheet {
	at := time.Date(2026, 12, 7, 9, 5, 0, 0, belgrade)
	return []Sheet{
		{
			Name: "Stavke",
			Columns: []Column{
				{Title: "Datum", Kind: Date},
				{Title: "Vreme", Kind: Time},
				{Title: "Stavka", Kind: Text},
				{Title: "Količina", Kind: Number, Decimals: 3},
				{Title: "Iznos", Kind: Number, Decimals: 2},
			},
			Rows: [][]any{
				{at, at, "ČOKOLADA <MILKA> & \"KEKS\"", 1.5, 1234.56},
				{at, at, "Šećer", 2.0, nil},
			},
			Filter:       true,
			FreezeHeader: true,
		},
		{
			Name:    "O izvozu",
			Columns: []Column{{Title: "Šta", Kind: Text}, {Title: "Vrednost", Kind: Text}},
			Rows:    [][]any{{"Stavki", "2"}},
		},
	}
}

func TestXLSX(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, XLSX, sample()...); err != nil {
		t.Fatal(err)
	}

	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if got := f.GetSheetList(); len(got) != 2 || got[0] != "Stavke" || got[1] != "O izvozu" {
		t.Fatalf("sheets %v", got)
	}

	rows, err := f.GetRows("Stavke", excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(rows[0], "|") != "Datum|Vreme|Stavka|Količina|Iznos" {
		t.Fatalf("header %v", rows[0])
	}

	// Dates and times are serial numbers (days since 1899-12-30): the
	// wall clock time, not UTC.
	if rows[1][0] != "46363" || !strings.HasPrefix(rows[1][1], "0.378472") {
		t.Fatalf("date and time %q %q", rows[1][0], rows[1][1])
	}

	if rows[1][2] != `ČOKOLADA <MILKA> & "KEKS"` || rows[1][3] != "1.5" || rows[1][4] != "1234.56" {
		t.Fatalf("row %v", rows[1])
	}

	if len(rows[2]) > 4 && rows[2][4] != "" {
		t.Fatalf("empty cell %q", rows[2][4])
	}

	// Shown as a Serbian date, numbers with their decimals.
	if v, _ := f.GetCellValue("Stavke", "A2"); v != "7.12.2026." {
		t.Fatalf("date shown as %q", v)
	}
	if v, _ := f.GetCellValue("Stavke", "E2"); v != "1,234.56" {
		t.Fatalf("amount shown as %q", v)
	}

	// Filter buttons over the items (a table, without banding).
	tables, err := f.GetTables("Stavke")
	if err != nil || len(tables) != 1 || tables[0].Range != "A1:E3" {
		t.Fatalf("tables %+v, %v", tables, err)
	}
}

func TestODS(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, ODS, sample()...); err != nil {
		t.Fatal(err)
	}

	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}

	// mimetype first, stored, and right after its header (at offset 38).
	if z.File[0].Name != "mimetype" || z.File[0].Method != zip.Store || string(buf.Bytes()[38:38+len(odsMime)]) != odsMime {
		t.Fatalf("mimetype entry %q, method %d", z.File[0].Name, z.File[0].Method)
	}

	// With its size in its own header: LibreOffice won't open a file whose
	// stored entry is followed by a data descriptor (flag bit 3).
	if z.File[0].Flags&0x8 != 0 {
		t.Fatalf("mimetype has a data descriptor (flags %#x)", z.File[0].Flags)
	}

	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		files[f.Name] = string(b)

		// Every XML part is well-formed.
		if strings.HasSuffix(f.Name, ".xml") {
			d := xml.NewDecoder(bytes.NewReader(b))
			for {
				if _, err := d.Token(); err != nil {
					if errors.Is(err, io.EOF) {
						break
					}
					t.Fatalf("%s: %v", f.Name, err)
				}
			}
		}
	}

	for _, name := range []string{"META-INF/manifest.xml", "content.xml", "styles.xml", "settings.xml"} {
		if files[name] == "" {
			t.Fatalf("no %s", name)
		}
	}

	c := files["content.xml"]
	for _, want := range []string{
		`table:name="Stavke"`, `table:name="O izvozu"`,
		`office:value-type="date" office:date-value="2026-12-07"`,
		`office:time-value="PT09H05M00S"`,
		`office:value="1234.56"><text:p>1234,56</text:p>`,
		`office:value="1.5"`,
		`ČOKOLADA &lt;MILKA&gt; &amp; &#34;KEKS&#34;`,
		`table:name="__Anonymous_Sheet_DB__0" table:target-range-address="'Stavke'.A1:'Stavke'.E3"`,
	} {
		if !strings.Contains(c, want) {
			t.Errorf("content.xml lacks %s", want)
		}
	}

	if !strings.Contains(files["settings.xml"], `config:name="Stavke"`) || strings.Contains(files["settings.xml"], `config:name="O izvozu"`) {
		t.Fatal("frozen header settings")
	}
}

func TestCheck(t *testing.T) {
	bad := Sheet{Name: "x", Columns: []Column{{Title: "Iznos", Kind: Number}}, Rows: [][]any{{"12"}}}
	if err := Write(io.Discard, XLSX, bad); !errors.Is(err, ErrCell) {
		t.Fatalf("text in a number column: %v", err)
	}
	if _, err := ParseFormat("csv"); err == nil {
		t.Fatal("csv accepted")
	}
}

func TestColumnName(t *testing.T) {
	for n, want := range map[int]string{1: "A", 26: "Z", 27: "AA", 52: "AZ", 703: "AAA"} {
		if got := columnName(n); got != want {
			t.Errorf("columnName(%d) = %q, want %q", n, got, want)
		}
	}
}
