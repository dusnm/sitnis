package pricelists

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"sitnis/pkg/taxonomy"
)

// The embedded registry loads (or the package wouldn't), and holds what
// was agreed.
func TestRegistry(t *testing.T) {
	for key, code := range map[string]int{"arteks": 26, "teabooks": 30, "psecaposla": 25, "fitco": 34} {
		r, ok := retailerByKey(key)
		if !ok || r.Layout != LayoutSingleCategory || r.Code != code {
			t.Errorf("%s: %+v", key, r)
		}
	}

	for _, key := range []string{"okov", "brico", "konovo", "laguna"} {
		if r, ok := retailerByKey(key); !ok || r.Layout != LayoutOwnCategories || r.Columns.Category == "" {
			t.Errorf("%s: %+v", key, r)
		}
	}

	if r, _ := retailerByKey("benu"); r.Layout != LayoutGovernment || r.Organization == "" {
		t.Errorf("benu: %+v", r)
	}

	okov, _ := retailerByKey("okov")
	if okov.folded[fold("Rasveta")] != 27 || okov.folded[fold("Auto")] != 31 || okov.folded[fold("Tehnika")] != 28 {
		t.Errorf("okov mapping %v", okov.folded)
	}

	if _, ok := retailerByKey("nobody"); ok {
		t.Error("found an unknown retailer")
	}
}

