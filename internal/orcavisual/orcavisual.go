// Package orcavisual reads the HTML pages an agent shows inline in an Orca
// chat, so a session Orca started reads the same in Caprock.
//
// Orca (github.com/stablyai/orca, MIT) has the agent save one HTML file in the
// chat's scratch folder — ORCA_CHAT_SCRATCH_DIR, <Orca userData>/chat-scratch/
// <32 hex> — and put `::orca-visual{file="x.html" title="…"}` on a line of its
// own in its reply. Pictures in the page are named by path (`<img
// src="shot.png">`, CSS `url('shots/bg.jpg')`) and Orca fills in their bytes
// when it shows the page. The grammar and the limits below are Orca's, from
// src/shared/native-chat/visuals/native-chat-visual-directive.ts and its
// orca-chat-visuals skill (read 2026-12-22 at commit 7043fcbe).
//
// Here the page is found by its name in Orca's scratch folders, and every
// picture it names inside the page's own folder or the session's folder is
// put in as a data: URL. Nothing outside those folders is read, and nothing
// is fetched from the network.
package orcavisual

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxPage is Orca's limit on a page, in bytes.
	MaxPage = 512 << 10
	// MaxImage, MaxImages and MaxImageCount are Orca's limits on the pictures
	// one page names: 8 MB each, 16 MB and 32 of them in all.
	MaxImage      = 8 << 20
	MaxImages     = 16 << 20
	MaxImageCount = 32
	maxNameLen    = 128
)

// ErrNotFound is a page no scratch folder holds.
var ErrNotFound = errors.New("no such visual")

var (
	nameRe   = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N}._-]*\.html$`)
	deviceRe = regexp.MustCompile(`(?i)^(?:con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³]|conin\$|conout\$)$`)
	chatRe   = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// ValidName reports whether name is a page name Orca's grammar allows: a bare
// .html file name of letters, digits, '.', '_' and '-', never a path, a
// traversal or a Windows device name.
func ValidName(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > maxNameLen || !nameRe.MatchString(name) || strings.Contains(name, "..") {
		return false
	}
	base := name
	if i := strings.IndexByte(name, '.'); i >= 0 {
		base = name[:i]
	}
	return !deviceRe.MatchString(base)
}

// ScratchRoots is where Orca keeps its chats' scratch folders, for each of
// its userData folders.
func ScratchRoots(userData []string) []string {
	out := make([]string, 0, len(userData))
	for _, d := range userData {
		out = append(out, filepath.Join(d, "chat-scratch"))
	}
	return out
}

// Find is the page called name in any chat's scratch folder under roots: the
// newest when more than one holds that name (Orca asks for a new name each
// time, so that is rare).
func Find(roots []string, name string) (string, error) {
	if !ValidName(name) {
		return "", ErrNotFound
	}
	var best string
	var bestAt time.Time
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !chatRe.MatchString(e.Name()) {
				continue
			}
			p := filepath.Join(root, e.Name(), name)
			fi, err := os.Lstat(p)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			if best == "" || fi.ModTime().After(bestAt) {
				best, bestAt = p, fi.ModTime()
			}
		}
	}
	if best == "" {
		return "", ErrNotFound
	}
	return best, nil
}

// Page is a visual ready to show: its HTML with the pictures it names put in,
// and the references that could not be (missing, too large, outside the
// folders allowed, or past the limits), each drawn as a grey placeholder.
type Page struct {
	HTML    string   `json:"html"`
	Missing []string `json:"missing"`
}

// placeholder stands in for a picture that could not be put in, as Orca shows one.
const placeholder = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNjAiIGhlaWdodD0iMTIwIj48cmVjdCB3aWR0aD0iMTYwIiBoZWlnaHQ9IjEyMCIgZmlsbD0iIzg4ODgiLz48L3N2Zz4="

var (
	srcRe = regexp.MustCompile(`(?i)(\ssrc\s*=\s*)(?:"([^"]*)"|'([^']*)')`)
	urlRe = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^'")\s]+))\s*\)`)
)

var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp", ".svg": "image/svg+xml",
}

