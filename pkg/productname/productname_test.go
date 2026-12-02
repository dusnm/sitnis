package productname_test

import (
	"testing"

	"sitnis/pkg/productname"
)

func TestNormalize(t *testing.T) {
	cases := []struct {
		in, text, key string
	}{
		// From the fiscal receipt fetched earlier.
		{" Karelia Slims KOM", "karelia slims", "karelia slims"},
		{" Karelia Slims KOM (Ђ)", "karelia slims", "karelia slims"},

		// Sizes, units and packaging.
		{"HLEB SAVA 500G", "hleb sava", "hleb sava"},
		{"HLEB SAVA 500 G", "hleb sava", "hleb sava"},
		{"MLEKO 2,8% MM 1L", "mleko mm", "mleko mm"},
		{"Coca-Cola 0,5l PET", "coca cola", "coca cola"},
		{"VODA ROSA 6X1,5L", "voda rosa", "voda rosa"},
		{"PIVO JELEN X6", "pivo jelen", "pivo jelen"},
		{"Jaja L 10 kom.", "jaja", "jaja"},
		{"SIJALICA LED 9W E27", "sijalica led e27", "sijalica led e27"},
		{"Banane kg", "banane", "banane"},

		// Cyrillic, including the two-letter Latin equivalents.
		{"ЈОГУРТ 1Л", "jogurt", "jogurt"},
		{"ЋЕВАПИ 400Г", "ćevapi", "cevapi"},
		{"ДЕТЕРЏЕНТ ЗА СУДОВЕ", "deterdžent za sudove", "deterdzent za sudove"},
		{"ЉУТЕНИЦА", "ljutenica", "ljutenica"},
		{"ЊОКЕ", "njoke", "njoke"},
		{"Ђевреци", "đevreci", "djevreci"},

		// Diacritics kept in Text, folded in Key; combining marks composed.
		{"ČOKOLADA MILKA 100G", "čokolada milka", "cokolada milka"},
		{"čokolada", "čokolada", "cokolada"},
		{"CEVAPI", "cevapi", "cevapi"},
		{"Café crème", "café crème", "cafe creme"},

		// Mixed scripts in one name.
		{"Pivo ЈЕЛЕН 0,5l", "pivo jelen", "pivo jelen"},

		// Longer parentheses are kept as words.
		{"SOK (JABUKA) 1L", "sok jabuka", "sok jabuka"},

		// Nothing left.
		{"500G", "", ""},
		{"  ", "", ""},
	}

	for _, c := range cases {
		got := productname.Normalize(c.in)
		if got.Text != c.text || got.Key != c.key {
			t.Errorf("Normalize(%q) = {%q, %q}; want {%q, %q}", c.in, got.Text, got.Key, c.text, c.key)
		}
	}
}

func TestSameProductSameKey(t *testing.T) {
	// The same product as printed by different stores and in both scripts.
	variants := []string{
		"ČOKOLADA MILKA 100G",
		"Cokolada Milka 100 g",
		"ЧОКОЛАДА MILKA 100Г",
		"čokolada milka (A)",
	}

	want := productname.Normalize(variants[0]).Key
	for _, v := range variants[1:] {
		if got := productname.Normalize(v).Key; got != want {
			t.Errorf("Key(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestEmpty(t *testing.T) {
	if !(productname.Normalize("1KG").Text == "") {
		t.Error("a size alone should normalize to empty")
	}

	if productname.Normalize("hleb").Text == "" {
		t.Error("a word should not be empty")
	}
}

// Normalizing must not panic, and normalizing a normalized name changes
// nothing.
func FuzzNormalize(f *testing.F) {
	for _, s := range []string{" Karelia Slims KOM (Ђ)", "ЋЕВАПИ 400Г", "6X0,5L", "((", "x", "č", "1.2.3%x"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		n := productname.Normalize(s)
		if again := productname.Normalize(n.Text); again != n {
			t.Fatalf("not idempotent: %q → %+v → %+v", s, n, again)
		}
	})
}
