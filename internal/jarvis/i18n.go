package jarvis

import (
	"embed"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
)

// The words Jarvis writes, in the person's language (ADR-128). Every message
// is stored as facts and put into words when it is read, so changing the
// language rewords the whole thread.
//
// A catalog is a flat JSON object, key → template, one file per language
// under locales/. A template names its values in braces: "{project}". A key
// may have variants, looked up most specific first:
//
//	<key>.<formal|informal>.<m|f|n>, <key>.<formal|informal>, <key>.<m|f|n>, <key>
//
// so a language with no grammatical gender or register (English) writes the
// bare key, and one with them (Russian: the informal and formal "you", the
// speaker's past tense agreeing with the listener) writes only the variants
// it needs. A count picks a plural form first: <key>.<one|few|many|other>.
// A key missing in a language falls back to English, and a key missing there
// is shown as itself, so a gap is visible and never a crash.
//
// The Russian catalog is ASCII: every non-ASCII character is a JSON \u
// escape. The repository holds no Cyrillic (CLAUDE.md rule 5, `make
// lang-check`); the escaped catalog is product data, decoded only by the
// JSON reader (ADR-128 says why this is the one place it is allowed).

//go:embed locales/*.json
var localeFS embed.FS

// Languages Jarvis speaks.
const (
	LangEN = "en"
	LangRU = "ru"
)

// Genders, of the person Jarvis speaks to.
const (
	GenderMasculine = "m"
	GenderFeminine  = "f"
	GenderNeutral   = "n"
)

var (
	catalogOnce sync.Once
	catalogs    map[string]map[string]string
)

func loadCatalogs() {
	catalogs = map[string]map[string]string{}
	for _, lang := range []string{LangEN, LangRU} {
		raw, err := localeFS.ReadFile("locales/" + lang + ".json")
		if err != nil {
			continue
		}
		m := map[string]string{}
		if json.Unmarshal(raw, &m) == nil {
			catalogs[lang] = m
		}
	}
}

func catalog(lang string) map[string]string {
	catalogOnce.Do(loadCatalogs)
	return catalogs[lang]
}

// Voice is how Jarvis speaks to the person: the language, the formal or
// informal "you", and the grammatical gender it addresses them in (neutral
// phrasing when it is not known).
type Voice struct {
	Lang   string `json:"lang"`
	Formal bool   `json:"formal"`
	Gender string `json:"gender"`
}

// Normal is v with unknown values replaced: English, neutral.
func (v Voice) Normal() Voice {
	if v.Lang != LangRU {
		v.Lang = LangEN
	}
	switch v.Gender {
	case GenderMasculine, GenderFeminine:
	default:
		v.Gender = GenderNeutral
	}
	return v
}

// T is the template for key in v's language, with vals filled in.
func (v Voice) T(key string, vals ...string) string {
	return fill(v.lookup(key), vals)
}

// N is T for a count: the plural form for n is picked, and {n} is n.
func (v Voice) N(key string, n int, vals ...string) string {
	t := v.lookup(key + "." + pluralForm(v.Normal().Lang, n))
	if t == key+"."+pluralForm(v.Normal().Lang, n) {
		t = v.lookup(key)
	}
	return fill(t, append([]string{"n", strconv.Itoa(n)}, vals...))
}

func (v Voice) lookup(key string) string {
	v = v.Normal()
	reg := "informal"
	if v.Formal {
		reg = "formal"
	}
	tries := []string{key + "." + reg + "." + v.Gender, key + "." + reg, key + "." + v.Gender, key}
	for _, lang := range []string{v.Lang, LangEN} {
		c := catalog(lang)
		for _, k := range tries {
			if t, ok := c[k]; ok {
				return t
			}
		}
	}
	return key
}

// fill replaces {name} with its value; vals are name, value pairs.
func fill(t string, vals []string) string {
	if !strings.Contains(t, "{") {
		return t
	}
	pairs := make([]string, 0, len(vals))
	for i := 0; i+1 < len(vals); i += 2 {
		pairs = append(pairs, "{"+vals[i]+"}", vals[i+1])
	}
	return strings.NewReplacer(pairs...).Replace(t)
}

// pluralForm is the CLDR plural category of n: English one/other; Russian
// one (1, 21, 31 …), few (2–4, 22–24 …), many (the rest).
func pluralForm(lang string, n int) string {
	if n < 0 {
		n = -n
	}
	if lang == LangRU {
		switch m10, m100 := n%10, n%100; {
		case m10 == 1 && m100 != 11:
			return "one"
		case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
			return "few"
		default:
			return "many"
		}
	}
	if n == 1 {
		return "one"
	}
	return "other"
}
