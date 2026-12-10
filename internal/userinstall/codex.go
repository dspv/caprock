package userinstall

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Codex is OpenAI's standalone Codex build, for a computer with no npm (a
// Linux server where the user has no root, a Mac without Node.js): `caprock
// setup install codex`, on that computer's Install click or its linked
// laptop's, and nothing is downloaded before it.
//
// The files are the ones OpenAI's own installer (install.sh, a release asset
// of github.com/openai/codex, read 2026-12-10) takes, from the same place:
//
//   - the version is where github.com/openai/codex/releases/latest redirects
//     (…/releases/tag/rust-v0.175.0), as for the GitHub CLI: no API host;
//   - the archive is codex-package-<target>.tar.gz, the target being OpenAI's
//     name for the platform (x86_64-unknown-linux-musl, aarch64-apple-darwin,
//     …); it holds bin/codex, the ripgrep and, on Linux, the bubblewrap
//     sandbox Codex runs commands in;
//   - it is kept only when its SHA-256 is the one codex-package_SHA256SUMS,
//     published beside it in the same release, lists;
//   - it is unpacked into ~/.local/share/caprock/codex (XDG_DATA_HOME when
//     set), replacing an earlier copy put there the same way, and
//     ~/.local/bin/codex is made a link to its bin/codex — the very place
//     OpenAI's installer links it, which Caprock already looks in
//     (agents.FindBinary) and a terminal's PATH usually carries; where it
//     does not, the checklist's Add to PATH says so.
//
// No root, no other address, and nothing sent but the requests for those
// files. On Windows Codex keeps npm's install, since Node.js installs there
// for the user (`caprock setup install node`).
const Codex = "codex"

// codexRepo is Codex's repository on GitHub.
const codexRepo = "/openai/codex"

// maxUnpacked bounds what an archive may unpack to: the 0.175.0 package is
// about 500 MB unpacked.
const maxUnpacked = 2 << 30

// CodexTarget is OpenAI's name for the platform its standalone build is made
// for (install.sh's vendor_target): the musl builds on Linux, which run on
// any distribution.
func CodexTarget(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "x86_64-unknown-linux-musl", nil
	case "linux/arm64":
		return "aarch64-unknown-linux-musl", nil
	case "darwin/amd64":
		return "x86_64-apple-darwin", nil
	case "darwin/arm64":
		return "aarch64-apple-darwin", nil
	case "windows/amd64", "windows/arm64":
		return "", errors.New("on Windows Codex installs with npm: install Node.js first (caprock setup install node), then npm install -g @openai/codex")
	}
	return "", fmt.Errorf("OpenAI publishes no standalone Codex for %s/%s", goos, goarch)
}

// Command is the command that installs tool for the user through caprock,
// the binary at path ("" names it bare), in the shell a shell tab runs on
// goos: PowerShell on Windows, the login shell elsewhere.
func Command(caprock, goos, tool string) string {
	if caprock == "" {
		return "caprock setup install " + tool
	}
	if goos == "windows" {
		return "& '" + strings.ReplaceAll(caprock, "'", "''") + "' setup install " + tool
	}
	return "'" + strings.ReplaceAll(caprock, "'", `'\''`) + "' setup install " + tool
}

func codexSource(ctx context.Context, o Options) (Source, error) {
	target, err := CodexTarget(o.GOOS, o.GOARCH)
	if err != nil {
		return Source{}, err
	}
	v, err := latestTag(ctx, o, codexRepo, "rust-v")
	if err != nil {
		return Source{}, fmt.Errorf("could not read Codex's latest release: %w", err)
	}
	base := strings.TrimRight(o.GitHubBase, "/") + codexRepo + "/releases/download/rust-v" + v + "/"
	archive := "codex-package-" + target + ".tar.gz"
	return Source{
		Tool: Codex, Version: v,
		Archive: archive, URL: base + archive, SumsURL: base + "codex-package_SHA256SUMS",
		Folder: "codex", Bin: []string{"bin"},
	}, nil
}

