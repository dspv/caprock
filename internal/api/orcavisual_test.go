package api

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A reply's ::orca-visual line is answered with the page from Orca's scratch
// folder, its pictures put in; an unknown name or session is a 404, a path
// for a name a 400.
func TestSessionVisual(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	e.seed(t, dir)
	root := filepath.Join(t.TempDir(), "chat-scratch")
	chat := filepath.Join(root, "e3e5502ae8f119119a0da83ef13b6128")
	if err := os.MkdirAll(chat, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chat, "s1.jpg"), []byte("JPEG"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chat, "snegir.html"), []byte(`<figure><img src="s1.jpg"><figcaption>Plasticine</figcaption></figure>`), 0o644); err != nil {
		t.Fatal(err)
	}
	e.api.orcaScratchRoots = []string{root}

	var got struct {
		File    string   `json:"file"`
		HTML    string   `json:"html"`
		Missing []string `json:"missing"`
	}
	if code := e.get(t, "/v1/sessions/s1/visual?file=snegir.html", &got); code != 200 {
		t.Fatalf("visual: %d", code)
	}
	if got.File != "snegir.html" || !strings.Contains(got.HTML, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString([]byte("JPEG"))) || got.Missing == nil {
		t.Fatalf("visual = %+v", got)
	}
	for path, want := range map[string]int{
		"/v1/sessions/s1/visual?file=gone.html":      404,
		"/v1/sessions/nope/visual?file=snegir.html":  404,
		"/v1/sessions/s1/visual?file=../snegir.html": 400,
		"/v1/sessions/s1/visual":                     400,
	} {
		if code := e.get(t, path, nil); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}
}
