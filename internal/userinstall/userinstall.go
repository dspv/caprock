// Package userinstall installs Node.js and the GitHub CLI on Windows for the
// signed-in user only, with no administrator prompt (issue #1095, variant A
// of 2026-12-10): `caprock setup install node|gh`, which a linked computer's
// setup step runs in a shell tab there (readiness.UserInstall).
//
// winget offers both only as machine-wide MSIs, which ask for an
// administrator on that PC's own screen — the one place nobody is when the
// main computer sets it up. Both vendors publish a portable archive and its
// SHA-256 beside it, so:
//
//   - the version is read from the vendor: Node.js's newest LTS from
//     nodejs.org/dist/index.json; the GitHub CLI's latest release from where
//     github.com/cli/cli/releases/latest redirects;
//   - the archive and the vendor's checksum file are downloaded from the
//     vendor alone — nodejs.org, and github.com (whose release downloads
//     redirect to its own release-assets host) — and the archive is kept only
//     when its SHA-256 is the one the checksum file lists;
//   - it is unpacked into %LOCALAPPDATA%\Programs\<folder>, replacing an
//     earlier copy put there the same way;
//   - its folder (and npm's global folder, %APPDATA%\npm, for Node.js) is
//     added to the user's PATH in HKCU\Environment — never the machine's —
//     and Windows is told the environment changed, so terminals started from
//     now on find it. This process's own PATH gets it too.
//
// No other address is contacted, and nothing is sent but the requests for
// those files.
//
// Codex's standalone build installs on Linux and macOS the same way, from
// github.com/openai/codex (codex.go).
package userinstall

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The tools it installs.
const (
	Node = "node"
	GH   = "gh"
)

// The vendors' addresses: the only ones contacted.
const (
	NodeDist = "https://nodejs.org/dist"
	GitHub   = "https://github.com"
)

// Bounds on what is downloaded.
const (
	maxIndex   = 8 << 20
	maxSums    = 1 << 20
	maxArchive = 400 << 20
)

// Options are what an install needs; zero values are the real ones.
type Options struct {
	GOOS, GOARCH string
	// LocalAppData and AppData are %LOCALAPPDATA% and %APPDATA%.
	LocalAppData, AppData string
	Client                *http.Client
	// NodeBase and GitHubBase replace NodeDist and GitHub in tests.
	NodeBase, GitHubBase string
	// Say prints one line of progress.
	Say func(string)
	// AddPath adds a folder to the user's PATH and says whether it was
	// missing (userenv.AddUserPath).
	AddPath func(dir string) (bool, error)
	// Home, DataHome ($XDG_DATA_HOME, "" for ~/.local/share) and PathEnv
	// ($PATH) are where Codex goes on Linux and macOS, and whether a
	// terminal finds it there.
	Home, DataHome, PathEnv string
}

// Source is where one install comes from and goes to.
type Source struct {
	Tool    string
	Version string
	// Archive is the file name; URL where it is; SumsURL the vendor's
	// checksum file that lists it.
	Archive, URL, SumsURL string
	// Strip is the folder every entry of the archive sits in ("" none).
	Strip string
	// Folder is its folder under %LOCALAPPDATA%\Programs.
	Folder string
	// Bin are the folders added to the PATH, relative to the install.
	Bin []string
}

// Result is what an install did.
type Result struct {
	Source Source
	// Dir is where it is now; Path the folders added to the user's PATH
	// (Codex: the folder its link is in, when the PATH lacks it).
	Dir  string
	Path []string
	// Link is the command's link in ~/.local/bin (Codex).
	Link string
}

// Label is a tool's name as a person reads it.
func Label(tool string) string {
	switch tool {
	case Node:
		return "Node.js"
	case GH:
		return "GitHub CLI"
	case Codex:
		return "Codex"
	}
	return tool
}

