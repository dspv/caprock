package jarvis

import (
	"strings"
	"testing"
	"unicode"
)

// Every English key has a Russian one (bare, or a plural or voice variant),
// and the Russian catalog file is plain ASCII (lang-check).
func TestCatalogsComplete(t *testing.T) {
	en, ru := catalog(LangEN), catalog(LangRU)
	if len(en) == 0 || len(ru) == 0 {
		t.Fatalf("catalogs not loaded: en %d, ru %d", len(en), len(ru))
	}
	base := func(k string) string {
		for _, s := range []string{".one", ".other", ".few", ".many", ".formal", ".informal", ".m", ".f", ".n"} {
			k = strings.TrimSuffix(k, s)
		}
		return k
	}
	have := map[string]bool{}
	for k := range ru {
		have[base(base(base(k)))] = true
	}
	for k := range en {
		if !have[base(k)] {
			t.Errorf("ru lacks %s", k)
		}
	}
	raw, err := localeFS.ReadFile("locales/ru.json")
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range string(raw) {
		if r > unicode.MaxASCII {
			t.Fatalf("ru.json is not ASCII at byte %d", i)
		}
	}
}

func TestVoiceLookup(t *testing.T) {
	en := Voice{Lang: LangEN}
	if got := en.T("need.ci", "branch", "main", "project", "web"); got != "CI is red on main in web." {
		t.Fatalf("en: %q", got)
	}
	if got := en.N("brief.finished", 1); got != "1 session finished." {
		t.Fatalf("en one: %q", got)
	}
	if got := en.N("brief.finished", 4); got != "4 sessions finished." {
		t.Fatalf("en other: %q", got)
	}
	// Russian plural forms: 1, 3, 5, 21.
	ru := Voice{Lang: LangRU}
	forms := map[int]string{1: "one", 3: "few", 5: "many", 21: "one", 12: "many", 22: "few"}
	for n, want := range forms {
		if got := pluralForm(LangRU, n); got != want {
			t.Errorf("ru plural %d = %s, want %s", n, got, want)
		}
	}
	if a, b := ru.N("brief.finished", 1), ru.N("brief.finished", 5); a == b || !strings.Contains(a, "1") || !strings.Contains(b, "5") {
		t.Fatalf("ru plural text: %q %q", a, b)
	}
	// The gendered line differs by gender, and neutral differs from both;
	// formal differs from informal.
	m := Voice{Lang: LangRU, Gender: GenderMasculine}.T("reply.free_text")
	f := Voice{Lang: LangRU, Gender: GenderFeminine}.T("reply.free_text")
	n := Voice{Lang: LangRU}.T("reply.free_text")
	formal := Voice{Lang: LangRU, Formal: true, Gender: GenderMasculine}.T("reply.free_text")
	if m == f || m == n || f == n || formal == m || formal == n {
		t.Fatalf("variants not distinct: %q %q %q %q", m, f, n, formal)
	}
	// A missing key shows as itself; an unknown language is English.
	if got := en.T("no.such.key"); got != "no.such.key" {
		t.Fatalf("missing: %q", got)
	}
	if got := (Voice{Lang: "xx"}).T("action.allow"); got != "Allow" {
		t.Fatalf("unknown language: %q", got)
	}
}
