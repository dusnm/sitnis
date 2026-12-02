package shops

import (
	"strings"

	"sitnis/pkg/productname"
)

// legalWords are legal forms and generic words in company names, which
// say nothing about which company it is.
var legalWords = setOf(
	"doo", "d", "o", "ad", "a", "jp", "pr", "od", "kd", "s", "sa", "u", "na", "i", "za", "iz", "i/ili",
	"drustvo", "ogranicenom", "odgovornoscu", "odgovornosti", "ortacko", "komanditno", "akcionarsko",
	"privredno", "preduzece", "preduzetnik", "radnja", "ogranak",
	"trgovinu", "trgovina", "trgovinsko", "proizvodnju", "proizvodnja", "proizvodno", "usluge", "uslugama",
	"usluzne", "promet", "prometno", "export", "import", "eksport", "spoljnu", "unutrasnju", "veliko", "malo",
	"stecaju", "likvidaciji", "posredovanje", "zastupanje", "konsalting", "ugostiteljstvo",
)

// placeWords are words of Serbian municipality and city names, which
// companies append to their names ("CORTIX DOO, BEOGRAD (NOVI BEOGRAD)").
// Fixed, so receipt names and register names are keyed alike.
var placeWords = setOf(
	"beograd", "novi", "sad", "nis", "kragujevac", "subotica", "zemun", "pancevo", "cacak", "kraljevo",
	"smederevo", "leskovac", "valjevo", "krusevac", "vranje", "sabac", "uzice", "sombor", "pozarevac", "pirot",
	"zrenjanin", "kikinda", "sremska", "mitrovica", "jagodina", "zajecar", "bor", "loznica", "indjija",
	"pazova", "stara", "palilula", "vozdovac", "zvezdara", "vracar", "savski", "venac", "rakovica", "cukarica",
	"obrenovac", "mladenovac", "lazarevac", "surcin", "grocka", "barajevo", "sopot", "stari", "grad", "petrovaradin",
)

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}

	return m
}

// NameKey reduces a company name to the words that identify it: folded
// like product names (pkg/productname), without legal forms, generic
// words, places or anything in parentheses. "CORTIX DOO, BEOGRAD (NOVI
// BEOGRAD)" and "CORTIX DOO BEOGRAD" are both "cortix". It may be "".
func NameKey(name string) string {
	name = dropParentheses(name)

	var keep []string
	for _, w := range strings.Fields(productname.Normalize(name).Key) {
		w = strings.Trim(w, ".,-")
		if w == "" || legalWords[w] || placeWords[w] {
			continue
		}

		keep = append(keep, w)
	}

	return strings.Join(keep, " ")
}

// dropParentheses removes "(...)" groups, where names put places and
// former names.
func dropParentheses(s string) string {
	var b strings.Builder

	depth := 0
	for _, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}

	return b.String()
}