func (o *Options) fill() {
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 10 * time.Minute}
	}
	if o.NodeBase == "" {
		o.NodeBase = NodeDist
	}
	if o.GitHubBase == "" {
		o.GitHubBase = GitHub
	}
	if o.Say == nil {
		o.Say = func(string) {}
	}
	if o.LocalAppData == "" {
		o.LocalAppData = os.Getenv("LOCALAPPDATA")
	}
	if o.AppData == "" {
		o.AppData = os.Getenv("APPDATA")
	}
	if o.Home == "" {
		o.Home, _ = os.UserHomeDir()
	}
	if o.DataHome == "" {
		o.DataHome = os.Getenv("XDG_DATA_HOME")
	}
	if o.PathEnv == "" {
		o.PathEnv = os.Getenv("PATH")
	}
}

// ErrNotWindows is an install of Node.js or the GitHub CLI asked for on macOS
// or Linux, where Homebrew and the distribution's package manager install
// for the user already.
var ErrNotWindows = errors.New("caprock installs these itself only on Windows: use Homebrew on a Mac, or the package manager on Linux")

// Install installs tool for the user.
func Install(ctx context.Context, tool string, o Options) (Result, error) {
	o.fill()
	if tool == Codex {
		return installCodex(ctx, o)
	}
	if o.GOOS != "windows" {
		return Result{}, ErrNotWindows
	}
	if o.LocalAppData == "" {
		return Result{}, errors.New("%LOCALAPPDATA% is not set: no per-user folder to install into")
	}
	if o.AddPath == nil {
		return Result{}, errors.New("no way to add it to the user's PATH")
	}
	src, err := Resolve(ctx, tool, o)
	if err != nil {
		return Result{}, err
	}
	o.Say(fmt.Sprintf("%s %s, from %s", Label(tool), src.Version, hostOf(src.URL)))
	want, err := expectedSum(ctx, o.Client, src)
	if err != nil {
		return Result{}, err
	}
	programs := filepath.Join(o.LocalAppData, "Programs")
	if err := os.MkdirAll(programs, 0o755); err != nil {
		return Result{}, err
	}
	archive, err := download(ctx, o.Client, src.URL, programs, want)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = os.Remove(archive) }()
	o.Say("Downloaded " + src.Archive + ", SHA-256 matches the one " + hostOf(src.SumsURL) + " publishes")
	dir := filepath.Join(programs, src.Folder)
	if err := unpack(archive, src.Strip, dir); err != nil {
		return Result{}, err
	}
	o.Say("Unpacked into " + dir)
	res := Result{Source: src, Dir: dir}
	add := make([]string, 0, len(src.Bin)+1)
	for _, b := range src.Bin {
		add = append(add, filepath.Join(dir, b))
	}
	if tool == Node && o.AppData != "" {
		// Where `npm install -g` puts commands on Windows (npm's own
		// default prefix): the agents installed with npm live there.
		add = append(add, filepath.Join(o.AppData, "npm"))
	}
	for _, d := range add {
		added, err := o.AddPath(d)
		if err != nil {
			return res, fmt.Errorf("installed in %s, but it could not be added to your PATH: %w", dir, err)
		}
		if added {
			res.Path = append(res.Path, d)
		}
	}
	if len(res.Path) > 0 {
		o.Say("Added to your PATH (this user only): " + strings.Join(res.Path, ", "))
	} else {
		o.Say("Already on your PATH")
	}
	return res, nil
}

