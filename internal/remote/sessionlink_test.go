package remote_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/remote"
)

// TestSessionLink is the shape ui/src/remote/boot.ts parseSessionLink reads:
// the phone's page, #/session/<id>, the machine's relay id and its name.
func TestSessionLink(t *testing.T) {
	host := strings.Repeat("A", 43)
	got := remote.SessionLink("https://m.caprock.dev/", host, "studio", "3f2a-1")
	want := "https://m.caprock.dev/#/session/3f2a-1?machine=" + host + "&name=studio"
	if got != want {
		t.Fatalf("SessionLink = %s, want %s", got, want)
	}
	// A long name is clipped as a pairing link's is; an odd id is escaped.
	long := remote.SessionLink("https://m.caprock.dev", host, strings.Repeat("é", 30), "a b")
	frag := long[strings.Index(long, "#")+1:]
	path, query, _ := strings.Cut(frag, "?")
	if path != "/session/a%20b" {
		t.Errorf("path = %q", path)
	}
	q, err := url.ParseQuery(query)
	if err != nil || len([]rune(q.Get("name"))) != 24 || q.Get("machine") != host {
		t.Errorf("query = %v (%v)", q, err)
	}
	if q := remote.SessionLink("https://m.caprock.dev", host, "", "x"); strings.Contains(q, "name=") {
		t.Errorf("no name, no name=: %s", q)
	}
}
