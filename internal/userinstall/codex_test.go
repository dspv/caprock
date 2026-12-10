package userinstall

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type entry struct {
	name, body string
	mode       int64
	kind       byte
	link       string
}

func tarGz(t *testing.T, es []entry) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, e := range es {
		h := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.body)), Typeflag: e.kind, Linkname: e.link}
		if e.kind != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.kind == tar.TypeReg {
			_, _ = tw.Write([]byte(e.body))
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCodexTargetPerPlatform(t *testing.T) {
	for _, c := range []struct{ goos, goarch, want string }{
		{"linux", "amd64", "x86_64-unknown-linux-musl"},
		{"linux", "arm64", "aarch64-unknown-linux-musl"},
		{"darwin", "amd64", "x86_64-apple-darwin"},
		{"darwin", "arm64", "aarch64-apple-darwin"},
	} {
		if got, err := CodexTarget(c.goos, c.goarch); err != nil || got != c.want {
			t.Errorf("%s/%s: %q %v", c.goos, c.goarch, got, err)
		}
	}
	if _, err := CodexTarget("windows", "amd64"); err == nil || !strings.Contains(err.Error(), "npm") {
		t.Fatalf("windows: %v", err)
	}
	if _, err := CodexTarget("linux", "386"); err == nil {
		t.Fatal("a platform OpenAI does not build for resolved")
	}
}

func TestCommandPerShell(t *testing.T) {
	if got := Command("", "linux", Codex); got != "caprock setup install codex" {
		t.Fatal(got)
	}
	if got := Command("/home/it's/.local/bin/caprock", "linux", Codex); got != `'/home/it'\''s/.local/bin/caprock' setup install codex` {
		t.Fatal(got)
	}
	if got := Command(`C:\Users\o'k\caprock.exe`, "windows", Node); got != `& 'C:\Users\o''k\caprock.exe' setup install node` {
		t.Fatal(got)
	}
}

func codexVendor(t *testing.T, archive []byte, sums string) (*vendor, string) {
	t.Helper()
	base := "/openai/codex/releases/download/rust-v0.175.0/"
	v := &vendor{files: map[string][]byte{
		base + "codex-package_SHA256SUMS":                       []byte(sums),
		base + "codex-package-x86_64-unknown-linux-musl.tar.gz": archive,
	}}
	return v, base
}

func codexOptions(t *testing.T, base string) (Options, string) {
	home := t.TempDir()
	return Options{GOOS: "linux", GOARCH: "amd64", GitHubBase: base, Home: home, DataHome: filepath.Join(home, "data"), PathEnv: "/usr/bin:/bin"}, home
}

// Codex installs for the user from its latest release on github.com, checked
// against the release's own SHA256SUMS, with ~/.local/bin/codex linked to it.
func TestInstallCodexStandalone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Codex installs with npm on Windows; symbolic links need a privilege there")
	}
	archive := tarGz(t, []entry{
		{name: "bin/", kind: tar.TypeDir, mode: 0o755},
		{name: "bin/codex", body: "codex", kind: tar.TypeReg, mode: 0o755},
		{name: "./codex-path/rg", body: "rg", kind: tar.TypeReg, mode: 0o755},
		{name: "codex-resources/bwrap", body: "bwrap", kind: tar.TypeReg, mode: 0o555},
		{name: "codex-package.json", body: "{}", kind: tar.TypeReg, mode: 0o644},
		{name: "../escape", body: "x", kind: tar.TypeReg, mode: 0o644},
		{name: "bin/out", kind: tar.TypeSymlink, link: "/etc/passwd"},
	})
	v, base := codexVendor(t, archive, "1111111111111111111111111111111111111111111111111111111111111111  codex-app-server-package-x86_64-unknown-linux-musl.tar.gz\n"+sumOf(archive)+"  codex-package-x86_64-unknown-linux-musl.tar.gz\n")
	srv := httptest.NewServer(v)
	defer srv.Close()
	o, home := codexOptions(t, srv.URL)
	var said []string
	o.Say = func(s string) { said = append(said, s) }
	res, err := Install(context.Background(), Codex, o)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "data", "caprock", "codex")
	if res.Dir != dir || res.Source.Version != "0.175.0" {
		t.Fatalf("result: %+v", res)
	}
	link := filepath.Join(home, ".local", "bin", "codex")
	if res.Link != link {
		t.Fatalf("link %q", res.Link)
	}
	if b, err := os.ReadFile(link); err != nil || string(b) != "codex" {
		t.Fatalf("codex through its link: %q %v", b, err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "bin", "codex")); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("bin/codex is not executable: %v", err)
	}
	for _, f := range []string{filepath.Join("codex-path", "rg"), filepath.Join("codex-resources", "bwrap")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s not installed: %v", f, err)
		}
	}
	for _, f := range []string{filepath.Join(home, "data", "caprock", "escape"), filepath.Join(dir, "bin", "out")} {
		if _, err := os.Lstat(f); err == nil {
			t.Fatalf("%s was written", f)
		}
	}
	// ~/.local/bin is not on that PATH: it says so, and names it.
	if len(res.Path) != 1 || res.Path[0] != filepath.Join(home, ".local", "bin") {
		t.Fatalf("path: %q", res.Path)
	}
	if !strings.Contains(strings.Join(said, "\n"), "SHA-256 matches") {
		t.Fatalf("said: %q", said)
	}
	for _, a := range v.asked {
		if a != "/openai/codex/releases/latest" && !strings.HasPrefix(a, base) {
			t.Fatalf("asked %s", a)
		}
	}
	// Again, with the folder on the PATH: the copy and the link are
	// replaced, nothing is said about the PATH.
	o.PathEnv = filepath.Join(home, ".local", "bin") + string(os.PathListSeparator) + "/usr/bin"
	res, err = Install(context.Background(), Codex, o)
	if err != nil || len(res.Path) != 0 {
		t.Fatalf("again: %+v %v", res, err)
	}
	left, _ := filepath.Glob(filepath.Join(home, "data", "caprock", ".caprock-download-*"))
	if len(left) != 0 {
		t.Fatalf("left: %q", left)
	}
}

