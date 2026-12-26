package expenses

import (
	"strings"
	"unicode"
)

// Matching what was typed against names (merchants, items, categories),
// the Serbian way, in two forms; a name matches either:
//
//   - It contains what was typed, both folded: Cyrillic as Latin, and
//     without diacritics or case, so "cokolada", "čokolada" and
//     "ЧОКОЛАДА" are all the same. Finds parts of words ("gurt"), from
//     three characters on (see matching).
//   - It has every word typed, in any order, in any of its forms: both
//     go through Postgres's Serbian stemmer, and each typed word may be
//     the start of one (prefix), so "kafe mlev" finds "Mlevena kafa" and
//     "jaja" finds "JAJE". Punctuation separates words, as receipts glue
//     them ("COKOL.MLECNA", "natur/KOM/0144376").

// Serbian Cyrillic letters and their folded Latin, as sitnis_fold has
// them: one letter each (Đ is replaced by Dj afterwards); Љ, Њ and Џ,
// which become two, are replaced before.
const (
	cyrillicLetters = "АБВГДЂЕЖЗИЈКЛМНОПРСТЋУФХЦЧШабвгдђежзијклмнопрстћуфхцчш"
	cyrillicLatin   = "ABVGDĐEZZIJKLMNOPRSTCUFHCCSabvgdđezzijklmnoprstcufhccs"
)

// fold is the SQL for column folded: Serbian Cyrillic written in Latin,
// diacritics dropped (Đ and đ as Dj and dj). What is left is ASCII, whose
// case ILIKE ignores in any collation. sitnis_fold is defined, and
// indexed, in docker/provision/01-schema.sql; foldText does the same in
// Go.
func fold(column string) string {
	return `sitnis_fold(` + column + `)`
}

var folded = func() map[rune]string {
	m := map[rune]string{
		'Љ': "Lj", 'љ': "lj", 'Њ': "Nj", 'њ': "nj", 'Џ': "Dz", 'џ': "dz",
		'Č': "C", 'Ć': "C", 'Ž': "Z", 'Š': "S", 'č': "c", 'ć': "c", 'ž': "z", 'š': "s",
		'Đ': "Dj", 'đ': "dj",
	}
	lat := []rune(cyrillicLatin)
	for i, r := range []rune(cyrillicLetters) {
		if out, ok := m[lat[i]]; ok {
			m[r] = out
			continue
		}

		m[r] = string(lat[i])
	}

	return m
}()

// foldText folds s as fold does in SQL.
func foldText(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		if out, ok := folded[r]; ok {
			b.WriteString(out)
			continue
		}

		b.WriteRune(r)
	}

	return b.String()
}

// foldPattern is the ILIKE pattern of what was typed, folded as fold
// does, so "cokolada" finds ČOKOLADA and "djak" Đak.
func foldPattern(q string) string {
	return likePattern(foldText(q))
}

// minContains is the shortest text, folded, that is also looked for
// inside words: pg_trgm's indexes need three characters.
const minContains = 3

// maxTerms is how many typed words the stemmed match looks for.
const maxTerms = 8

// terms is the tsquery for the words of q: each folded and lower-case,
// of letters and digits only (so safe in tsquery syntax), as a prefix,
// all of them required. Single characters are left out, as they'd be the
// start of nearly everything; "" when no word is left.
func terms(q string) string {
	words := strings.FieldsFunc(strings.ToLower(foldText(q)), func(r rune) bool {
		return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r))
	})

	var out []string
	for _, w := range words {
		if len(w) < 2 {
			continue
		}

		out = append(out, w+":*")
		if len(out) == maxTerms {
			break
		}
	}

	return strings.Join(out, " & ")
}

// words is the SQL for column's stemmed words: folded, punctuation as
// spaces, through the Serbian stemmer (sitnis_words, indexed too).
func words(column string) string {
	return `sitnis_words(` + column + `)`
}

// matching is the SQL condition, with its parameters, that column
// matches what was typed q (see the top of this file).
//
// Below minContains characters only the start of a word matches ("ma"
// finds Maxi and Margarin, not "Tomate"): that is the likelier meaning
// so early, and the trigram index can't answer a shorter substring, so
// the search would read every row.
func matching(column, q string) (string, []any) {
	contains := fold(column) + ` ILIKE ? ESCAPE '\'`
	t := terms(q)
	if t == "" {
		return contains, []any{foldPattern(q)}
	}

	if len([]rune(strings.TrimSpace(foldText(q)))) < minContains {
		return words(column) + ` @@ to_tsquery('serbian', ?)`, []any{t}
	}

	return `(` + contains + ` OR ` + words(column) + ` @@ to_tsquery('serbian', ?))`, []any{foldPattern(q), t}
}

// match adds to c that column matches q.
func (c *conditions) match(column, q string) {
	cond, args := matching(column, q)
	c.add(cond, args...)
}
