package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPickAComputerByNameOrID(t *testing.T) {
	ids := []string{"aa", "bb", "cc"}
	names := []string{"MacBook", "Mac mini", "macbook"}
	if i, err := pick("bb", ids, names); err != nil || i != 1 {
		t.Fatalf("by id: %d %v", i, err)
	}
	if i, err := pick("MAC MINI", ids, names); err != nil || i != 1 {
		t.Fatalf("by name, any case: %d %v", i, err)
	}
	if _, err := pick("macbook", ids, names); err == nil || !strings.Contains(err.Error(), "aa, cc") {
		t.Fatalf("two of one name must be told apart by id: %v", err)
	}
	if _, err := pick("nope", ids, names); err == nil {
		t.Fatal("an unknown name was picked")
	}
}

// Text that is no join key is refused before anything is asked of the
// daemon: no "Joining…", and the same plain words with or without Caprock
// running (here it is not: the data directory is empty).
func TestJoinRefusesTextThatIsNoKey(t *testing.T) {
	t.Setenv("CAPROCK_DATA_DIR", t.TempDir())
	for _, in := range []string{"hello", "cj1-AAAA"} {
		c := joinCmd()
		var out bytes.Buffer
		c.SetOut(&out)
		c.SetErr(&out)
		c.SetArgs([]string{in})
		err := c.Execute()
		if err == nil || !strings.Contains(err.Error(), "not a join key") {
			t.Fatalf("join %q: %v", in, err)
		}
		if strings.Contains(out.String(), "Joining") {
			t.Fatalf("join %q said it was joining: %q", in, out.String())
		}
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"MacBook":                     "MacBook",
		"Mac mini":                    "'Mac mini'",
		"it's":                        `'it'\''s'`,
		"https://m.caprock.dev/#/p?c": "'https://m.caprock.dev/#/p?c'",
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

// Linux with lingering off is told how to keep Caprock running with nobody
// logged in; nothing is said otherwise, and nothing is ever run for them.
func TestLingerNote(t *testing.T) {
	old := lingerState
	t.Cleanup(func() { lingerState = old })
	for state, want := range map[string]bool{"no": true, "yes": false, "": false} {
		lingerState = func() string { return state }
		var b bytes.Buffer
		lingerNote(&b)
		if got := strings.Contains(b.String(), "loginctl enable-linger"); got != want {
			t.Errorf("linger %q: said %q", state, b.String())
		}
	}
}