// Resolve reads the version to install from the vendor and names the files.
func Resolve(ctx context.Context, tool string, o Options) (Source, error) {
	o.fill()
	if tool == Codex {
		return codexSource(ctx, o)
	}
	arch, err := winArch(tool, o.GOARCH)
	if err != nil {
		return Source{}, err
	}
	switch tool {
	case Node:
		v, err := nodeLTS(ctx, o.Client, o.NodeBase, "win-"+arch+"-zip")
		if err != nil {
			return Source{}, err
		}
		name := "node-" + v + "-win-" + arch
		base := strings.TrimRight(o.NodeBase, "/") + "/" + v + "/"
		return Source{
			Tool: Node, Version: strings.TrimPrefix(v, "v"),
			Archive: name + ".zip", URL: base + name + ".zip", SumsURL: base + "SHASUMS256.txt",
			Strip: name, Folder: "nodejs", Bin: []string{"."},
		}, nil
	case GH:
		v, err := latestTag(ctx, o, "/cli/cli", "v")
		if err != nil {
			return Source{}, fmt.Errorf("could not read the GitHub CLI's latest release: %w", err)
		}
		base := strings.TrimRight(o.GitHubBase, "/") + "/cli/cli/releases/download/v" + v + "/"
		archive := "gh_" + v + "_windows_" + arch + ".zip"
		return Source{
			Tool: GH, Version: v,
			Archive: archive, URL: base + archive, SumsURL: base + "gh_" + v + "_checksums.txt",
			Folder: "GitHub CLI", Bin: []string{"bin"},
		}, nil
	}
	return Source{}, fmt.Errorf("%q is not a tool caprock installs: say node, gh or codex", tool)
}

// winArch is the vendors' name for this processor.
func winArch(tool, goarch string) (string, error) {
	switch goarch {
	case "amd64", "":
		if tool == Node {
			return "x64", nil
		}
		return "amd64", nil
	case "arm64":
		return "arm64", nil
	}
	return "", fmt.Errorf("no %s archive for %s Windows", Label(tool), goarch)
}

// nodeLTS is the newest Node.js release marked LTS that has the file kind
// (index.json lists newest first; "lts" is false or the line's name).
func nodeLTS(ctx context.Context, hc *http.Client, base, kind string) (string, error) {
	body, err := get(ctx, hc, strings.TrimRight(base, "/")+"/index.json", maxIndex)
	if err != nil {
		return "", fmt.Errorf("could not read Node.js's releases: %w", err)
	}
	var rels []struct {
		Version string          `json:"version"`
		LTS     json.RawMessage `json:"lts"`
		Files   []string        `json:"files"`
	}
	if err := json.Unmarshal(body, &rels); err != nil {
		return "", errors.New("the release list nodejs.org answered is not one this Caprock reads")
	}
	for _, r := range rels {
		lts := strings.TrimSpace(string(r.LTS))
		if lts == "" || lts == "false" || lts == "null" || !nodeVersion.MatchString(r.Version) {
			continue
		}
		for _, f := range r.Files {
			if f == kind {
				return r.Version, nil
			}
		}
	}
	return "", errors.New("nodejs.org lists no LTS release for this computer")
}

var (
	nodeVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	ghVersion   = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

// latestTag is a GitHub repository's latest release, from where
// <repo>/releases/latest redirects (…/releases/tag/v2.106.1 for the GitHub
// CLI, …/releases/tag/rust-v0.175.0 for Codex), as the site's win.ps1 reads
// Caprock's own: no API host is asked. prefix is what comes before the
// version in the tag.
func latestTag(ctx context.Context, o Options, repo, prefix string) (string, error) {
	nc := *o.Client
	nc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(o.GitHubBase, "/")+repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "caprock")
	res, err := nc.Do(req)
	if err != nil {
		return "", err
	}
	_ = res.Body.Close()
	loc := res.Header.Get("Location")
	_, tag, ok := strings.Cut(loc, "/releases/tag/"+prefix)
	if !ok || !ghVersion.MatchString(tag) {
		return "", fmt.Errorf("it answered %d", res.StatusCode)
	}
	return tag, nil
}

// expectedSum is the SHA-256 the vendor's checksum file lists for the
// archive: lines of "<hex>  <name>" (sha256sum's format, "*" before a name
// read as binary allowed).
func expectedSum(ctx context.Context, hc *http.Client, src Source) (string, error) {
	body, err := get(ctx, hc, src.SumsURL, maxSums)
	if err != nil {
		return "", fmt.Errorf("could not read %s's checksums: %w", Label(src.Tool), err)
	}
	sum := SumFor(string(body), src.Archive)
	if sum == "" {
		return "", fmt.Errorf("%s's checksum file does not list %s: not installed", Label(src.Tool), src.Archive)
	}
	return sum, nil
}

