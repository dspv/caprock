package store

import (
	"strings"
	"unicode/utf8"
)

// Cyrillic in Latin letters (ADR-112; 03-contracts.md § 2nd Brain,
// *Search*). The extraction writes keywords in English and names in Latin
// letters too, so a query typed in Cyrillic for a product finds next to
// nothing: one memory for the Cyrillic spelling of a product the Latin one
// found 490 times (a review of the owner's brain, 2026-11-28). A folded
// Cyrillic word is therefore also looked for in Latin letters, as an extra
// form weighing what a synonym does, and a stored Cyrillic word is kept in
// Latin letters beside it in the search column. It is a light, readable
// transliteration, not a standard one: a name's English spelling often
// differs (k or c), which the second form, prefixes and close matches pick
// up.
//
// The letters are written as code points: the repository is English only,
// and `make lang-check` rejects Cyrillic in a source file.

// brainTranslitTable maps folded (lower-case, accents dropped: a short i
// folds to the plain one) Cyrillic letters to Latin.
var brainTranslitTable = map[rune]string{
	0x430: "a", 0x431: "b", 0x432: "v", 0x433: "g", 0x434: "d", 0x435: "e",
	0x436: "zh", 0x437: "z", 0x438: "i", 0x439: "i", 0x43a: "k", 0x43b: "l",
	0x43c: "m", 0x43d: "n", 0x43e: "o", 0x43f: "p", 0x440: "r", 0x441: "s",
	0x442: "t", 0x443: "u", 0x444: "f", 0x445: "h", 0x446: "ts", 0x447: "ch",
	0x448: "sh", 0x449: "sch", 0x44a: "", 0x44b: "y", 0x44c: "", 0x44d: "e",
	0x44e: "yu", 0x44f: "ya", 0x451: "e", 0x454: "ye", 0x456: "i", 0x457: "i",
	0x491: "g", 0x45e: "u",
}

const (
	cyrDe = 0x434 // the letter before zhe that makes "j"
	cyrZh = 0x436
	cyrKa = 0x43a
	cyrEs = 0x441
)

// isCyrillic reports whether r is a Cyrillic letter the table knows.
func isCyrillic(r rune) bool {
	_, ok := brainTranslitTable[r]
	return ok
}

// hasCyrillic reports whether s holds a Cyrillic letter.
func hasCyrillic(s string) bool {
	for _, r := range s {
		if r >= 0x400 && r <= 0x4ff && isCyrillic(r) {
			return true
		}
	}
	return false
}

// brainTranslit returns the Latin forms of a folded word or phrase that has
// Cyrillic in it: the plain one, and when it has a ka the one with ka as c
// and ka-es as x, the way English writes such names. nil when it has no
// Cyrillic, or no form differs from it.
func brainTranslit(w string) []string {
	if !hasCyrillic(w) {
		return nil
	}
	plain := translitWith(w, false)
	out := []string{plain}
	if strings.ContainsRune(w, cyrKa) {
		if c := translitWith(w, true); c != plain {
			out = append(out, c)
		}
	}
	return out
}

// translitWith writes w in Latin letters; english spells ka as c and
// ka-es as x. Anything that is not a Cyrillic letter is kept.
func translitWith(w string, english bool) string {
	var b strings.Builder
	b.Grow(len(w))
	rs := []rune(w)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		next := rune(0)
		if i+1 < len(rs) {
			next = rs[i+1]
		}
		switch {
		case r == cyrDe && next == cyrZh:
			b.WriteByte('j')
			i++
			continue
		case english && r == cyrKa && next == cyrEs:
			b.WriteByte('x')
			i++
			continue
		case english && r == cyrKa:
			b.WriteByte('c')
			continue
		}
		if l, ok := brainTranslitTable[r]; ok {
			b.WriteString(l)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// translitLine is a folded line's Cyrillic words in Latin letters (the
// plain form), joined by spaces, for the search column: "" when it has
// none.
func translitLine(folded string) string {
	if !hasCyrillic(folded) {
		return ""
	}
	var out []string
	eachToken(folded, func(t string) bool {
		if hasCyrillic(t) {
			if l := translitWith(t, false); l != "" && utf8.RuneCountInString(l) > 1 {
				out = append(out, l)
			}
		}
		return true
	})
	return strings.Join(out, " ")
}