func installCodex(ctx context.Context, o Options) (Result, error) {
	if o.Home == "" {
		return Result{}, errors.New("no home folder to install into")
	}
	src, err := Resolve(ctx, Codex, o)
	if err != nil {
		return Result{}, err
	}
	o.Say(fmt.Sprintf("Codex %s, from %s", src.Version, hostOf(src.URL)))
	want, err := expectedSum(ctx, o.Client, src)
	if err != nil {
		return Result{}, err
	}
	data := o.DataHome
	if data == "" {
		data = filepath.Join(o.Home, ".local", "share")
	}
	parent := filepath.Join(data, "caprock")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Result{}, err
	}
	archive, err := download(ctx, o.Client, src.URL, parent, want)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = os.Remove(archive) }()
	o.Say("Downloaded " + src.Archive + ", SHA-256 matches the one " + hostOf(src.SumsURL) + " publishes")
	dir := filepath.Join(parent, src.Folder)
	if err := untar(archive, dir); err != nil {
		return Result{}, err
	}
	bin := filepath.Join(dir, "bin", "codex")
	if fi, err := os.Stat(bin); err != nil || !fi.Mode().IsRegular() {
		return Result{}, errors.New("the archive holds no bin/codex: not installed")
	}
	o.Say("Unpacked into " + dir)
	res := Result{Source: src, Dir: dir}
	binDir := filepath.Join(o.Home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return res, err
	}
	links := []string{"codex"}
	if o.GOOS == "darwin" {
		// install.sh links it beside codex on a Mac.
		links = append(links, "codex-code-mode-host")
	}
	for _, name := range links {
		target := filepath.Join(dir, "bin", name)
		if _, err := os.Stat(target); err != nil {
			continue
		}
		at := filepath.Join(binDir, name)
		if err := relink(target, at); err != nil {
			return res, fmt.Errorf("installed in %s, but %w", dir, err)
		}
		if name == "codex" {
			res.Link = at
		}
	}
	o.Say("Linked " + res.Link + " to it")
	if !onPath(binDir, o.PathEnv) {
		res.Path = []string{binDir}
		o.Say(binDir + " is not on this terminal's PATH: the checklist's Add to PATH puts it there")
	}
	return res, nil
}

// relink makes at a symbolic link to target, replacing a link there, never a
// file someone put there.
func relink(target, at string) error {
	if fi, err := os.Lstat(at); err == nil && fi.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("%s is already there and is not a link: it was left as it is", at)
	}
	tmp := at + ".caprock-new"
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return fmt.Errorf("%s could not be linked: %w", at, err)
	}
	if err := os.Rename(tmp, at); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("%s could not be linked: %w", at, err)
	}
	return nil
}

func onPath(dir, path string) bool {
	for _, d := range filepath.SplitList(path) {
		if d != "" && filepath.Clean(d) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

// untar puts a .tar.gz's regular files and folders into dir, replacing what
// was there; links and every other kind of entry are skipped, as is any
// entry that would land outside dir.
func untar(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("the archive does not open: %w", err)
	}
	stage := dir + ".caprock-new"
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	fail := func(err error) error {
		_ = os.RemoveAll(stage)
		return err
	}
	tr := tar.NewReader(gz)
	files := 0
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(fmt.Errorf("the archive is damaged: %w", err))
		}
		rel, ok := entryPath(h.Name, "")
		if !ok {
			continue
		}
		target := filepath.Join(stage, rel)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fail(err)
			}
		case tar.TypeReg:
			total += h.Size
			if total > maxUnpacked {
				return fail(errors.New("the archive unpacks to more than any release of it: not installed"))
			}
			if err := writeFile(tr, target, os.FileMode(h.Mode).Perm()|0o600, h.Size); err != nil {
				return fail(err)
			}
			files++
		}
	}
	if files == 0 {
		return fail(errors.New("the archive holds nothing to install"))
	}
	return replaceDir(stage, dir)
}

func writeFile(r io.Reader, target string, mode os.FileMode, size int64) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, io.LimitReader(r, size))
	return errors.Join(cerr, out.Close())
}