// SumFor is the SHA-256 a checksum file lists for name, lower case, or "".
func SumFor(sums, name string) string {
	sc := bufio.NewScanner(strings.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 || strings.TrimPrefix(f[1], "*") != name {
			continue
		}
		h := strings.ToLower(f[0])
		if b, err := hex.DecodeString(h); err == nil && len(b) == sha256.Size {
			return h
		}
	}
	return ""
}

// get reads url whole, refusing an answer longer than limit.
func get(ctx context.Context, hc *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "caprock")
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", hostOf(url), res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s answered more than expected", hostOf(url))
	}
	return b, nil
}

// download saves url into a new file in dir while hashing it, and keeps it
// only when its SHA-256 is want.
func download(ctx context.Context, hc *http.Client, url, dir, want string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "caprock")
	res, err := hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("the download failed: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the download failed: %s answered %d", hostOf(url), res.StatusCode)
	}
	f, err := os.CreateTemp(dir, ".caprock-download-*")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, cerr := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, maxArchive+1))
	if err := errors.Join(cerr, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("the download failed: %w", err)
	}
	if n > maxArchive {
		_ = os.Remove(f.Name())
		return "", errors.New("the download is larger than any release of it: not installed")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("the download's SHA-256 is %s, not the %s its maker lists: not installed", got, want)
	}
	return f.Name(), nil
}

// unpack puts the archive's entries under strip into dir, replacing what was
// there. It is unpacked beside dir first, so a failure leaves the old copy.
func unpack(archive, strip, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("the archive does not open: %w", err)
	}
	defer func() { _ = zr.Close() }()
	stage := dir + ".caprock-new"
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	files := 0
	for _, f := range zr.File {
		rel, ok := entryPath(f.Name, strip)
		if !ok {
			continue
		}
		target := filepath.Join(stage, rel)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				_ = os.RemoveAll(stage)
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue // no links out of the folder
		}
		if err := writeEntry(f, target); err != nil {
			_ = os.RemoveAll(stage)
			return err
		}
		files++
	}
	if files == 0 {
		_ = os.RemoveAll(stage)
		return errors.New("the archive holds nothing to install")
	}
	return replaceDir(stage, dir)
}

// replaceDir puts the unpacked stage where dir is, keeping the old copy
// until the new one is in place.
func replaceDir(stage, dir string) error {
	old := dir + ".caprock-old"
	_ = os.RemoveAll(old)
	if _, err := os.Stat(dir); err == nil {
		if err := os.Rename(dir, old); err != nil {
			_ = os.RemoveAll(stage)
			return fmt.Errorf("%s is in use: close what runs from it, then try again (%w)", dir, err)
		}
	}
	if err := os.Rename(stage, dir); err != nil {
		_ = os.Rename(old, dir)
		_ = os.RemoveAll(stage)
		return err
	}
	_ = os.RemoveAll(old)
	return nil
}

// entryPath is an archive entry's path under strip, cleaned; false for one
// outside strip, or one that would land outside the install folder.
func entryPath(name, strip string) (string, bool) {
	name = strings.ReplaceAll(name, `\`, "/")
	if strip != "" {
		rest, ok := strings.CutPrefix(name, strip+"/")
		if !ok {
			return "", false
		}
		name = rest
	}
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", false
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
		return "", false
	}
	return clean, true
}

func writeEntry(f *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, io.LimitReader(rc, maxArchive))
	return errors.Join(cerr, out.Close())
}

func hostOf(u string) string {
	rest := u
	if _, after, ok := strings.Cut(u, "://"); ok {
		rest = after
	}
	host, _, _ := strings.Cut(rest, "/")
	return host
}
