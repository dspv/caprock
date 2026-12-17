package carry

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Sources are where the computer a terminal is brought to downloads from,
// each its maker's own (ADR-129). Tests point them at a local server; no
// test downloads the real files.
type Sources struct {
	// OhMyZsh is the official Oh My Zsh repository, cloned with git.
	OhMyZsh string
	// ITermPage is iTerm2's downloads page: it links each release's zip and
	// prints its SHA-256 in a PGP-signed block after it.
	ITermPage string
	// NerdFonts is the latest Nerd Fonts release's download folder:
	// SHA-256.txt and one archive per family.
	NerdFonts string
}

// DefaultSources are the makers' addresses, read 2026-12-17.
var DefaultSources = Sources{
	OhMyZsh:   "https://github.com/ohmyzsh/ohmyzsh.git",
	ITermPage: "https://iterm2.com/downloads.html",
	NerdFonts: "https://github.com/ryanoasis/nerd-fonts/releases/latest/download",
}

func (e Env) sources() Sources {
	s := e.Sources
	d := DefaultSources
	if s.OhMyZsh == "" {
		s.OhMyZsh = d.OhMyZsh
	}
	if s.ITermPage == "" {
		s.ITermPage = d.ITermPage
	}
	if s.NerdFonts == "" {
		s.NerdFonts = d.NerdFonts
	}
	return s
}

func (e Env) client() *http.Client {
	if e.HTTP != nil {
		return e.HTTP
	}
	return &http.Client{Timeout: 15 * time.Minute}
}

// get answers url's body, at most max bytes.
func (e Env) get(ctx context.Context, url string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := e.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", hostOf(url), res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s sent more than expected", hostOf(url))
	}
	return b, nil
}

// download saves url into dir and keeps it only when its SHA-256 is want;
// otherwise the file is removed and nothing is used.
func (e Env) download(ctx context.Context, url, dir, want string, max int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	res, err := e.client().Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %s", hostOf(url), res.Status)
	}
	f, err := os.CreateTemp(dir, ".caprock-download-*")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, max+1))
	cerr := f.Close()
	if err = errors.Join(err, cerr); err == nil && n > max {
		err = fmt.Errorf("%s sent more than expected", hostOf(url))
	}
	if err == nil && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		err = fmt.Errorf("the download from %s does not match the SHA-256 its maker publishes: not used", hostOf(url))
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	h, _, _ := strings.Cut(u, "/")
	return h
}

var (
	// The path is kept and fetched from the page's own host: a link to
	// anywhere else is never followed.
	itermZipRe = regexp.MustCompile(`href="(?:https://iterm2\.com)?(/downloads/stable/iTerm2-[0-9_]+\.zip)"`)
	hexLineRe  = regexp.MustCompile(`(?m)^\s*([0-9a-fA-F]{64})\s*$`)
)

// ITermRelease reads iTerm2's downloads page: the path of the first stable
// zip it links and the SHA-256 printed after it, in the signed block before
// the next release. No hash there means none is trusted.
func ITermRelease(page string) (path, sum string, err error) {
	locs := itermZipRe.FindAllStringSubmatchIndex(page, 2)
	if len(locs) == 0 {
		return "", "", errors.New("iterm2.com's downloads page lists no stable release this Caprock reads")
	}
	path = page[locs[0][2]:locs[0][3]]
	end := len(page)
	if len(locs) > 1 {
		end = locs[1][0]
	}
	block := page[locs[0][1]:end]
	i := strings.Index(block, "Hash: SHA256")
	if i < 0 {
		return "", "", errors.New("iterm2.com's downloads page prints no SHA-256 for " + path)
	}
	m := hexLineRe.FindStringSubmatch(block[i:])
	if m == nil {
		return "", "", errors.New("iterm2.com's downloads page prints no SHA-256 for " + path)
	}
	return path, strings.ToLower(m[1]), nil
}

// origin is a URL's scheme and host: where a path read from its page is
// fetched.
func origin(u string) string {
	scheme, rest, ok := strings.Cut(u, "://")
	if !ok {
		return u
	}
	h, _, _ := strings.Cut(rest, "/")
	return scheme + "://" + h
}

// NerdSums reads a Nerd Fonts release's SHA-256.txt: archive name to hash,
// the .zip archives only (Go unpacks zip; .tar.xz would need xz there).
func NerdSums(txt string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(txt))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 || len(f[0]) != 64 || !strings.HasSuffix(f[1], ".zip") {
			continue
		}
		out[strings.TrimSuffix(f[1], ".zip")] = strings.ToLower(f[0])
	}
	return out
}

// NerdArchive is the release's archive that holds a family: the longest
// archive name its file names start with (Meslo for MesloLGS), "" when the
// release has none.
func NerdArchive(sums map[string]string, base string) string {
	names := make([]string, 0, len(sums))
	for n := range sums {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	lb := strings.ToLower(base)
	for _, n := range names {
		if strings.HasPrefix(lb, strings.ToLower(n)) {
			return n
		}
	}
	return ""
}
