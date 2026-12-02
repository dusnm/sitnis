package pricelists

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

const header = "KATEGORIJA;NAZIV KATEGORIJE;Naziv proizvoda;Robna marka;Barkod proizvoda;Jedinica mere;" +
	"Naziv trgovca - formata;Datum cenovnika;Redovna cena;Cena po jedinici mere;Snižena cena;" +
	"Datum početka sniženja;Datum kraja sniženja;Stopa PDV;VRSTA_CENOVNIKA\n"

func parseAll(t *testing.T, csv string) ([]Row, Stats, error) {
	t.Helper()

	var rows []Row
	st, err := Parse(strings.NewReader(csv), func(r Row) error {
		rows = append(rows, r)
		return nil
	})

	return rows, st, err
}

func TestParseStandard(t *testing.T) {
	csv := header +
		"1;Mleko, mlečni i mešoviti proizvodi, jaja;SIR GAUDA 45%MM 250G;ADT NETO;4810099042040;kg;Gomex doo;01-09-2026;324.99;1299.96;;;;20;MESECNI_PRESEK\n" +
		"\n" +
		"24;ALKOHOLNA PIĆA;\"PIVO JELEN; LIMENKA 0,5L\";JELEN;8600498000012;l;Gomex doo;01-09-2026;99.99;199.98;;;;20;VAŽEĆI_CENOVNIK\n" +
		"26;Nepostojeća;X;Y;1;kom;Gomex doo;01-09-2026;1.00;1.00;;;;20;MESECNI_PRESEK\n" +
		"3;Sveže voće i povrće;;Z;2;kg;Gomex doo;01-09-2026;1.00;1.00;;;;20;MESECNI_PRESEK\n" +
		"x;Sveže voće i povrće;BANANE;Z;2;kg;Gomex doo;01-09-2026;1.00;1.00;;;;20;MESECNI_PRESEK\n"

	rows, st, err := parseAll(t, csv)
	if err != nil {
		t.Fatal(err)
	}

	want := []Row{
		{Code: 1, Name: "SIR GAUDA 45%MM 250G", Brand: "ADT NETO", Barcode: "4810099042040"},
		{Code: 24, Name: "PIVO JELEN; LIMENKA 0,5L", Brand: "JELEN", Barcode: "8600498000012"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %+v", rows)
	}

	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}

	// The blank line isn't a row; code 26, a missing name and "x" are skipped.
	if st.Rows != 5 || st.Skipped != 3 {
		t.Fatalf("stats %+v", st)
	}
}

// Columns are found by name: a BOM, quoted headers, other case, missing
// diacritics, extra spaces and another order all work.
func TestParseHeaderVariants(t *testing.T) {
	for name, csv := range map[string]string{
		"BOM": "\xEF\xBB\xBF" + header + "5;Hleb i peciva;HLEB SAVA 500G;SAVA;8600000000001;kom;X;01-09-2026;1.00;1.00;;;;10;MESECNI_PRESEK\n",
		"quoted, lowercase, reordered": "\"naziv  proizvoda\";\"barkod proizvoda\";\"kategorija\"\n" +
			"\"HLEB SAVA 500G\";\"8600000000001\";\"5\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			rows, _, err := parseAll(t, csv)
			if err != nil || len(rows) != 1 || rows[0].Code != 5 || rows[0].Name != "HLEB SAVA 500G" || rows[0].Barcode != "8600000000001" {
				t.Fatalf("rows %+v, %v", rows, err)
			}
		})
	}
}

func TestParseWindows1250(t *testing.T) {
	name, err := charmap.Windows1250.NewEncoder().String("ČOKOLADA ŠTARK")
	if err != nil {
		t.Fatal(err)
	}

	rows, _, err := parseAll(t, header+"11;Slatki konditori i cerealije;"+name+";ŠTARK;8600000000002;kom;X;01-09-2026;1.00;1.00;;;;20;MESECNI_PRESEK\n")
	if err != nil || len(rows) != 1 || rows[0].Name != "ČOKOLADA ŠTARK" {
		t.Fatalf("rows %+v, %v", rows, err)
	}
}

