// Package productname normalizes product names from fiscal receipts for
// categorization only: so the same product matches across receipts,
// stores and scripts. Normalized names are derived when needed and never
// stored or shown; expenses keep item names exactly as printed.
//
// Receipt item names look like "HLEB SAVA 500G", " Karelia Slims KOM" or
// "ЈОГУРТ 1Л": uppercase, abbreviated, in Cyrillic or Latin, with sizes,
// units and packaging attached. Normalizing gives:
//
//   - Text: for embeddings. Latin script, lowercase, without sizes,
//     units, packaging or punctuation, keeping diacritics
//     ("čokolada milka"). Diacritics carry meaning, and embedding models
//     do noticeably worse without them.
//   - Key: Text with diacritics folded ("cokolada milka"), for exact
//     matching against names printed without them.
package productname

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Name is a normalized product name.
type Name struct {
	// Text is for embeddings: Latin script, lowercase, diacritics kept.
	Text string
	// Key is for exact matching: Text with diacritics folded (č→c, đ→dj).
	Key string
}

// Normalize normalizes a receipt item name; see the package documentation.
func Normalize(name string) Name {
	// Compose combining marks (c + ̌ → č) so each letter is one rune.
	name = norm.NFC.String(name)
	name = strings.ToLower(transliterate(name))
	name = dropShortParentheses(name)

	var words []string
	for _, w := range strings.FieldsFunc(name, isSeparator) {
		w = strings.Trim(w, ".,")
		if w == "" || isNoise(w) {
			continue
		}

		words = append(words, w)
	}

	text := strings.Join(words, " ")

	return Name{Text: text, Key: fold(text)}
}

// cyrillic maps Serbian Cyrillic to Latin, one letter to one or two.
var cyrillic = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'ђ': "đ", 'е': "e",
	'ж': "ž", 'з': "z", 'и': "i", 'ј': "j", 'к': "k", 'л': "l", 'љ': "lj",
	'м': "m", 'н': "n", 'њ': "nj", 'о': "o", 'п': "p", 'р': "r", 'с': "s",
	'т': "t", 'ћ': "ć", 'у': "u", 'ф': "f", 'х': "h", 'ц': "c", 'ч': "č",
	'џ': "dž", 'ш': "š",
}

func transliterate(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		if lat, ok := cyrillic[unicode.ToLower(r)]; ok {
			b.WriteString(lat)
			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}

// dropShortParentheses removes short parenthesized groups such as tax
// labels ("(Ђ)", "(A)"), keeping longer ones that may be part of the name.
func dropShortParentheses(s string) string {
	var b strings.Builder

	for {
		open := strings.IndexByte(s, '(')
		if open < 0 {
			break
		}

		end := strings.IndexByte(s[open:], ')')
		if end < 0 {
			break
		}

		inner := s[open+1 : open+end]
		b.WriteString(s[:open])
		if len([]rune(strings.TrimSpace(inner))) > 3 {
			b.WriteString(" " + inner + " ")
		} else {
			b.WriteByte(' ')
		}

		s = s[open+end+1:]
	}

	b.WriteString(s)

	return b.String()
}

// isSeparator splits words on anything but letters, digits and the
// characters that belong inside sizes (0,5 1.5 2,8% 6x0.5).
func isSeparator(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ',' && r != '.' && r != '%'
}

// units follow a number ("500g", "1,5l", "60w").
var units = map[string]bool{
	"g": true, "gr": true, "kg": true, "mg": true,
	"l": true, "lit": true, "ml": true, "cl": true, "dl": true,
	"m": true, "cm": true, "mm": true, "m2": true, "m3": true,
	"w": true, "kw": true, "v": true, "mah": true,
}

// standaloneUnits are dropped even on their own ("HLEB 500 G"). Short
// units like "m" or "mm" stay, as they are often part of a name.
var standaloneUnits = map[string]bool{
	"g": true, "gr": true, "kg": true, "l": true, "lit": true, "ml": true,
}

// packaging words carry no product meaning.
var packaging = map[string]bool{
	"kom": true, "kom.": true, "kut": true, "pak": true, "pck": true,
	"pk": true, "pet": true, "x": true,
}

// isNoise reports whether a word is a size, quantity, unit or packaging:
// "500g", "1,5l", "2,8%", "6x0,5l", "x6", "1kg", "kom", "123".
func isNoise(w string) bool {
	if standaloneUnits[w] || packaging[w] {
		return true
	}

	// "x6", "6x", "6x0,5l": a multiplier with an optional size.
	if strings.HasPrefix(w, "x") && isSize(w[1:]) {
		return true
	}

	if a, b, ok := strings.Cut(w, "x"); ok && isNumber(a) && (b == "" || isSize(b)) {
		return true
	}

	return isSize(w)
}

// isSize reports whether w is a number with an optional unit or percent
// sign: "500", "500g", "0,5l", "2.8%".
func isSize(w string) bool {
	i := 0
	for i < len(w) && (w[i] >= '0' && w[i] <= '9' || w[i] == ',' || w[i] == '.') {
		i++
	}

	if !isNumber(w[:i]) {
		return false
	}

	rest := w[i:]

	return rest == "" || rest == "%" || units[rest] || packaging[rest]
}

func isNumber(s string) bool {
	digits := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits = true
		case r == ',' || r == '.':
		default:
			return false
		}
	}

	return digits
}

var folds = strings.NewReplacer("č", "c", "ć", "c", "š", "s", "ž", "z", "đ", "dj")

// fold removes Serbian diacritics, then any other combining marks
// (é → e), for matching names printed without them.
func fold(s string) string {
	s = folds.Replace(s)

	var b strings.Builder
	b.Grow(len(s))

	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}

		b.WriteRune(r)
	}

	return norm.NFC.String(b.String())
}
