package userinstall

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sumOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// vendor serves what nodejs.org and github.com serve, from memory, and
// records every path asked.
type vendor struct {
	files map[string][]byte
	asked []string
}

func (v *vendor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v.asked = append(v.asked, r.URL.Path)
	if r.URL.Path == "/cli/cli/releases/latest" {
		w.Header().Set("Location", "https://github.com/cli/cli/releases/tag/v2.106.1")
		w.WriteHeader(http.StatusFound)
		return
	}
	if r.URL.Path == "/openai/codex/releases/latest" {
		w.Header().Set("Location", "https://github.com/openai/codex/releases/tag/rust-v0.175.0")
		w.WriteHeader(http.StatusFound)
		return
	}
	b, ok := v.files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write(b)
}

type paths struct{ added []string }

func (p *paths) add(dir string) (bool, error) {
	p.added = append(p.added, dir)
	return true, nil
}

func options(t *testing.T, base string, p *paths) (Options, string) {
	t.Helper()
	root := t.TempDir()
	local, roaming := filepath.Join(root, "Local"), filepath.Join(root, "Roaming")
	return Options{
		GOOS: "windows", GOARCH: "amd64",
		LocalAppData: local, AppData: roaming,
		NodeBase: base + "/dist", GitHubBase: base,
		AddPath: p.add,
	}, local
}

func TestInstallNodeLTS(t *testing.T) {
	archive := zipOf(t, map[string]string{
		"node-v24.11.1-win-x64/node.exe":                       "node",
		"node-v24.11.1-win-x64/npm.cmd":                        "npm",
		"node-v24.11.1-win-x64/node_modules/npm/package.json":  "{}",
		"elsewhere/not-ours.txt":                               "x",
		"node-v24.11.1-win-x64/../../escape.txt":               "x",
		"node-v24.11.1-win-x64/node_modules/../../../evil.dll": "x",
	})
	v := &vendor{files: map[string][]byte{
		"/dist/index.json": []byte(`[
			{"version":"v25.2.0","lts":false,"files":["win-x64-zip"]},
			{"version":"v24.11.1","lts":"Krypton","files":["linux-x64","win-x64-zip"]}
		]`),
		"/dist/v24.11.1/SHASUMS256.txt":            []byte("0000000000000000000000000000000000000000000000000000000000000000  node-v24.11.1.tar.gz\n" + sumOf(archive) + "  node-v24.11.1-win-x64.zip\n"),
		"/dist/v24.11.1/node-v24.11.1-win-x64.zip": archive,
	}}
	srv := httptest.NewServer(v)
	defer srv.Close()
	p := &paths{}
	o, local := options(t, srv.URL, p)
	var said []string
	o.Say = func(s string) { said = append(said, s) }
	res, err := Install(context.Background(), Node, o)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(local, "Programs", "nodejs")
	if res.Dir != dir || res.Source.Version != "24.11.1" {
		t.Fatalf("result: %+v", res)
	}
	for _, f := range []string{"node.exe", "npm.cmd", filepath.Join("node_modules", "npm", "package.json")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s not installed: %v", f, err)
		}
	}
	for _, f := range []string{filepath.Join(local, "escape.txt"), filepath.Join(local, "evil.dll"), filepath.Join(dir, "not-ours.txt")} {
		if _, err := os.Stat(f); err == nil {
			t.Fatalf("%s was written", f)
		}
	}
	// Its folder and npm's global folder go on the user's PATH, nothing else.
	if len(p.added) != 2 || p.added[0] != dir || p.added[1] != filepath.Join(o.AppData, "npm") {
		t.Fatalf("added to PATH: %q", p.added)
	}
	if !strings.Contains(strings.Join(said, "\n"), "SHA-256 matches") {
		t.Fatalf("said: %q", said)
	}
	// No download is left behind.
	left, _ := filepath.Glob(filepath.Join(local, "Programs", ".caprock-download-*"))
	if len(left) != 0 {
		t.Fatalf("left: %q", left)
	}
}

