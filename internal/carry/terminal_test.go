package carry

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	commitA = "0123456789abcdef0123456789abcdef01234567"
	commitB = "89abcdef0123456789abcdef0123456789abcdef"
)

// laptopHome is a temp HOME with a terminal to bring: Oh My Zsh with a git
// plugin, a git theme (its ref in packed-refs), a plugin and a theme of
// plain files and the example left out; two dotfiles, one with a token;
// Nerd Fonts; iTerm2 with its settings and a dynamic profile.
func laptopHome(t *testing.T) (home, apps string) {
	t.Helper()
	home = t.TempDir()
	omz := filepath.Join(home, ".oh-my-zsh")
	put(t, filepath.Join(omz, "oh-my-zsh.sh"), "# omz")
	c := filepath.Join(omz, "custom")
	auto := filepath.Join(c, "plugins", "zsh-autosuggestions", ".git")
	put(t, filepath.Join(auto, "config"), "[core]\n\tbare = false\n[remote \"origin\"]\n\turl = git@github.com:zsh-users/zsh-autosuggestions.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n")
	put(t, filepath.Join(auto, "HEAD"), "ref: refs/heads/master\n")
	put(t, filepath.Join(auto, "refs", "heads", "master"), commitA+"\n")
	p10k := filepath.Join(c, "themes", "powerlevel10k", ".git")
	put(t, filepath.Join(p10k, "config"), "[remote \"origin\"]\n\turl = https://someone:"+"tok"+"en123@github.com/romkatv/powerlevel10k.git\n")
	put(t, filepath.Join(p10k, "HEAD"), "ref: refs/heads/master\n")
	put(t, filepath.Join(p10k, "packed-refs"), "# pack-refs with: peeled\n"+commitB+" refs/heads/master\n")
	put(t, filepath.Join(c, "plugins", "mine", "mine.plugin.zsh"), "alias ll='ls -l'\n")
	put(t, filepath.Join(c, "plugins", "mine", "lib", "x.zsh"), "x=1\n")
	put(t, filepath.Join(c, "themes", "mine.zsh-theme"), "PROMPT='> '\n")
	put(t, filepath.Join(c, "plugins", "example", "example.plugin.zsh"), "")
	put(t, filepath.Join(home, ".zshrc"), "export ZSH=\""+home+"/.oh-my-zsh\"\nplugins=(git zsh-autosuggestions)\nexport GITHUB_TOKEN="+fakeGH+"\n")
	put(t, filepath.Join(home, ".p10k.zsh"), "typeset -g POWERLEVEL9K_MODE=nerdfont\n")
	put(t, filepath.Join(home, "Library", "Fonts", "MesloLGSNerdFont-Regular.ttf"), "font")
	put(t, filepath.Join(home, "Library", "Fonts", "MesloLGS NF Regular.ttf"), "font")
	put(t, filepath.Join(home, "Library", "Fonts", "Helvetica.ttf"), "font")
	apps = filepath.Join(home, "Applications")
	if err := os.MkdirAll(filepath.Join(apps, "iTerm.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(home, "Library", "Preferences", "com.googlecode.iterm2.plist"), "<?xml?><plist>file</plist>")
	put(t, filepath.Join(home, "Library", "Application Support", "iTerm2", "DynamicProfiles", "work.json"), `{"Profiles":[]}`)
	return home, apps
}

// fakeRun records every program run and acts as the few it stands for.
type fakeRun struct {
	mu   sync.Mutex
	runs []string
	// do, when set, acts for a program and answers its output.
	do func(name string, args []string) (string, error)
}

func (f *fakeRun) run(_ context.Context, _ string, name string, args ...string) (string, error) {
	f.mu.Lock()
	f.runs = append(f.runs, name+" "+strings.Join(args, " "))
	f.mu.Unlock()
	if f.do != nil {
		return f.do(name, args)
	}
	return "", nil
}

func (f *fakeRun) ran(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.runs {
		if strings.HasPrefix(r, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func laptopEnv(t *testing.T) (Env, *fakeRun) {
	home, apps := laptopHome(t)
	fr := &fakeRun{do: func(name string, args []string) (string, error) {
		if name == "defaults" && args[0] == "export" {
			return "<?xml?><plist>exported</plist>", nil
		}
		return "", nil
	}}
	return Env{GOOS: "darwin", Home: home, Run: fr.run, AppsDirs: []string{filepath.Join(home, "none"), apps}}, fr
}

func TestTerminalOfferNamesOnly(t *testing.T) {
	e, _ := laptopEnv(t)
	o := e.Offer().Terminal
	if o == nil || !o.OhMyZsh || !o.ITerm2 || o.ITermProfiles != 1 {
		t.Fatalf("offer %+v", o)
	}
	if !slices.Equal(o.Dotfiles, []string{"~/.zshrc", "~/.p10k.zsh"}) {
		t.Fatalf("dotfiles %v", o.Dotfiles)
	}
	byName := map[string]PluginInfo{}
	for _, p := range o.Plugins {
		byName[p.Kind+":"+p.Name] = p
	}
	if len(o.Plugins) != 4 || byName["plugin:example"].Name != "" {
		t.Fatalf("plugins %+v", o.Plugins)
	}
	// The clone plan: origin as https (an SSH remote made https, a user and
	// token in it dropped) and the commit it is at.
	if a := byName["plugin:zsh-autosuggestions"]; a.Source != "git" || a.Origin != "https://github.com/zsh-users/zsh-autosuggestions.git" || a.Commit != commitA {
		t.Fatalf("autosuggestions %+v", a)
	}
	if p := byName["theme:powerlevel10k"]; p.Origin != "https://github.com/romkatv/powerlevel10k.git" || p.Commit != commitB {
		t.Fatalf("p10k %+v", p)
	}
	if byName["plugin:mine"].Source != "files" || byName["theme:mine.zsh-theme"].Source != "files" {
		t.Fatalf("files %+v", o.Plugins)
	}
	if len(o.Secrets) != 1 || o.Secrets[0].Name != "GITHUB_TOKEN" {
		t.Fatalf("secrets %+v", o.Secrets)
	}
	if len(o.Fonts) != 2 || o.Fonts[0].Family != "MesloLGS NF" || o.Fonts[0].Verified || o.Fonts[1].Family != "MesloLGS Nerd Font" || !o.Fonts[1].Verified {
		t.Fatalf("fonts %+v", o.Fonts)
	}
	b := fmt.Sprintf("%+v", e.Offer())
	if strings.Contains(b, fakeGH) || strings.Contains(b, "token123") {
		t.Fatal("the offer holds a value")
	}
	// Windows has no terminal to bring.
	e.GOOS = "windows"
	if e.Offer().Terminal != nil {
		t.Fatal("offered on Windows")
	}
}

func TestReadTerminal(t *testing.T) {
	e, fr := laptopEnv(t)
	p, err := e.Read(context.Background(), WhatTerminal, "")
	if err != nil {
		t.Fatal(err)
	}
	tm := p.Terminal
	if tm.SrcHome != e.Home || !tm.OhMyZsh || tm.LeftOut != 1 || !slices.Equal(tm.Fonts, []string{"MesloLGS"}) {
		t.Fatalf("%+v", tm)
	}
	for _, f := range tm.Dotfiles {
		if strings.Contains(string(f.Data), fakeGH) || f.Mode != 0o644 {
			t.Fatalf("dotfile %s %o %q", f.Path, f.Mode, f.Data)
		}
	}
	var files int
	for _, pl := range tm.Plugins {
		if pl.Origin != "" && len(pl.Files) != 0 {
			t.Fatalf("a git plugin's files travel: %+v", pl)
		}
		files += len(pl.Files)
		if pl.Name == "mine.zsh-theme" && !pl.File {
			t.Fatal("a one-file theme is not marked as one")
		}
	}
	if files != 3 {
		t.Fatalf("plugin files %d", files)
	}
	if string(tm.ITerm2.Prefs) != "<?xml?><plist>exported</plist>" || len(tm.ITerm2.Profiles) != 1 || len(fr.ran("defaults export com.googlecode.iterm2 -")) != 1 {
		t.Fatalf("iterm2 %+v", tm.ITerm2)
	}
	// Included by its ID, the line goes, and the file is 0600 there.
	id := e.Offer().Terminal.Secrets[0].ID
	p, _ = e.Read(context.Background(), WhatTerminal, "", id)
	if p.Terminal.LeftOut != 0 || !strings.Contains(string(p.Terminal.Dotfiles[0].Data), fakeGH) || p.Terminal.Dotfiles[0].Mode != 0o600 {
		t.Fatalf("included %+v", p.Terminal.Dotfiles[0])
	}
}

// makers is a fake iterm2.com and Nerd Fonts release: a downloads page with
// the zip's SHA-256 in its signed block, the zip, SHA-256.txt and Meslo.zip.
func makers(t *testing.T, badFont bool) Sources {
	t.Helper()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for _, n := range []string{"MesloLGSNerdFont-Regular.ttf", "MesloLGMNerdFont-Bold.ttf", "README.md"} {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte("glyphs " + n))
	}
	_ = zw.Close()
	meslo := zb.Bytes()
	itermZip := []byte("PK fake iterm2 zip")
	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	mesloSum := sum(meslo)
	if badFont {
		mesloSum = strings.Repeat("0", 64)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/downloads.html", func(w http.ResponseWriter, _ *http.Request) {

		fmt.Fprintf(w, `<h4><a href="https://iterm2.com/downloads/stable/iTerm2-3_7_10.zip">iTerm2 3.7.10</a></h4>
<p>changelog</p>
-----BEGIN PGP SIGNED MESSAGE-----
Hash: SHA256

%s
-----BEGIN PGP SIGNATURE-----
<h4><a href="https://iterm2.com/downloads/stable/iTerm2-3_7_9.zip">iTerm2 3.7.9</a></h4>
Hash: SHA256

%s
`, sum(itermZip), strings.Repeat("1", 64))
	})
	mux.HandleFunc("/downloads/stable/iTerm2-3_7_10.zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(itermZip) })
	mux.HandleFunc("/nf/SHA-256.txt", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  Meslo.tar.xz\n%s  Meslo.zip\n%s  JetBrainsMono.zip\n", strings.Repeat("2", 64), mesloSum, strings.Repeat("3", 64))
	})
	mux.HandleFunc("/nf/Meslo.zip", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(meslo) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return Sources{OhMyZsh: "https://github.com/ohmyzsh/ohmyzsh.git", ITermPage: srv.URL + "/downloads.html", NerdFonts: srv.URL + "/nf"}
}

// newMacEnv is a brand-new Mac's temp HOME with an older .zshrc, and a
// runner that acts as git, ditto, codesign, pgrep and defaults would.
func newMacEnv(t *testing.T, src Sources) (Env, *fakeRun) {
	t.Helper()
	home := t.TempDir()
	put(t, filepath.Join(home, ".zshrc"), "# the new Mac's own\n")
	apps := filepath.Join(home, "Apps")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	fr := &fakeRun{}
	fr.do = func(name string, args []string) (string, error) {
		switch name {
		case "git":
			if args[0] == "clone" {
				dest := args[len(args)-1]
				if strings.HasSuffix(dest, ".oh-my-zsh") {
					put(t, filepath.Join(dest, "oh-my-zsh.sh"), "# omz")
				} else if err := os.MkdirAll(dest, 0o755); err != nil {
					return "", err
				}
			}
		case "ditto":
			if err := os.MkdirAll(filepath.Join(args[len(args)-1], "iTerm.app", "Contents"), 0o755); err != nil {
				return "", err
			}
		case "pgrep":
			return "", errors.New("exit status 1")
		}
		return "", nil
	}
	return Env{GOOS: "darwin", Home: home, Run: fr.run, Sources: src, AppsDirs: []string{apps},
		Manifest: filepath.Join(home, "data", "carried-here.json")}, fr
}

// The owner's M1 (/Users/ds) to his M5 (/Users/dimas), 2026-12-17: paths
// under the old home follow to the new one, in the dotfiles, a plugin's
// file and iTerm2's settings and profiles, as whole path segments; ~ and a
// longer name that only starts the same are left alone. Said once.
func TestApplyTerminalRehomesPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the terminal is carried to macOS and Linux only; their homes are POSIX paths")
	}
	// No maker is reachable: every address is a closed local port, and
	// iTerm2 is there already.
	mac, _ := newMacEnv(t, Sources{OhMyZsh: "https://127.0.0.1:1/omz.git", ITermPage: "http://127.0.0.1:1/d.html", NerdFonts: "http://127.0.0.1:1/nf"})
	put(t, filepath.Join(mac.Home, ".oh-my-zsh", "oh-my-zsh.sh"), "")
	if err := os.MkdirAll(filepath.Join(mac.AppsDirs[0], "iTerm.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "/Users/ds"
	tm := &Terminal{SrcHome: src,
		Dotfiles: []File{{Path: ".zshrc", Data: []byte("export ZSH=\"/Users/ds/.oh-my-zsh\"\nsource /Users/ds/.p10k.zsh\ncd /Users/dsx/work\nexport P=~/bin:/Users/ds\nalias h='cd /Users/ds'\n")}},
		Plugins:  []Plugin{{Kind: "plugin", Name: "mine", Files: []File{{Path: "mine.plugin.zsh", Data: []byte("source /Users/ds/x.zsh\n")}}}},
		ITerm2:   &ITerm2{Profiles: []File{{Path: "work.json", Data: []byte(`{"Working Directory":"/Users/ds/dev"}`)}}},
	}
	r, err := mac.Apply(context.Background(), Payload{What: WhatTerminal, Terminal: tm})
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := os.ReadFile(filepath.Join(mac.Home, ".zshrc"))
	want := "export ZSH=\"" + mac.Home + "/.oh-my-zsh\"\nsource " + mac.Home + "/.p10k.zsh\ncd /Users/dsx/work\nexport P=~/bin:" + mac.Home + "\nalias h='cd " + mac.Home + "'\n"
	if string(rc) != want {
		t.Fatalf(".zshrc\n%s\nwant\n%s", rc, want)
	}
	if b, _ := os.ReadFile(filepath.Join(mac.Home, ".oh-my-zsh", "custom", "plugins", "mine", "mine.plugin.zsh")); string(b) != "source "+mac.Home+"/x.zsh\n" {
		t.Fatalf("plugin %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(mac.itermProfilesDir(), "work.json")); !strings.Contains(string(b), mac.Home+"/dev") {
		t.Fatalf("profile %q", b)
	}
	if !slices.Contains(r.Added, "paths under /Users/ds now under "+mac.Home) {
		t.Fatalf("not said: %v", r.Added)
	}
	// The same home: nothing rewritten, nothing said.
	tm2 := &Terminal{SrcHome: mac.Home, Dotfiles: []File{{Path: ".zprofile", Data: []byte("x=" + mac.Home + "/y\n")}}}
	r, _ = mac.Apply(context.Background(), Payload{What: WhatTerminal, Terminal: tm2})
	for _, a := range r.Added {
		if strings.HasPrefix(a, "paths under") {
			t.Fatalf("said with nothing rewritten: %v", r.Added)
		}
	}
}

func TestApplyTerminalOnANewMac(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the terminal is carried to macOS and Linux only; POSIX permission bits")
	}
	lap, _ := laptopEnv(t)
	p, err := lap.Read(context.Background(), WhatTerminal, "")
	if err != nil {
		t.Fatal(err)
	}
	src := makers(t, false)
	mac, fr := newMacEnv(t, src)
	r, err := mac.Apply(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Refused) != 0 {
		t.Fatalf("refused %v", r.Refused)
	}
	for _, want := range []string{"Oh My Zsh", "4 plugins and themes", ".zshrc .p10k.zsh (1 secret line left out)", "Meslo Nerd Font", "iTerm2", "iTerm2's settings", "1 iTerm2 dynamic profile"} {
		if !slices.Contains(r.Added, want) {
			t.Errorf("missing %q in %v", want, r.Added)
		}
	}
	omz := filepath.Join(mac.Home, ".oh-my-zsh")
	if got := fr.ran("git clone --depth=1 --quiet https://github.com/ohmyzsh/ohmyzsh.git " + omz); len(got) != 1 {
		t.Fatalf("omz clone %v", fr.runs)
	}
	auto := filepath.Join(omz, "custom", "plugins", "zsh-autosuggestions")
	if len(fr.ran("git clone --quiet https://github.com/zsh-users/zsh-autosuggestions.git "+auto)) != 1 || len(fr.ran("git -C "+auto+" checkout --quiet "+commitA)) != 1 {
		t.Fatalf("plugin clone %v", fr.runs)
	}
	if b, _ := os.ReadFile(filepath.Join(omz, "custom", "themes", "mine.zsh-theme")); string(b) != "PROMPT='> '\n" {
		t.Fatalf("theme file %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(omz, "custom", "plugins", "mine", "lib", "x.zsh")); string(b) != "x=1\n" {
		t.Fatalf("plugin file %q", b)
	}
	// The .zshrc there: the laptop's home followed, the token left out, the
	// new Mac's own kept beside it.
	rc, _ := os.ReadFile(filepath.Join(mac.Home, ".zshrc"))
	if !strings.Contains(string(rc), mac.Home+"/.oh-my-zsh") || strings.Contains(string(rc), lap.Home) || strings.Contains(string(rc), fakeGH) {
		t.Fatalf(".zshrc %q", rc)
	}
	if b, _ := os.ReadFile(filepath.Join(mac.Home, ".zshrc"+BackupSuffix)); string(b) != "# the new Mac's own\n" {
		t.Fatalf("backup %q", b)
	}
	if st, _ := os.Stat(filepath.Join(mac.Home, ".zshrc")); st.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", st.Mode())
	}
	fonts, _ := os.ReadDir(filepath.Join(mac.Home, "Library", "Fonts"))
	if len(fonts) != 2 {
		t.Fatalf("fonts %v", fonts)
	}
	if st, err := os.Stat(filepath.Join(mac.AppsDirs[0], "iTerm.app")); err != nil || !st.IsDir() {
		t.Fatal("iTerm2 not installed")
	}
	if len(fr.ran("codesign --verify --deep --strict")) != 1 || len(fr.ran("defaults import com.googlecode.iterm2")) != 1 {
		t.Fatalf("iterm2 %v", fr.runs)
	}

	// Again: idempotent — nothing cloned or downloaded twice, the backup is
	// still the new Mac's own.
	before := len(fr.ran("git clone"))
	if _, err := mac.Apply(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if len(fr.ran("git clone")) != before || len(fr.ran("ditto")) != 1 {
		t.Fatalf("ran again: %v", fr.runs)
	}
	if b, _ := os.ReadFile(filepath.Join(mac.Home, ".zshrc"+BackupSuffix)); string(b) != "# the new Mac's own\n" {
		t.Fatalf("backup replaced %q", b)
	}

	// Remove puts the dotfiles back as they were.
	if err := mac.Remove(context.Background(), WhatTerminal, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(mac.Home, ".zshrc")); string(b) != "# the new Mac's own\n" {
		t.Fatalf("not put back %q", b)
	}
	if _, err := os.Stat(filepath.Join(mac.Home, ".p10k.zsh")); !os.IsNotExist(err) {
		t.Fatal(".p10k.zsh, not there before, stayed")
	}
}

// A download that does not match its maker's SHA-256 is not used; the rest
// is still done.
func TestApplyTerminalRefusesABadDownload(t *testing.T) {
	src := makers(t, true)
	mac, _ := newMacEnv(t, src)
	r, err := mac.Apply(context.Background(), Payload{What: WhatTerminal, Terminal: &Terminal{Fonts: []string{"MesloLGS", "Unknown"},
		Dotfiles: []File{{Path: ".aliases", Data: []byte("alias g=git\n")}}}})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(r.Refused, "; ")
	if !strings.Contains(joined, "does not match the SHA-256") || !strings.Contains(joined, "Unknown Nerd Font: not in the latest") {
		t.Fatalf("refused %v", r.Refused)
	}
	if fonts, _ := os.ReadDir(filepath.Join(mac.Home, "Library", "Fonts")); len(fonts) != 0 {
		t.Fatalf("a bad font was kept: %v", fonts)
	}
}

func TestApplyTerminalRefusesUnsafePaths(t *testing.T) {
	mac, fr := newMacEnv(t, Sources{OhMyZsh: "https://127.0.0.1:1/omz.git", ITermPage: "http://127.0.0.1:1/d.html", NerdFonts: "http://127.0.0.1:1/nf"})
	put(t, filepath.Join(mac.Home, ".oh-my-zsh", "oh-my-zsh.sh"), "")
	r, err := mac.Apply(context.Background(), Payload{What: WhatTerminal, Terminal: &Terminal{
		Dotfiles: []File{{Path: "../../etc/passwd", Data: []byte("x")}, {Path: ".ssh/config", Data: []byte("x")}},
		Plugins: []Plugin{
			{Kind: "plugin", Name: "../evil", Files: []File{{Path: "a", Data: []byte("x")}}},
			{Kind: "plugin", Name: "ok", Files: []File{{Path: "../../x", Data: []byte("x")}}},
			{Kind: "plugin", Name: "remote", Origin: "file:///etc", Commit: commitA},
		}}})
	if err == nil && len(r.Added) > 0 {
		t.Fatalf("an unsafe path was written: %+v", r)
	}
	if len(fr.ran("git clone")) != 0 {
		t.Fatal("cloned a file:// origin")
	}
	if _, err := os.Stat(filepath.Join(mac.Home, "..", "x")); err == nil {
		t.Fatal("wrote outside")
	}
	mac.GOOS = "windows"
	if _, err := mac.Apply(context.Background(), Payload{What: WhatTerminal, Terminal: &Terminal{}}); err == nil {
		t.Fatal("applied on Windows")
	}
}

func TestITermRelease(t *testing.T) {
	page := `<a href="https://iterm2.com/downloads/stable/iTerm2-3_7_10.zip">x</a>` + "\nHash: SHA256\n\n" + strings.Repeat("ab", 32) + "\n"
	p, s, err := ITermRelease(page)
	if err != nil || p != "/downloads/stable/iTerm2-3_7_10.zip" || s != strings.Repeat("ab", 32) {
		t.Fatalf("%q %q %v", p, s, err)
	}
	// A release with no hash before the next one is not trusted.
	if _, _, err := ITermRelease(`<a href="/downloads/stable/iTerm2-3_7_10.zip">x</a><a href="/downloads/stable/iTerm2-3_7_9.zip">y</a>` + "\nHash: SHA256\n\n" + strings.Repeat("cd", 32) + "\n"); err == nil {
		t.Fatal("took the next release's hash")
	}
	// A link elsewhere is never followed.
	if _, _, err := ITermRelease(`<a href="https://evil.example/downloads/stable/iTerm2-3_7_10.zip">x</a>`); err == nil {
		t.Fatal("followed another host")
	}
}

func TestCloneURL(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:zsh-users/zsh-syntax-highlighting.git": "https://github.com/zsh-users/zsh-syntax-highlighting.git",
		"ssh://git@gitlab.com:22/a/b.git":                      "https://gitlab.com/a/b.git",
		"https://u:p@github.com/a/b":                           "https://github.com/a/b",
		"https://github.com/a/b.git":                           "https://github.com/a/b.git",
		"http://github.com/a/b":                                "",
		"file:///etc":                                          "",
		"https://github.com/a/../../b":                         "",
		"--upload-pack=x":                                      "",
	} {
		if got := CloneURL(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
