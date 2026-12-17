package carry

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// WhatTerminal brings the shell and terminal this computer has to a linked
// one (ADR-129): Oh My Zsh and its custom plugins and themes, the shell
// dotfiles without the lines that look like secrets, the Nerd Fonts
// installed here, and iTerm2 with its settings. macOS, and Linux for what
// is the same there; never Windows.
const WhatTerminal = "terminal"

// ShellDotfiles are the files brought, each only when it is here.
var ShellDotfiles = []string{".zshrc", ".zprofile", ".zshenv", ".p10k.zsh", ".aliases"}

const (
	maxDotfile     = 1 << 20
	maxPluginFile  = 1 << 20
	maxPluginBytes = 8 << 20
	maxPrefs       = 16 << 20
	maxProfiles    = 4 << 20
	maxITermPage   = 8 << 20
	maxITermZip    = 512 << 20
	maxFontZip     = 1 << 30
	maxFontFile    = 64 << 20
	iTermDomain    = "com.googlecode.iterm2"
	iTermApp       = "iTerm.app"
)

// PluginInfo is one custom Oh My Zsh plugin or theme as the screen names
// it: a git checkout (cloned there from its origin, at the same commit) or
// plain files (copied).
type PluginInfo struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Source string `json:"source"`
	Origin string `json:"origin,omitempty"`
	Commit string `json:"commit,omitempty"`
}

// FontInfo is one font family installed here, and whether it can be
// installed there from its maker with a checksum to verify it by.
type FontInfo struct {
	Family   string `json:"family"`
	Verified bool   `json:"verified"`
	Note     string `json:"note,omitempty"`
	base     string
}

// TerminalOffer is what this computer has of a terminal to bring: names,
// counts and masked lines, never a file's contents.
type TerminalOffer struct {
	OhMyZsh  bool         `json:"oh_my_zsh"`
	Plugins  []PluginInfo `json:"plugins"`
	Dotfiles []string     `json:"dotfiles"`
	// Secrets are the dotfiles' lines left out unless included by ID.
	Secrets       []SecretLine `json:"secrets"`
	Fonts         []FontInfo   `json:"fonts"`
	ITerm2        bool         `json:"iterm2"`
	ITermProfiles int          `json:"iterm2_profiles,omitempty"`
}

// Plugin is one custom plugin or theme in flight.
type Plugin struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Origin string `json:"origin,omitempty"`
	Commit string `json:"commit,omitempty"`
	// File: the plugin or theme is one file (a .zsh-theme), not a folder.
	File  bool   `json:"file,omitempty"`
	Files []File `json:"files,omitempty"`
}

// ITerm2 is iTerm2's settings in flight: its preferences as an XML property
// list and the Dynamic Profiles folder's files.
type ITerm2 struct {
	Prefs    []byte `json:"prefs,omitempty"`
	Profiles []File `json:"profiles,omitempty"`
}

// Terminal is the whole terminal in flight.
type Terminal struct {
	// SrcHome is the home folder there, so a path in a dotfile follows it.
	SrcHome  string   `json:"src_home,omitempty"`
	OhMyZsh  bool     `json:"oh_my_zsh,omitempty"`
	Plugins  []Plugin `json:"plugins,omitempty"`
	Dotfiles []File   `json:"dotfiles,omitempty"`
	// LeftOut counts the lines left out as secrets.
	LeftOut int `json:"left_out,omitempty"`
	// Fonts are the Nerd Font families' names as their files start
	// (MesloLGS, JetBrainsMono): matched there to the release's archives.
	Fonts  []string `json:"fonts,omitempty"`
	ITerm2 *ITerm2  `json:"iterm2,omitempty"`
}

func (e Env) omzDir() string {
	if z := strings.TrimSpace(e.getenv("ZSH")); z != "" && filepath.IsAbs(z) {
		return z
	}
	return filepath.Join(e.Home, ".oh-my-zsh")
}

func hasOMZ(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "oh-my-zsh.sh"))
	return err == nil && st.Mode().IsRegular()
}