func TestInstallGitHubCLIFromItsLatestRelease(t *testing.T) {
	archive := zipOf(t, map[string]string{"bin/gh.exe": "gh", "LICENSE": "MIT"})
	base := "/cli/cli/releases/download/v2.106.1/"
	v := &vendor{files: map[string][]byte{
		base + "gh_2.106.1_checksums.txt":     []byte(sumOf(archive) + "  gh_2.106.1_windows_amd64.zip\n"),
		base + "gh_2.106.1_windows_amd64.zip": archive,
	}}
	srv := httptest.NewServer(v)
	defer srv.Close()
	p := &paths{}
	o, local := options(t, srv.URL, p)
	// An earlier copy put there the same way is replaced.
	old := filepath.Join(local, "Programs", "GitHub CLI")
	if err := os.MkdirAll(filepath.Join(old, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "bin", "stale.exe"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Install(context.Background(), GH, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source.Version != "2.106.1" {
		t.Fatalf("version %q", res.Source.Version)
	}
	if b, err := os.ReadFile(filepath.Join(old, "bin", "gh.exe")); err != nil || string(b) != "gh" {
		t.Fatalf("gh.exe: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(old, "bin", "stale.exe")); err == nil {
		t.Fatal("the earlier copy was kept")
	}
	if len(p.added) != 1 || p.added[0] != filepath.Join(old, "bin") {
		t.Fatalf("added to PATH: %q", p.added)
	}
	// Only the vendor's own paths were asked.
	for _, a := range v.asked {
		if a != "/cli/cli/releases/latest" && !strings.HasPrefix(a, base) {
			t.Fatalf("asked %s", a)
		}
	}
}

// A download whose SHA-256 is not the vendor's is never unpacked, and
// nothing is added to the PATH.
func TestAChecksumMismatchInstallsNothing(t *testing.T) {
	archive := zipOf(t, map[string]string{"bin/gh.exe": "gh"})
	base := "/cli/cli/releases/download/v2.106.1/"
	v := &vendor{files: map[string][]byte{
		base + "gh_2.106.1_checksums.txt":     []byte(sumOf([]byte("something else")) + "  gh_2.106.1_windows_amd64.zip\n"),
		base + "gh_2.106.1_windows_amd64.zip": archive,
	}}
	srv := httptest.NewServer(v)
	defer srv.Close()
	p := &paths{}
	o, local := options(t, srv.URL, p)
	_, err := Install(context.Background(), GH, o)
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("err: %v", err)
	}
	if _, err := os.Stat(filepath.Join(local, "Programs", "GitHub CLI")); err == nil {
		t.Fatal("unpacked anyway")
	}
	if len(p.added) != 0 {
		t.Fatalf("added to PATH: %q", p.added)
	}
	// An archive the checksum file does not list is refused too.
	v.files[base+"gh_2.106.1_checksums.txt"] = []byte(sumOf(archive) + "  gh_2.106.1_linux_amd64.tar.gz\n")
	if _, err := Install(context.Background(), GH, o); err == nil || !strings.Contains(err.Error(), "does not list") {
		t.Fatalf("unlisted: %v", err)
	}
}

func TestInstallOnlyOnWindows(t *testing.T) {
	_, err := Install(context.Background(), Node, Options{GOOS: "darwin", AddPath: (&paths{}).add, LocalAppData: t.TempDir()})
	if !errors.Is(err, ErrNotWindows) {
		t.Fatalf("err: %v", err)
	}
	if _, err := Resolve(context.Background(), "rust", Options{GOOS: "windows"}); err == nil {
		t.Fatal("an unknown tool resolved")
	}
}

func TestResolveNamesTheVendorsFiles(t *testing.T) {
	v := &vendor{files: map[string][]byte{"/dist/index.json": []byte(`[{"version":"v24.11.1","lts":"Krypton","files":["win-arm64-zip"]}]`)}}
	srv := httptest.NewServer(v)
	defer srv.Close()
	src, err := Resolve(context.Background(), Node, Options{GOOS: "windows", GOARCH: "arm64", NodeBase: srv.URL + "/dist", GitHubBase: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if src.URL != srv.URL+"/dist/v24.11.1/node-v24.11.1-win-arm64.zip" || src.SumsURL != srv.URL+"/dist/v24.11.1/SHASUMS256.txt" || src.Strip != "node-v24.11.1-win-arm64" {
		t.Fatalf("%+v", src)
	}
	gh, err := Resolve(context.Background(), GH, Options{GOOS: "windows", GOARCH: "amd64", GitHubBase: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if gh.URL != srv.URL+"/cli/cli/releases/download/v2.106.1/gh_2.106.1_windows_amd64.zip" {
		t.Fatalf("%+v", gh)
	}
	// The real addresses are the vendors' own.
	if NodeDist != "https://nodejs.org/dist" || GitHub != "https://github.com" {
		t.Fatal("a download host changed: say so in ADR-108's 2026-12-10 amendment")
	}
}

func TestSumForAndEntryPath(t *testing.T) {
	h := strings.Repeat("ab", 32)
	if SumFor(h+" *a.zip\nzz  b.zip\n", "a.zip") != h || SumFor("zz  b.zip", "b.zip") != "" {
		t.Fatal("SumFor")
	}
	for _, c := range []struct {
		name, strip string
		ok          bool
	}{
		{"top/bin/x.exe", "top", true},
		{"top/../x", "top", false},
		{"other/x", "top", false},
		{"/abs", "", false},
		{"C:/x", "", false},
		{`bin\gh.exe`, "", true},
	} {
		if _, ok := entryPath(c.name, c.strip); ok != c.ok {
			t.Errorf("entryPath(%q, %q) = %v", c.name, c.strip, ok)
		}
	}
}
