package orcavisual

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"snegir-3-stilya-22dec.html":       true,
		"latency_by.region-7c1e.html":      true,
		"σχέδιο.html":                      true,
		"":                                 false,
		"x.htm":                            false,
		"../x.html":                        false,
		"a/b.html":                         false,
		`a\b.html`:                         false,
		"a..b.html":                        false,
		".hidden.html":                     false,
		"con.html":                         false,
		"COM1.html":                        false,
		"a b.html":                         false,
		strings.Repeat("a", 124) + ".html": false,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func scratch(t *testing.T) (root, chat string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "chat-scratch")
	chat = filepath.Join(root, "e3e5502ae8f119119a0da83ef13b6128")
	if err := os.MkdirAll(chat, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, chat
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindTakesTheNewestOfTheName(t *testing.T) {
	root, chat := scratch(t)
	other := filepath.Join(root, "0123456789abcdef0123456789abcdef")
	write(t, filepath.Join(chat, "v.html"), "old")
	write(t, filepath.Join(other, "v.html"), "new")
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(chat, "v.html"), old, old)
	// A folder that is not a chat's is not looked in.
	write(t, filepath.Join(root, "notachat", "w.html"), "x")

	got, err := Find([]string{root, filepath.Join(t.TempDir(), "absent")}, "v.html")
	if err != nil || got != filepath.Join(other, "v.html") {
		t.Fatalf("Find = %q, %v; want the newer copy", got, err)
	}
	if _, err := Find([]string{root}, "w.html"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a page outside a chat folder was found: %v", err)
	}
	if _, err := Find([]string{root}, "../v.html"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a path was taken for a name: %v", err)
	}
}

func TestBuildPutsInThePicturesItNames(t *testing.T) {
	_, chat := scratch(t)
	project := t.TempDir()
	write(t, filepath.Join(chat, "s1.jpg"), "JPEG1")
	write(t, filepath.Join(chat, "shots", "bg.png"), "PNG")
	write(t, filepath.Join(project, "frame.webp"), "WEBP")
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret.png"), "SECRET")
	fileURL := "file://" + filepath.ToSlash(filepath.Join(project, "frame.webp"))
	if !strings.HasPrefix(filepath.ToSlash(project), "/") {
		fileURL = "file:///" + filepath.ToSlash(filepath.Join(project, "frame.webp")) // C:/…
	}
	page := `<!doctype html><div style="background:url('shots/bg.png')">` +
		`<img src="s1.jpg"><img src='s1.jpg'>` +
		`<img src="` + fileURL + `">` +
		`<img src="` + filepath.Join(outside, "secret.png") + `">` +
		`<img src="gone.png"><img src="https://example.com/x.png"><img src="data:image/png;base64,AA=="></div>`
	write(t, filepath.Join(chat, "v.html"), page)

	got, err := Build(filepath.Join(chat, "v.html"), project)
	if err != nil {
		t.Fatal(err)
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for _, want := range []string{
		`url("data:image/png;base64,` + b64("PNG") + `")`,
		`src="data:image/jpeg;base64,` + b64("JPEG1") + `"`,
		`src="data:image/webp;base64,` + b64("WEBP") + `"`,
		`src="https://example.com/x.png"`,
		`src="data:image/png;base64,AA=="`,
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Count(got.HTML, b64("JPEG1")) != 2 {
		t.Errorf("both references to s1.jpg should be filled in")
	}
	if strings.Contains(got.HTML, b64("SECRET")) {
		t.Fatal("a picture outside the page's and the session's folders was read")
	}
	if len(got.Missing) != 2 || got.Missing[1] != "gone.png" {
		t.Errorf("missing = %v, want the outside picture and gone.png", got.Missing)
	}
	if !strings.Contains(got.HTML, placeholder) {
		t.Error("a missing picture should show the placeholder")
	}
}

func TestBuildRefusesALargePage(t *testing.T) {
	_, chat := scratch(t)
	write(t, filepath.Join(chat, "big.html"), strings.Repeat("x", MaxPage+1))
	if _, err := Build(filepath.Join(chat, "big.html")); err == nil {
		t.Fatal("a page over the limit was read")
	}
}

func TestBuildDoesNotFollowALinkOut(t *testing.T) {
	_, chat := scratch(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret.png"), "SECRET")
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(chat, "link.png")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	write(t, filepath.Join(chat, "v.html"), `<img src="link.png">`)
	got, err := Build(filepath.Join(chat, "v.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, base64.StdEncoding.EncodeToString([]byte("SECRET"))) {
		t.Fatal("a link out of the folder was followed")
	}
}