func TestLoadRetailersRefuses(t *testing.T) {
	for name, js := range map[string]string{
		"duplicate key":     `[{"key":"a","dataset":"1","format":"csv","layout":"single-category","columns":{"name":"N"},"code":1},{"key":"a","dataset":"2","format":"csv","layout":"single-category","columns":{"name":"N"},"code":1}]`,
		"invalid code":      `[{"key":"a","dataset":"1","format":"csv","layout":"single-category","columns":{"name":"N"},"code":39}]`,
		"bad category code": `[{"key":"a","dataset":"1","format":"csv","layout":"own-categories","columns":{"name":"N","category":"C"},"categories":{"X":0}}]`,
		"dataset and org":   `[{"key":"a","dataset":"1","organization":"2","format":"csv","layout":"government"}]`,
		"unknown field":     `[{"key":"a","dataset":"1","format":"csv","layout":"government","extra":1}]`,
		"xlsx government":   `[{"key":"a","dataset":"1","format":"xlsx","layout":"government"}]`,
		"unknown layout":    `[{"key":"a","dataset":"1","format":"csv","layout":"magic"}]`,
	} {
		if _, err := loadRetailers([]byte(js)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func parseRetailer(t *testing.T, data []byte, rt Retailer) ([]Row, RetailerStats, error) {
	t.Helper()

	var rows []Row
	st, err := ParseRetailer(bytes.NewReader(data), rt, func(r Row) error {
		rows = append(rows, r)
		return nil
	})

	return rows, st, err
}

func mustRetailer(t *testing.T, js string) Retailer {
	t.Helper()

	list, err := loadRetailers([]byte("[" + js + "]"))
	if err != nil {
		t.Fatal(err)
	}

	return list[0]
}

func TestParseRetailerOwnCategories(t *testing.T) {
	rt := mustRetailer(t, `{"key":"okov","dataset":"1","format":"csv","layout":"own-categories",
		"columns":{"name":"Naziv proizvoda","barcode":"Barkod proizvoda","category":"Naziv kategorije"},
		"categories":{"Rasveta":27,"Bašta - rad":27,"Auto":31}}`)

	csv := "\xEF\xBB\xBFKategorija;\"Naziv Kategorije\";\"Naziv proizvoda\";\"Robna marka\";\"Barkod proizvoda\"\n" +
		"13;Rasveta;\"Plafonjera Felix\";Milagro;5902693789062\n" +
		"08;BAŠTA - RAD;\"Crevo 20m\";X;\n" +
		"07;Auto;\"Sajla za vuču\";X;\n" +
		"29;Ostalo;\"Nešto\";X;\n" +
		"29;Ostalo;\"Nešto drugo\";X;\n"

	rows, st, err := parseRetailer(t, []byte(csv), rt)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 3 || rows[0] != (Row{Code: 27, Name: "Plafonjera Felix", Barcode: "5902693789062"}) || rows[1].Code != 27 || rows[2].Code != 31 {
		t.Fatalf("rows %+v", rows)
	}

	if st.Rows != 5 || st.Skipped != 2 || st.Unmapped["Ostalo"] != 2 {
		t.Fatalf("stats %+v", st)
	}

	// Otherwise takes the unmapped ones.
	rt.Otherwise = 28
	if rows, st, _ := parseRetailer(t, []byte(csv), rt); len(rows) != 5 || rows[3].Code != 28 || len(st.Unmapped) != 0 {
		t.Fatalf("with otherwise: %+v, %+v", rows, st)
	}

	// Without the category column it isn't this retailer's list.
	if _, _, err := parseRetailer(t, []byte("Naziv proizvoda;Barkod proizvoda\nX;1\n"), rt); !errors.Is(err, ErrNotPriceList) {
		t.Fatalf("no category column: %v", err)
	}
}

// Pseća posla's layout: commas, no categories.
func TestParseRetailerSingleCategory(t *testing.T) {
	rt := mustRetailer(t, `{"key":"psecaposla","dataset":"1","format":"csv","layout":"single-category","columns":{"name":"ARTIKAL","barcode":"BARKOD"},"code":25}`)

	csv := "ŠIFRA,BARKOD,ARTIKAL,CENA\n" +
		"A86632,4017721866323,A INTEGRA PROT MAČKA ADULT REN,0 \n" +
		"99019516,4011905195162,TX KRAGNA SA CICAK TRAKOM L-XL,1545 \n" +
		"X,,,0\n"

	rows, st, err := parseRetailer(t, []byte(csv), rt)
	if err != nil || len(rows) != 2 || rows[1] != (Row{Code: 25, Name: "TX KRAGNA SA CICAK TRAKOM L-XL", Barcode: "4011905195162"}) || st.Skipped != 1 {
		t.Fatalf("rows %+v, %+v, %v", rows, st, err)
	}

	if _, _, err := parseRetailer(t, []byte("Kod;Opis\n1;x\n"), rt); !errors.Is(err, ErrNotPriceList) {
		t.Fatalf("wrong layout: %v", err)
	}
}

// Arteks's spreadsheets start with blank rows above the header.
func TestParseRetailerXLSX(t *testing.T) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for i, row := range [][]any{
		nil, nil,
		{"Šifra artikla", "BarKod", "Naziv artikla", "Redovna cena"},
		{"26LM01", "8600851241236", "m.majica", 2599},
		{"26LZ51", "8600851234986", "ž.p.jeans", 4999},
	} {
		if row != nil {
			cell, _ := excelize.CoordinatesToCellName(1, i+1)
			if err := f.SetSheetRow(sheet, cell, &row); err != nil {
				t.Fatal(err)
			}
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}

	rt := mustRetailer(t, `{"key":"arteks","dataset":"1","format":"xlsx","layout":"single-category","columns":{"name":"Naziv artikla","barcode":"BarKod"},"code":26}`)

	rows, _, err := parseRetailer(t, buf.Bytes(), rt)
	if err != nil || len(rows) != 2 || rows[0] != (Row{Code: 26, Name: "m.majica", Barcode: "8600851241236"}) || rows[1].Name != "ž.p.jeans" {
		t.Fatalf("rows %+v, %v", rows, err)
	}

	if _, _, err := parseRetailer(t, []byte("not a zip"), rt); err == nil {
		t.Fatal("read garbage as a spreadsheet")
	}
}

// A government-layout retailer (BENU) is read by Parse, Cyrillic headers
// and all.
func TestParseRetailerGovernment(t *testing.T) {
	rt, _ := retailerByKey("benu")
	csv := "КАТЕГОРИЈА;НАЗИВ КАТЕГОРИЈЕ;Назив производа;Робна марка;Баркод производа\n" +
		"21;Лична хигијена и козметика;LRP MICELLAR 200ML;LAROCHE POSAY;3337872410338\n"

	rows, _, err := parseRetailer(t, []byte(csv), rt)
	if err != nil || len(rows) != 1 || rows[0].Code != 21 {
		t.Fatalf("rows %+v, %v", rows, err)
	}
}

// The category names the government check accepts are the codebook's,
// whatever taxonomy calls them now.
func TestCodebookNamesIndependentOfTaxonomy(t *testing.T) {
	if taxonomy.All[24].Name == codebookNames[25] {
		t.Skip("25 isn't renamed any more")
	}

	csv := header + "25;Hrana za kućne ljubimce;GRANULE ZA PSE;X;\n"
	if rows, _, err := parseAll(t, csv); err != nil || len(rows) != 1 {
		t.Fatalf("rows %+v, %v", rows, err)
	}

	if !strings.Contains(taxonomy.All[24].Name, "ljubimce") {
		t.Fatalf("taxonomy 25 is %q", taxonomy.All[24].Name)
	}
}

// retailerByKey finds a retailer.
func retailerByKey(key string) (Retailer, bool) {
	for _, r := range Retailers() {
		if r.Key == key {
			return r, true
		}
	}

	return Retailer{}, false
}