func (e Env) customDir() string {
	if c := strings.TrimSpace(e.getenv("ZSH_CUSTOM")); c != "" && filepath.IsAbs(c) {
		return c
	}
	return filepath.Join(e.omzDir(), "custom")
}

// terminalOffer reads what there is, from files only; nil on Windows or
// when there is nothing.
func (e Env) terminalOffer() *TerminalOffer {
	if e.GOOS == "windows" || e.Home == "" {
		return nil
	}
	o := &TerminalOffer{Plugins: []PluginInfo{}, Dotfiles: []string{}, Secrets: []SecretLine{}, Fonts: []FontInfo{}}
	if hasOMZ(e.omzDir()) {
		o.OhMyZsh = true
		ps, _ := e.readPlugins(false)
		for _, p := range ps {
			src := "files"
			if p.Origin != "" {
				src = "git"
			}
			o.Plugins = append(o.Plugins, PluginInfo{Kind: p.Kind, Name: p.Name, Source: src, Origin: p.Origin, Commit: p.Commit})
		}
	}
	for _, f := range e.dotfiles() {
		o.Dotfiles = append(o.Dotfiles, "~/"+f.Path)
		o.Secrets = append(o.Secrets, ScanSecrets(f.Path, f.Data)...)
	}
	o.Fonts = e.fonts()
	if e.GOOS == "darwin" && e.itermApp() != "" {
		o.ITerm2 = true
		o.ITermProfiles = len(e.itermProfiles())
	}
	if !o.OhMyZsh && len(o.Dotfiles) == 0 && len(o.Fonts) == 0 && !o.ITerm2 {
		return nil
	}
	return o
}

// dotfiles are the shell dotfiles here, each a plain file of at most 1 MiB.
func (e Env) dotfiles() []File {
	var out []File
	for _, name := range ShellDotfiles {
		p := filepath.Join(e.Home, name)
		st, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			// A dotfiles repository links them: the file it points at.
			if st, err = os.Stat(p); err != nil {
				continue
			}
		}
		if !st.Mode().IsRegular() || st.Size() > maxDotfile {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		out = append(out, File{Path: name, Data: b})
	}
	return out
}

// readPlugins lists the custom plugins and themes; withFiles reads the
// files of those that are not git checkouts. Oh My Zsh's own examples are
// left out.
func (e Env) readPlugins(withFiles bool) ([]Plugin, error) {
	var out []Plugin
	budget := int64(maxPluginBytes)
	var errs []error
	for _, kind := range []string{"plugin", "theme"} {
		dir := filepath.Join(e.customDir(), kind+"s")
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range ents {
			name := ent.Name()
			if strings.HasPrefix(name, ".") || name == "example" || name == "example.zsh-theme" {
				continue
			}
			full := filepath.Join(dir, name)
			st, err := os.Lstat(full)
			if err != nil || st.Mode()&fs.ModeSymlink != 0 {
				continue
			}
			p := Plugin{Kind: kind, Name: name, File: !st.IsDir()}
			if st.IsDir() {
				if origin, commit, ok := gitCheckout(full); ok {
					p.Origin, p.Commit = origin, commit
					out = append(out, p)
					continue
				}
			} else if !st.Mode().IsRegular() {
				continue
			}
			if withFiles {
				files, err := walkFiles(full, &budget)
				if err != nil {
					errs = append(errs, fmt.Errorf("%s %s: %w", kind, name, err))
					continue
				}
				p.Files = files
			}
			out = append(out, p)
		}
	}
	return out, errors.Join(errs...)
}

// walkFiles reads root (a folder or one file) as Files relative to it: plain
// files only, no .git, each at most 1 MiB, all within budget.
func walkFiles(root string, budget *int64) ([]File, error) {
	st, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		if st.Size() > maxPluginFile || st.Size() > *budget {
			return nil, errors.New("too big to copy")
		}
		b, err := os.ReadFile(root)
		if err != nil {
			return nil, err
		}
		*budget -= int64(len(b))
		return []File{{Path: filepath.Base(root), Data: b, Mode: uint32(st.Mode().Perm())}}, nil
	}
	var out []File
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxPluginFile || info.Size() > *budget {
			return errors.New("too big to copy")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		*budget -= int64(len(b))
		rel, _ := filepath.Rel(root, p)
		out = append(out, File{Path: filepath.ToSlash(rel), Data: b, Mode: uint32(info.Mode().Perm())})
		return nil
	})
	return out, err
}