// Build reads the page at path and puts in the pictures it names. A picture
// is read only from the page's own folder or one of extra (the session's
// folder), after links are followed.
func Build(path string, extra ...string) (Page, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return Page{}, ErrNotFound
	}
	if !fi.Mode().IsRegular() {
		return Page{}, ErrNotFound
	}
	if fi.Size() > MaxPage {
		return Page{}, fmt.Errorf("the page is larger than %d KB", MaxPage>>10)
	}
	f, err := os.Open(path)
	if err != nil {
		return Page{}, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxPage+1))
	_ = f.Close()
	if err != nil {
		return Page{}, err
	}
	if len(raw) > MaxPage {
		return Page{}, fmt.Errorf("the page is larger than %d KB", MaxPage>>10)
	}
	dir := filepath.Dir(path)
	roots := allowedRoots(append([]string{dir}, extra...))
	in := &inliner{dir: dir, roots: roots, done: map[string]string{}}
	html := srcRe.ReplaceAllStringFunc(string(raw), func(m string) string {
		sm := srcRe.FindStringSubmatch(m)
		ref := sm[2] + sm[3]
		data, ok := in.data(ref)
		if !ok {
			return m
		}
		return sm[1] + `"` + data + `"`
	})
	html = urlRe.ReplaceAllStringFunc(html, func(m string) string {
		sm := urlRe.FindStringSubmatch(m)
		ref := sm[1] + sm[2] + sm[3]
		data, ok := in.data(ref)
		if !ok {
			return m
		}
		return `url("` + data + `")`
	})
	return Page{HTML: html, Missing: in.missing}, nil
}

type inliner struct {
	dir     string
	roots   []string
	done    map[string]string
	missing []string
	count   int
	total   int
}

// data is ref as a data: URL, and whether ref names a local picture at all;
// one that cannot be read is the placeholder and is listed as missing.
func (in *inliner) data(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if !local(ref) {
		return "", false
	}
	if d, ok := in.done[ref]; ok {
		return d, true
	}
	d := in.read(ref)
	if d == "" {
		in.missing = append(in.missing, ref)
		d = placeholder
	}
	in.done[ref] = d
	return d, true
}

func (in *inliner) read(ref string) string {
	p := in.resolve(ref)
	if p == "" {
		return ""
	}
	typ, ok := imageTypes[strings.ToLower(filepath.Ext(p))]
	if !ok {
		return ""
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil || !within(real, in.roots) {
		return ""
	}
	fi, err := os.Stat(real)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > MaxImage || in.count >= MaxImageCount || in.total+int(fi.Size()) > MaxImages {
		return ""
	}
	f, err := os.Open(real)
	if err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxImage+1))
	_ = f.Close()
	if err != nil || len(b) > MaxImage {
		return ""
	}
	in.count++
	in.total += len(b)
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b)
}

// resolve is the file ref names: a file:// URL, an absolute path, or a path
// relative to the page's folder ("" when it names none).
func (in *inliner) resolve(ref string) string {
	if strings.HasPrefix(strings.ToLower(ref), "file://") {
		u, err := url.Parse(ref)
		if err != nil {
			return ""
		}
		p := u.Path
		// file:///C:/x on Windows parses to /C:/x.
		if len(p) > 2 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		return filepath.Clean(filepath.FromSlash(p))
	}
	p := ref
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	if filepath.IsAbs(p) || isWindowsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(in.dir, filepath.FromSlash(p))
}

// local is a reference to a file rather than to the web, a data: URL or a
// fragment.
func local(ref string) bool {
	if ref == "" {
		return false
	}
	l := strings.ToLower(ref)
	for _, p := range []string{"data:", "http:", "https:", "blob:", "about:", "#", "//", "mailto:", "javascript:"} {
		if strings.HasPrefix(l, p) {
			return false
		}
	}
	return true
}

func isWindowsAbs(p string) bool {
	return len(p) > 2 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// allowedRoots is each folder with its links followed, for within.
func allowedRoots(dirs []string) []string {
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if r, err := filepath.EvalSymlinks(d); err == nil {
			out = append(out, r)
		}
	}
	return out
}

func within(p string, roots []string) bool {
	for _, r := range roots {
		rel, err := filepath.Rel(r, p)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}
