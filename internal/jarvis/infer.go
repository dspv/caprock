package jarvis

import (
	"strings"
	"unicode"
)

// Inferring how to speak to the person from what they typed (ADR-128): their
// own prompts — never an injected one — read on this machine; nothing leaves
// it. The language is the script most of their prompts are written in; the
// grammatical gender, for Russian, is the ending of the past-tense verbs and
// short adjectives they use of themselves right after the first-person
// pronoun ("I did", "I am ready"), kept only when it is clear.

// Inferred is what the prompts say, with how sure it is.
type Inferred struct {
	Lang string `json:"lang"`
	// LangConfidence is the share of the prompts that voted for Lang (0–1).
	LangConfidence float64 `json:"lang_confidence"`
	// Gender is m, f, or n when the evidence is too thin or split.
	Gender string `json:"gender"`
	// GenderConfidence is the share of the gendered forms that agree (0–1);
	// GenderEvidence how many such forms were found.
	GenderConfidence float64 `json:"gender_confidence"`
	GenderEvidence   int     `json:"gender_evidence"`
	// Prompts is how many prompts were read.
	Prompts int `json:"prompts"`
}

const (
	// genderMinEvidence and genderMinShare: a gender is inferred from at least
	// this many first-person forms, of which at least this share agree.
	genderMinEvidence = 3
	genderMinShare    = 0.8
	// promptRunes bounds how much of one prompt is read.
	promptRunes = 2000
)

// Russian letters the inference reads, as escapes (no Cyrillic in the repo).
const (
	ruI      = "\u044f"       // the first-person pronoun
	ruL      = "\u043b"       // the masculine past-tense ending
	ruLa     = "\u043b\u0430" // the feminine past-tense ending
	ruLsya   = "\u043b\u0441\u044f"
	ruLas    = "\u043b\u0430\u0441\u044c"
	ruA      = "\u0430" // a feminine short-adjective ending
	ruNe     = "\u043d\u0435"
	ruZhe    = "\u0436\u0435"
	ruUzhe   = "\u0443\u0436\u0435"
	ruTozhe  = "\u0442\u043e\u0436\u0435"
	ruVot    = "\u0432\u043e\u0442"
	ruTak    = "\u0442\u0430\u043a"
	ruProsto = "\u043f\u0440\u043e\u0441\u0442\u043e"
	ruVsyo   = "\u0432\u0441\u0451"
	ruVse    = "\u0432\u0441\u0435"
)

// shortAdjectives are the masculine stems of the short adjectives a person
// says of themselves: ready, sure, glad, obliged, tired, busy, agreed. The
// feminine adds the ending a.
var shortAdjectives = map[string]bool{
	"\u0433\u043e\u0442\u043e\u0432":                   true,
	"\u0443\u0432\u0435\u0440\u0435\u043d":             true,
	"\u0440\u0430\u0434":                               true,
	"\u0434\u043e\u043b\u0436\u0435\u043d":             true,
	"\u0443\u0441\u0442\u0430\u043b":                   true,
	"\u0437\u0430\u043d\u044f\u0442":                   true,
	"\u0441\u043e\u0433\u043b\u0430\u0441\u0435\u043d": true,
}

// fillers may stand between the pronoun and its verb ("I already did", "I
// did not", "I just asked").
var fillers = map[string]bool{ruNe: true, ruZhe: true, ruUzhe: true, ruTozhe: true, ruVot: true, ruTak: true, ruProsto: true, ruVsyo: true, ruVse: true}

// Infer reads the prompts, newest first or in any order.
func Infer(prompts []string) Inferred {
	out := Inferred{Lang: LangEN, Gender: GenderNeutral}
	var ru, en, m, f int
	for _, p := range prompts {
		p = typedPart(p)
		if p == "" {
			continue
		}
		out.Prompts++
		cyr, lat := scripts(p)
		switch {
		case cyr == 0 && lat == 0:
			continue
		case cyr >= lat:
			ru++
		default:
			en++
		}
		if cyr > 0 {
			pm, pf := genderForms(p)
			m += pm
			f += pf
		}
	}
	if ru+en == 0 {
		return out
	}
	if ru > en {
		out.Lang, out.LangConfidence = LangRU, float64(ru)/float64(ru+en)
	} else {
		out.LangConfidence = float64(en) / float64(ru+en)
	}
	out.GenderEvidence = m + f
	if out.Lang == LangRU && m+f > 0 {
		share, g := float64(m)/float64(m+f), GenderMasculine
		if f > m {
			share, g = float64(f)/float64(m+f), GenderFeminine
		}
		out.GenderConfidence = share
		if m+f >= genderMinEvidence && share >= genderMinShare {
			out.Gender = g
		}
	}
	return out
}

// typedPart is what the person wrote of a prompt: code blocks, quoted
// lines, tags and pasted logs say nothing about them. A prompt that is all
// an injected block (a task notification, a command's output) is "".
func typedPart(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || strings.HasPrefix(p, "<") || strings.HasPrefix(p, "Caveat:") || strings.HasPrefix(p, "[Request interrupted") ||
		strings.HasPrefix(p, "This session is being continued") {
		return ""
	}
	var b strings.Builder
	fence := false
	for _, line := range strings.Split(p, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			fence = !fence
			continue
		}
		if fence || strings.HasPrefix(t, ">") || strings.HasPrefix(t, "<") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if b.Len() > promptRunes*2 {
			break
		}
	}
	return b.String()
}

// scripts counts Cyrillic and Latin letters, URLs and paths left out.
func scripts(s string) (cyr, lat int) {
	for _, w := range strings.Fields(s) {
		if strings.Contains(w, "://") || strings.Contains(w, "/") || strings.Contains(w, "_") || strings.Contains(w, ".") && len(w) > 4 {
			continue
		}
		for _, r := range w {
			switch {
			case unicode.Is(unicode.Cyrillic, r):
				cyr++
			case r < 0x250 && unicode.IsLetter(r):
				lat++
			}
		}
	}
	return cyr, lat
}

// genderForms counts the masculine and feminine forms a person uses of
// themselves: after the pronoun (with at most two fillers between), a
// past-tense verb ending in l / la (and their reflexive forms) or a short
// adjective from shortAdjectives.
func genderForms(s string) (m, f int) {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && r != '-' })
	for i, w := range words {
		if w != ruI {
			continue
		}
		for j, skipped := i+1, 0; j < len(words) && skipped <= 2; j++ {
			x := words[j]
			if fillers[x] {
				skipped++
				continue
			}
			// The first word past the fillers decides; it may show nothing.
			if g := formOf(x); g == GenderMasculine {
				m++
			} else if g == GenderFeminine {
				f++
			}
			break
		}
	}
	return m, f
}

// formOf is the gender a word shows, "" when it shows none.
func formOf(w string) string {
	r := []rune(w)
	if len(r) < 3 {
		return ""
	}
	switch {
	case strings.HasSuffix(w, ruLas):
		return GenderFeminine
	case strings.HasSuffix(w, ruLsya):
		return GenderMasculine
	case strings.HasSuffix(w, ruLa) && len(r) >= 4:
		return GenderFeminine
	case strings.HasSuffix(w, ruL):
		return GenderMasculine
	case shortAdjectives[w]:
		return GenderMasculine
	case strings.HasSuffix(w, ruA) && shortAdjectives[strings.TrimSuffix(w, ruA)]:
		return GenderFeminine
	}
	return ""
}
