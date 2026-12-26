package expenses

import "testing"

func TestFoldText(t *testing.T) {
	for in, want := range map[string]string{
		"ČOKOLADA šećer":  "COKOLADA secer",
		"Đak đon":         "Djak djon",
		"ЧОКОЛАДА Млечна": "COKOLADA Mlecna",
		"Љубав Њива Џем":  "Ljubav Njiva Dzem",
		"ЂАК ћевап":       "DjAK cevap",
		"Milka 100g 2,8%": "Milka 100g 2,8%",
	} {
		if got := foldText(in); got != want {
			t.Errorf("foldText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTerms(t *testing.T) {
	for in, want := range map[string]string{
		"kafe mlev":                           "kafe:* & mlev:*",
		"Čokolade":                            "cokolade:*",
		"ЈАЈА":                                "jaja:*",
		"COKOL.MLECNA 100G":                   "cokol:* & mlecna:* & 100g:*",
		"a":                                   "",
		"8%":                                  "",
		"x & y | !z":                          "",
		"'; drop table":                       "drop:* & table:*",
		"1 2 3 4 5 6 7 8 9 10 11 12 13 14 15": "10:* & 11:* & 12:* & 13:* & 14:* & 15:*",
		"aa bb cc dd ee ff gg hh ii jj":       "aa:* & bb:* & cc:* & dd:* & ee:* & ff:* & gg:* & hh:*",
	} {
		if got := terms(in); got != want {
			t.Errorf("terms(%q) = %q, want %q", in, got, want)
		}
	}
}