var (
	httpsRepoRe = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?/[A-Za-z0-9._~/+-]+$`)
	commitRe    = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	scpRe       = regexp.MustCompile(`^[A-Za-z0-9._-]+@([A-Za-z0-9.-]+):(.+)$`)
)

// gitCheckout reads a folder's origin remote and the commit it is at, from
// its .git folder's files: nothing is run. An origin that is not a plain
// https or SSH address is no git checkout to clone.
func gitCheckout(dir string) (origin, commit string, ok bool) {
	gd := filepath.Join(dir, ".git")
	st, err := os.Stat(gd)
	if err != nil || !st.IsDir() {
		return "", "", false
	}
	cfg, err := os.ReadFile(filepath.Join(gd, "config"))
	if err != nil {
		return "", "", false
	}
	origin = CloneURL(originOf(string(cfg)))
	commit = headCommit(gd)
	if origin == "" || commit == "" {
		return "", "", false
	}
	return origin, commit, true
}

// originOf is the url of [remote "origin"] in a git config.
func originOf(cfg string) string {
	section := ""
	for _, line := range strings.Split(cfg, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "[") {
			section = strings.ToLower(strings.Join(strings.Fields(strings.Trim(l, "[]")), " "))
			continue
		}
		if section != `remote "origin"` {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if ok && strings.TrimSpace(k) == "url" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// CloneURL is a remote as an https address to clone anonymously: an SSH
// address (git@host:path, ssh://) becomes https on the same host, and a
// user or token written into an https address is dropped — it never travels.
// "" for anything else.
func CloneURL(u string) string {
	u = strings.TrimSpace(u)
	switch {
	case scpRe.MatchString(u):
		m := scpRe.FindStringSubmatch(u)
		u = "https://" + m[1] + "/" + strings.TrimPrefix(m[2], "/")
	case strings.HasPrefix(u, "ssh://"):
		rest := strings.TrimPrefix(u, "ssh://")
		if i := strings.LastIndex(rest[:max(strings.Index(rest, "/"), 0)], "@"); i >= 0 {
			rest = rest[i+1:]
		}
		host, p, _ := strings.Cut(rest, "/")
		if h, _, ok := strings.Cut(host, ":"); ok {
			host = h
		}
		u = "https://" + host + "/" + p
	case strings.HasPrefix(u, "https://"):
		rest := strings.TrimPrefix(u, "https://")
		host, p, _ := strings.Cut(rest, "/")
		if i := strings.LastIndex(host, "@"); i >= 0 {
			host = host[i+1:]
		}
		u = "https://" + host + "/" + p
	default:
		return ""
	}
	if !httpsRepoRe.MatchString(u) || strings.Contains(u, "..") {
		return ""
	}
	return u
}

// headCommit is the commit HEAD names, from its ref or packed-refs.
func headCommit(gd string) string {
	b, err := os.ReadFile(filepath.Join(gd, "HEAD"))
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(b))
	if commitRe.MatchString(head) {
		return head
	}
	ref, ok := strings.CutPrefix(head, "ref: ")
	if !ok || strings.Contains(ref, "..") {
		return ""
	}
	if b, err := os.ReadFile(filepath.Join(gd, filepath.FromSlash(ref))); err == nil {
		if c := strings.TrimSpace(string(b)); commitRe.MatchString(c) {
			return c
		}
	}
	if b, err := os.ReadFile(filepath.Join(gd, "packed-refs")); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[1] == ref && commitRe.MatchString(f[0]) {
				return f[0]
			}
		}
	}
	return ""
}

var (
	nerdV3Re = regexp.MustCompile(`^([A-Za-z0-9]+?)NerdFont(?:Mono|Propo)?-`)
	nerdV2Re = regexp.MustCompile(`^(.+?) Nerd Font`)
)

func (e Env) fontDirs() []string {
	switch e.GOOS {
	case "darwin":
		return []string{filepath.Join(e.Home, "Library", "Fonts")}
	case "linux":
		return []string{filepath.Join(e.Home, ".local", "share", "fonts"), filepath.Join(e.Home, ".fonts")}
	}
	return nil
}

// fonts are the Nerd Font families installed for this user, and
// Powerlevel10k's MesloLGS NF, which no maker publishes a checksum for.
func (e Env) fonts() []FontInfo {
	seen := map[string]bool{}
	out := []FontInfo{}
	for _, dir := range e.fontDirs() {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range ents {
			n := ent.Name()
			ext := strings.ToLower(filepath.Ext(n))
			if ext != ".ttf" && ext != ".otf" {
				continue
			}
			var f FontInfo
			switch {
			case strings.HasPrefix(n, "MesloLGS NF "):
				f = FontInfo{Family: "MesloLGS NF", Note: "Powerlevel10k's own build: its maker publishes no checksum, so it is not installed there. `p10k configure` there offers it."}
			case nerdV3Re.MatchString(n):
				b := nerdV3Re.FindStringSubmatch(n)[1]
				f = FontInfo{Family: b + " Nerd Font", Verified: true, base: b}
			case nerdV2Re.MatchString(n):
				b := strings.ReplaceAll(nerdV2Re.FindStringSubmatch(n)[1], " ", "")
				f = FontInfo{Family: b + " Nerd Font", Verified: true, base: b}
			default:
				continue
			}
			if seen[f.Family] {
				continue
			}
			seen[f.Family] = true
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Family < out[j].Family })
	return out
}

func (e Env) appsDirs() []string {
	if len(e.AppsDirs) > 0 {
		return e.AppsDirs
	}
	return []string{"/Applications", filepath.Join(e.Home, "Applications")}
}

// itermApp is where iTerm2 is installed here, or "".
func (e Env) itermApp() string {
	for _, d := range e.appsDirs() {
		p := filepath.Join(d, iTermApp)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return ""
}

func (e Env) itermPrefsPath() string {
	return filepath.Join(e.Home, "Library", "Preferences", iTermDomain+".plist")
}

func (e Env) itermProfilesDir() string {
	return filepath.Join(e.Home, "Library", "Application Support", "iTerm2", "DynamicProfiles")
}

func (e Env) itermProfiles() []File {
	budget := int64(maxProfiles)
	files, _ := walkFiles(e.itermProfilesDir(), &budget)
	var out []File
	for _, f := range files {
		if !strings.Contains(f.Path, "/") {
			out = append(out, f)
		}
	}
	return out
}

// readTerminal reads everything to bring, for one send. include names the
// secret lines the user chose to bring anyway; every other one is left out.
func (e Env) readTerminal(ctx context.Context, include []string) (Payload, error) {
	off := e.terminalOffer()
	if off == nil {
		return Payload{}, ErrNothing
	}
	inc := map[string]bool{}
	for _, id := range include {
		inc[id] = true
	}
	t := &Terminal{SrcHome: e.Home, OhMyZsh: off.OhMyZsh}
	if off.OhMyZsh {
		ps, err := e.readPlugins(true)
		if err != nil && len(ps) == 0 {
			return Payload{}, err
		}
		t.Plugins = ps
	}
	for _, f := range e.dotfiles() {
		data, left, kept := withoutSecrets(f.Path, f.Data, inc)
		t.LeftOut += len(left)
		mode := uint32(0o644)
		if len(kept) > 0 {
			mode = 0o600
		}
		t.Dotfiles = append(t.Dotfiles, File{Path: f.Path, Data: data, Mode: mode})
	}
	for _, f := range off.Fonts {
		if f.Verified {
			t.Fonts = append(t.Fonts, f.base)
		}
	}
	if off.ITerm2 {
		it := &ITerm2{Profiles: e.itermProfiles()}
		// Through cfprefsd, so what iTerm2 has not written to disk yet comes
		// too; the file itself when that fails.
		if out, err := e.Run(ctx, "", "defaults", "export", iTermDomain, "-"); err == nil && strings.Contains(out, "<plist") && len(out) <= maxPrefs {
			it.Prefs = []byte(out)
		} else if b, err := os.ReadFile(e.itermPrefsPath()); err == nil && len(b) <= maxPrefs {
			it.Prefs = b
		}
		t.ITerm2 = it
	}
	return Payload{What: WhatTerminal, Terminal: t}, nil
}

// rehome rewrites absolute paths under the home folder there (from) to this
// one's (to), as a whole path segment: /Users/ds/.oh-my-zsh becomes
// /Users/dimas/.oh-my-zsh, /Users/dsx is left alone, and ~ stays ~. The
// owner's dotfiles carried by hand from a Mac with another user name broke
// zsh on its first line that sourced Oh My Zsh (2026-12-17). It answers
// whether anything changed.
func rehome(data []byte, from, to string) ([]byte, bool) {
	if from == "" || to == "" || from == to || !filepath.IsAbs(from) {
		return data, false
	}
	re := regexp.MustCompile(regexp.QuoteMeta(from) + `([/"'\s:;)\x60]|$)`)
	if !re.Match(data) {
		return data, false
	}
	return re.ReplaceAll(data, []byte(strings.ReplaceAll(to, "$", "$$")+"${1}")), true
}

// rehome rewrites the home folder there to home in every file that arrived:
// dotfiles, plugin and theme files, iTerm2's settings and profiles.
func (t *Terminal) rehome(home string) bool {
	changed := false
	fix := func(b []byte) []byte {
		out, moved := rehome(b, t.SrcHome, home)
		changed = changed || moved
		return out
	}
	for i := range t.Dotfiles {
		t.Dotfiles[i].Data = fix(t.Dotfiles[i].Data)
	}
	for i := range t.Plugins {
		for j := range t.Plugins[i].Files {
			t.Plugins[i].Files[j].Data = fix(t.Plugins[i].Files[j].Data)
		}
	}
	if t.ITerm2 != nil {
		t.ITerm2.Prefs = fix(t.ITerm2.Prefs)
		for i := range t.ITerm2.Profiles {
			t.ITerm2.Profiles[i].Data = fix(t.ITerm2.Profiles[i].Data)
		}
	}
	return changed
}

// safeRel refuses a path that could leave the folder it belongs in.
func safeRel(p string) bool {
	if p == "" || strings.Contains(p, "\\") || strings.HasPrefix(p, "/") {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

func safeName(n string) bool {
	return safeRel(n) && !strings.Contains(n, "/") && !strings.HasPrefix(n, ".")
}

// applyTerminal sets a terminal up here. Each part is done on its own: one
// that cannot be done is named in Refused with why, and the rest go on.
func (e Env) applyTerminal(ctx context.Context, t *Terminal) (Result, error) {
	if t == nil {
		return Result{}, errors.New("no terminal arrived")
	}
	if e.GOOS == "windows" {
		return Result{}, errors.New("a terminal is brought to a Mac or a Linux computer, not to Windows")
	}
	if e.Home == "" {
		return Result{}, errors.New("no home folder here")
	}
	r := Result{What: WhatTerminal}
	refuse := func(part string, err error) { r.Refused = append(r.Refused, clean(part, err).Error()) }
	rehomed := t.rehome(e.Home)
	omz := hasOMZ(e.omzDir())
	if t.OhMyZsh {
		switch {
		case omz:
			r.Added = append(r.Added, "Oh My Zsh (already there)")
		default:
			if _, err := os.Stat(e.omzDir()); err == nil {
				refuse("Oh My Zsh", errors.New("~/.oh-my-zsh is there without Oh My Zsh in it: left as it is"))
				break
			}
			if _, err := e.Run(ctx, "", "git", "clone", "--depth=1", "--quiet", e.sources().OhMyZsh, e.omzDir()); err != nil {
				refuse("Oh My Zsh", err)
				break
			}
			omz = true
			r.Added = append(r.Added, "Oh My Zsh")
		}
	}
	if len(t.Plugins) > 0 {
		if !omz {
			r.Refused = append(r.Refused, "plugins and themes: no Oh My Zsh there to put them in")
		} else {
			n, notes := e.applyPlugins(ctx, t.Plugins)
			if n > 0 {
				r.Added = append(r.Added, plural(n, "plugin or theme", "plugins and themes"))
			}
			r.Refused = append(r.Refused, notes...)
		}
	}
	var dots []string
	for _, f := range t.Dotfiles {
		if !knownDotfile(f.Path) || len(f.Data) > maxDotfile {
			r.Refused = append(r.Refused, f.Path+": not a shell dotfile Caprock brings")
			continue
		}
		data := f.Data
		mode := os.FileMode(0o644)
		if f.Mode == 0o600 {
			mode = 0o600
		}
		if err := e.writeBacked(WhatTerminal, filepath.Join(e.Home, f.Path), data, mode); err != nil {
			refuse(f.Path, err)
			continue
		}
		dots = append(dots, f.Path)
	}
	if len(dots) > 0 {
		line := strings.Join(dots, " ")
		if t.LeftOut > 0 {
			line += fmt.Sprintf(" (%s left out)", plural(t.LeftOut, "secret line", "secret lines"))
		}
		r.Added = append(r.Added, line)
	}
	if len(t.Fonts) > 0 {
		fams, notes := e.applyFonts(ctx, t.Fonts)
		r.Added = append(r.Added, fams...)
		r.Refused = append(r.Refused, notes...)
	}
	if t.ITerm2 != nil {
		if e.GOOS != "darwin" {
			r.Refused = append(r.Refused, "iTerm2: it is for macOS")
		} else {
			done, notes := e.applyITerm(ctx, t.ITerm2)
			r.Added = append(r.Added, done...)
			r.Refused = append(r.Refused, notes...)
		}
	}
	if len(r.Added) == 0 && len(r.Refused) > 0 {
		return Result{}, errors.New(strings.Join(r.Refused, "; "))
	}
	if rehomed {
		r.Added = append(r.Added, "paths under "+t.SrcHome+" now under "+e.Home)
	}
	r.Detail = strings.Join(r.Added, ", ")
	if len(r.Refused) > 0 {
		r.Detail += "; not done: " + strings.Join(r.Refused, "; ")
	}
	return r, nil
}

func knownDotfile(name string) bool {
	for _, d := range ShellDotfiles {
		if d == name {
			return true
		}
	}
	return false
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// applyPlugins puts each plugin and theme into Oh My Zsh's custom folder
// here: a git checkout cloned from its origin and moved to the same commit,
// files written as they were. One already there is left alone.
func (e Env) applyPlugins(ctx context.Context, ps []Plugin) (int, []string) {
	n := 0
	var notes []string
	for _, p := range ps {
		if (p.Kind != "plugin" && p.Kind != "theme") || !safeName(p.Name) {
			notes = append(notes, "a plugin with a name Caprock does not write: left out")
			continue
		}
		dest := filepath.Join(e.customDir(), p.Kind+"s", p.Name)
		label := p.Kind + " " + p.Name
		if p.Origin != "" {
			if CloneURL(p.Origin) != p.Origin || !commitRe.MatchString(p.Commit) {
				notes = append(notes, label+": not an address Caprock clones")
				continue
			}
			if _, err := os.Stat(dest); err == nil {
				n++
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				notes = append(notes, label+": "+err.Error())
				continue
			}
			if _, err := e.Run(ctx, "", "git", "clone", "--quiet", p.Origin, dest); err != nil {
				notes = append(notes, label+": "+clean("git clone", err).Error())
				continue
			}
			if _, err := e.Run(ctx, "", "git", "-C", dest, "checkout", "--quiet", p.Commit); err != nil {
				notes = append(notes, label+": cloned at its default branch, not "+p.Commit[:7])
			}
			n++
			continue
		}
		if len(p.Files) == 0 {
			continue
		}
		ok := true
		for _, f := range p.Files {
			target := dest
			// A theme or plugin that is one file is that file.
			if !p.File || len(p.Files) != 1 {
				if !safeRel(f.Path) {
					ok = false
					continue
				}
				target = filepath.Join(dest, filepath.FromSlash(f.Path))
			}
			mode := os.FileMode(0o644)
			if f.Mode&0o111 != 0 {
				mode = 0o755
			}
			if err := e.writeBacked(WhatTerminal, target, f.Data, mode); err != nil {
				notes = append(notes, label+": "+err.Error())
				ok = false
			}
		}
		if ok {
			n++
		}
	}
	return n, notes
}

// applyFonts installs each Nerd Font family from the latest Nerd Fonts
// release, each archive kept only when its SHA-256 is the one SHA-256.txt
// in that release lists, its fonts unpacked for this user only.
func (e Env) applyFonts(ctx context.Context, bases []string) ([]string, []string) {
	dirs := e.fontDirs()
	if len(dirs) == 0 {
		return nil, []string{"fonts: not on this system"}
	}
	src := e.sources().NerdFonts
	txt, err := e.get(ctx, src+"/SHA-256.txt", 1<<20)
	if err != nil {
		return nil, []string{"fonts: " + err.Error()}
	}
	sums := NerdSums(string(txt))
	archives := map[string]bool{}
	var notes []string
	for _, b := range bases {
		a := NerdArchive(sums, b)
		if a == "" {
			notes = append(notes, b+" Nerd Font: not in the latest Nerd Fonts release")
			continue
		}
		archives[a] = true
	}
	names := make([]string, 0, len(archives))
	for a := range archives {
		names = append(names, a)
	}
	sort.Strings(names)
	var done []string
	for _, a := range names {
		zp, err := e.download(ctx, src+"/"+a+".zip", "", sums[a], maxFontZip)
		if err != nil {
			notes = append(notes, a+" Nerd Font: "+err.Error())
			continue
		}
		_, err = unzipFonts(zp, dirs[0])
		_ = os.Remove(zp)
		if err != nil {
			notes = append(notes, a+" Nerd Font: "+err.Error())
			continue
		}
		done = append(done, a+" Nerd Font")
	}
	if len(done) > 0 && e.GOOS == "linux" {
		_, _ = e.Run(ctx, "", "fc-cache", "-f", dirs[0])
	}
	return done, notes
}

// unzipFonts writes the archive's .ttf and .otf files into dir by their own
// names, a font already there left as it is. It answers how many it wrote.
func unzipFonts(zipPath, dir string) (int, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	n := 0
	for _, f := range zr.File {
		name := path.Base(f.Name)
		ext := strings.ToLower(path.Ext(name))
		if (ext != ".ttf" && ext != ".otf") || strings.HasPrefix(name, ".") || f.UncompressedSize64 > maxFontFile {
			continue
		}
		dest := filepath.Join(dir, name)
		if _, err := os.Stat(dest); err == nil {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return n, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, maxFontFile))
		_ = rc.Close()
		if err != nil {
			return n, err
		}
		if err := os.WriteFile(dest, b, 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// applyITerm installs iTerm2 when it is not here, then its settings and
// Dynamic Profiles. The settings go through `defaults import`, so the
// preferences daemon does not overwrite them, and only while iTerm2 is not
// running here (it writes its own on quitting).
func (e Env) applyITerm(ctx context.Context, it *ITerm2) ([]string, []string) {
	var done, notes []string
	if e.itermApp() != "" {
		done = append(done, "iTerm2 (already there)")
	} else if err := e.installITerm(ctx); err != nil {
		notes = append(notes, "iTerm2: "+err.Error())
	} else {
		done = append(done, "iTerm2")
	}
	if len(it.Prefs) > 0 {
		if len(it.Prefs) > maxPrefs || !strings.Contains(string(it.Prefs[:min(len(it.Prefs), 4096)]), "plist") {
			notes = append(notes, "iTerm2's settings: not a property list")
		} else if _, err := e.Run(ctx, "", "pgrep", "-x", "iTerm2"); err == nil {
			notes = append(notes, "iTerm2's settings: iTerm2 is open there; quit it and bring the terminal again")
		} else if err := e.importITermPrefs(ctx, it.Prefs); err != nil {
			notes = append(notes, "iTerm2's settings: "+err.Error())
		} else {
			done = append(done, "iTerm2's settings")
		}
	}
	nprof := 0
	for _, f := range it.Profiles {
		if !safeName(f.Path) || len(f.Data) > maxProfiles {
			continue
		}
		if err := e.writeBacked(WhatTerminal, filepath.Join(e.itermProfilesDir(), f.Path), f.Data, 0o644); err != nil {
			notes = append(notes, "iTerm2 profile "+f.Path+": "+err.Error())
			continue
		}
		nprof++
	}
	if nprof > 0 {
		done = append(done, plural(nprof, "iTerm2 dynamic profile", "iTerm2 dynamic profiles"))
	}
	return done, notes
}

// importITermPrefs keeps the preferences file here as .caprock-backup (once)
// and imports the ones that arrived.
func (e Env) importITermPrefs(ctx context.Context, prefs []byte) error {
	p := e.itermPrefsPath()
	if st, err := os.Stat(p); err == nil {
		if _, err := os.Stat(p + BackupSuffix); errors.Is(err, fs.ErrNotExist) {
			if err := copyFile(p, p+BackupSuffix, st.Mode().Perm()); err != nil {
				return err
			}
		}
	}
	tmp, err := os.CreateTemp("", "caprock-iterm2-*.plist")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, werr := tmp.Write(prefs)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return err
	}
	if _, err := e.Run(ctx, "", "defaults", "import", iTermDomain, name); err != nil {
		return clean("defaults import", err)
	}
	return nil
}

// installITerm downloads the latest stable iTerm2 from iterm2.com, keeps it
// only when its SHA-256 is the one iterm2.com's downloads page prints for it
// and Apple's codesign accepts the app's signature, and moves it into
// /Applications (or ~/Applications when that is not writable for this user).
func (e Env) installITerm(ctx context.Context) error {
	page := e.sources().ITermPage
	b, err := e.get(ctx, page, maxITermPage)
	if err != nil {
		return err
	}
	rel, sum, err := ITermRelease(string(b))
	if err != nil {
		return err
	}
	dest := e.writableApps()
	if dest == "" {
		return errors.New("no Applications folder this user can write to")
	}
	zp, err := e.download(ctx, origin(page)+rel, "", sum, maxITermZip)
	if err != nil {
		return err
	}
	defer os.Remove(zp)
	tmp, err := os.MkdirTemp(dest, ".caprock-iterm2-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if _, err := e.Run(ctx, "", "ditto", "-x", "-k", zp, tmp); err != nil {
		return clean("ditto", err)
	}
	app := filepath.Join(tmp, iTermApp)
	if st, err := os.Stat(app); err != nil || !st.IsDir() {
		return errors.New("the download holds no iTerm.app")
	}
	if _, err := e.Run(ctx, "", "codesign", "--verify", "--deep", "--strict", app); err != nil {
		return errors.New("its signature does not check: " + clean("codesign", err).Error())
	}
	return os.Rename(app, filepath.Join(dest, iTermApp))
}

// writableApps is the first Applications folder this user can write to;
// ~/Applications is made when it is the only one.
func (e Env) writableApps() string {
	dirs := e.appsDirs()
	for _, d := range dirs {
		f, err := os.CreateTemp(d, ".caprock-w-")
		if err != nil {
			continue
		}
		_ = f.Close()
		_ = os.Remove(f.Name())
		return d
	}
	last := dirs[len(dirs)-1]
	if strings.HasPrefix(last, e.Home) && os.MkdirAll(last, 0o755) == nil {
		return last
	}
	return ""
}