func TestParseNotAPriceList(t *testing.T) {
	for name, csv := range map[string]string{
		"Lidl EAN list": "EANCODE;NAZIV_PROIZVODA;SESTRINSKI_EAN;GTIN_DESC\n2250100000000;Bio banane, rinfuz;4335619068865;Bio banane/KG\n",
		"empty":         "",
		"no name":       "KATEGORIJA;Barkod proizvoda\n1;8600000000001\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := parseAll(t, csv); !errors.Is(err, ErrNotPriceList) {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestParseStopsOnCallbackError(t *testing.T) {
	stop := errors.New("stop")
	csv := header + "1;;X;B;1;kom;T;01-09-2026;1.00;1.00;;;;20;M\n1;;Y;B;1;kom;T;01-09-2026;1.00;1.00;;;;20;M\n"

	calls := 0
	_, err := Parse(strings.NewReader(csv), func(Row) error { calls++; return stop })
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("error %v after %d calls", err, calls)
	}
}

// A row's category number counts only when its name agrees, in the
// codebook's short form or the chains' long one; a file numbering its own
// categories is refused.
func TestParseCategoryNames(t *testing.T) {
	row := func(code, name, product string) string {
		return code + ";" + name + ";" + product + ";B;8600000000001;kom;X;01-09-2026;1.00;1.00;;;;20;M\n"
	}

	csv := header +
		row("13", "Brašno", "BRAŠNO T-400 1KG") +
		row("13", "BRAŠNO, DODACI ZA PEČENJE I KOLAČE I PRAŠKASTI PROIZVODI", "PRAŠAK ZA PECIVO") +
		row("18", "Supe, so, začini i prilozi jelima", "SUPA PILEĆA") +
		row("21", "Papirna i kuhinjska galanterija", "UBRUS") + // mislabeled
		row("2", "", "VODA")

	rows, st, err := parseAll(t, csv)
	if err != nil || len(rows) != 4 || st.Foreign != 1 || st.Skipped != 1 {
		t.Fatalf("rows %+v, stats %+v, %v", rows, st, err)
	}

	okov := header +
		row("13", "Rasveta", "PLAFONJERA FELIX") +
		row("02", "Alati", "GARDEROBNI ORMAR") +
		row("21", "Lična higijena i kozmetika", "SAPUN")
	if _, st, err := parseAll(t, okov); !errors.Is(err, ErrForeignCategories) || st.Foreign != 2 {
		t.Fatalf("own numbering: %+v, %v", st, err)
	}
}

// BENU writes its headers in Cyrillic.
func TestParseCyrillicHeader(t *testing.T) {
	csv := "КАТЕГОРИЈА;НАЗИВ КАТЕГОРИЈЕ;Назив производа;Робна марка;Баркод производа\n" +
		"21;Лична хигијена и козметика;LRP PHYS.MICELLAR LOS.200ML;LAROCHE POSAY;3337872410338\n"

	rows, _, err := parseAll(t, csv)
	if err != nil || len(rows) != 1 || rows[0].Code != 21 || rows[0].Barcode != "3337872410338" {
		t.Fatalf("rows %+v, %v", rows, err)
	}
}

func TestNormalizeGTIN(t *testing.T) {
	for in, want := range map[string]string{
		"4810099042043":  "04810099042043", // EAN-13
		"4810099042040":  "",               // as published by a chain, wrong check digit
		"8600947909156":  "08600947909156",
		"96385074":       "00000096385074", // EAN-8
		"036000291452":   "00036000291452", // UPC-A
		"10036000291459": "10036000291459", // GTIN-14
		"4810099042041":  "",               // wrong check digit
		"2700329000000":  "",               // weighed goods, store-internal (2x)
		"2250100000000":  "",
		"0212345678900":  "", // 02 prefix
		"0412345678906":  "", // 04 prefix
		"0000000000000":  "",
		"481009904204":   "", // 12 digits, wrong check digit
		"48100990420":    "", // wrong length
		"48100990420a0":  "",
		"":               "",
	} {
		got, ok := NormalizeGTIN(in)
		if got != want || ok != (want != "") {
			t.Errorf("NormalizeGTIN(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}