// A file someone put at ~/.local/bin/codex is never replaced, and a download
// whose SHA-256 is not the listed one is never unpacked.
func TestInstallCodexRefuses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Codex installs with npm on Windows")
	}
	archive := tarGz(t, []entry{{name: "bin/codex", body: "codex", kind: tar.TypeReg, mode: 0o755}})
	v, _ := codexVendor(t, archive, sumOf([]byte("other"))+"  codex-package-x86_64-unknown-linux-musl.tar.gz\n")
	srv := httptest.NewServer(v)
	defer srv.Close()
	o, home := codexOptions(t, srv.URL)
	if _, err := Install(context.Background(), Codex, o); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("mismatch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "data", "caprock", "codex")); err == nil {
		t.Fatal("unpacked anyway")
	}
	v.files["/openai/codex/releases/download/rust-v0.175.0/codex-package_SHA256SUMS"] = []byte(sumOf(archive) + "  codex-package-x86_64-unknown-linux-musl.tar.gz\n")
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(context.Background(), Codex, o); err == nil || !strings.Contains(err.Error(), "not a link") {
		t.Fatalf("a file there: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "codex")); string(b) != "mine" {
		t.Fatalf("replaced: %q", b)
	}
	// An archive without bin/codex installs nothing.
	empty := tarGz(t, []entry{{name: "README", body: "x", kind: tar.TypeReg, mode: 0o644}})
	v.files["/openai/codex/releases/download/rust-v0.175.0/codex-package-x86_64-unknown-linux-musl.tar.gz"] = empty
	v.files["/openai/codex/releases/download/rust-v0.175.0/codex-package_SHA256SUMS"] = []byte(sumOf(empty) + "  codex-package-x86_64-unknown-linux-musl.tar.gz\n")
	if _, err := Install(context.Background(), Codex, o); err == nil || !strings.Contains(err.Error(), "bin/codex") {
		t.Fatalf("no codex: %v", err)
	}
}

func TestResolveCodexNamesOpenAIsFiles(t *testing.T) {
	srv := httptest.NewServer(&vendor{})
	defer srv.Close()
	src, err := Resolve(context.Background(), Codex, Options{GOOS: "darwin", GOARCH: "arm64", GitHubBase: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	base := srv.URL + "/openai/codex/releases/download/rust-v0.175.0/"
	if src.URL != base+"codex-package-aarch64-apple-darwin.tar.gz" || src.SumsURL != base+"codex-package_SHA256SUMS" || src.Version != "0.175.0" {
		t.Fatalf("%+v", src)
	}
}
