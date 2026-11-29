package obsidian

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// A copy of 2nd Brain written into a folder the user picked, usually an
// Obsidian vault (ADR-117; 03-contracts.md § 2nd Brain copies). Export,
// not sync: Caprock writes into one subfolder it owns, one Markdown file per
// memory, and never reads what is written there back in (the import skips
// the subfolder and any file marked as Caprock's).
//
// Caprock's files carry `caprock: true` and `caprock_hash:` in their
// frontmatter; the hash is of the file without that line. A file in the
// subfolder without the marker is the user's, and a marked file whose hash
// no longer matches was edited: both are left alone and reported. Nothing
// outside the subfolder is ever opened for writing.

const (
	// ExportDebounce is how long after 2nd Brain changed a copy is written:
	// a session's read adds memories in a burst, and one write covers it.
	ExportDebounce = 3 * time.Minute
	// nameBytes caps a file name's own length (a memory's id is added),
	// well under every file system's 255 so a deep vault still fits.
	nameBytes = 96
)

// The folders inside a copy's subfolder.
const (
	dirMemories = "Memories"
	dirTopics   = "Topics"
	dirPeople   = "People"
	dirProjects = "Projects"
)

const (
	markerLine = "caprock: true"
	hashKey    = "caprock_hash: "
)

// ErrBadSubfolder is a subfolder that is not one plain folder name.
var ErrBadSubfolder = errors.New("the subfolder must be one folder name: no slashes, not starting with a dot")

// ExportResult is what one write of a copy did.
type ExportResult struct {
	// Memories is how many memory files the copy holds; Index how many
	// topic, people and project notes.
	Memories int `json:"memories"`
	Index    int `json:"index"`
	// Written files were new or changed; Unchanged were already right;
	// Removed were Caprock's, unchanged, and no longer wanted.
	Written   int `json:"written"`
	Unchanged int `json:"unchanged"`
	Removed   int `json:"removed"`
	// Kept is what was left alone: edited by the user, or not Caprock's.
	Kept []store.BrainExportKept `json:"kept"`
	Ms   int64                   `json:"ms"`
}

// Exporter keeps copies of 2nd Brain: one write at a time.
type Exporter struct {
	Store *store.Store
	Now   func() time.Time
	// Exclude is the projects of the folders excluded from 2nd Brain
	// (Settings → 2nd Brain); their memories are not copied.
	Exclude func() []string
	Log     *slog.Logger

	mu   sync.Mutex
	seen map[int64]map[string]wrote
	once sync.Once
	poke chan struct{}
}

// wrote is a file as this daemon last wrote or checked it, so an unchanged
// one is not read again.
type wrote struct {
	sum   string
	mtime int64
	size  int64
}

func (x *Exporter) now() time.Time {
	if x.Now != nil {
		return x.Now()
	}
	return time.Now()
}

func (x *Exporter) pokes() chan struct{} {
	x.once.Do(func() { x.poke = make(chan struct{}, 1) })
	return x.poke
}

// Poke says 2nd Brain changed: the copies are written ExportDebounce later.
func (x *Exporter) Poke() {
	select {
	case x.pokes() <- struct{}{}:
	default:
	}
}

// Run writes the copies FirstLook after it starts, then ExportDebounce
// after each Poke, until ctx ends.
func (x *Exporter) Run(ctx context.Context) {
	first := time.NewTimer(FirstLook)
	defer first.Stop()
	later := time.NewTimer(time.Hour)
	later.Stop()
	defer later.Stop()
	pending := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
			x.WriteAll(ctx)
		case <-x.pokes():
			if !pending {
				pending = true
				later.Reset(ExportDebounce)
			}
		case <-later.C:
			pending = false
			x.WriteAll(ctx)
		}
	}
}

// WriteAll writes every copy that is switched on.
func (x *Exporter) WriteAll(ctx context.Context) {
	list, err := store.ListBrainExports(ctx, x.Store.DB())
	if err != nil {
		x.warn("obsidian: list copies", err)
		return
	}
	for _, e := range list {
		if ctx.Err() != nil {
			return
		}
		if !e.On {
			continue
		}
		if _, _, err := x.Write(ctx, e.ID); err != nil && ctx.Err() == nil {
			x.warn("obsidian: write copy", err)
		}
	}
}

func (x *Exporter) warn(msg string, err error) {
	l := x.Log
	if l == nil {
		l = slog.Default()
	}
	l.Warn(msg, "component", "obsidian", "err", err)
}

// CleanSubfolder checks the folder a copy is written in: one plain folder
// name that SafeName leaves as it is. "" is the default.
func CleanSubfolder(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return store.BrainExportSubfolder, nil
	}
	if strings.HasPrefix(s, ".") || SafeName(s, nameBytes) != s {
		return "", ErrBadSubfolder
	}
	return s, nil
}

// Add starts a copy in dir (switched on) and writes it at once.
func (x *Exporter) Add(ctx context.Context, dir, subfolder string, personal bool) (store.BrainExport, ExportResult, error) {
	dir, err := CleanPath(dir)
	if err != nil {
		return store.BrainExport{}, ExportResult{}, err
	}
	if subfolder, err = CleanSubfolder(subfolder); err != nil {
		return store.BrainExport{}, ExportResult{}, err
	}
	e, err := store.InsertBrainExport(ctx, x.Store.DB(), dir, subfolder, personal, x.now().UnixMilli())
	if err != nil {
		return e, ExportResult{}, err
	}
	return x.Write(ctx, e.ID)
}

// Set switches a copy on or off and Personal memories in or out; a copy
// that is on afterwards is written at once.
func (x *Exporter) Set(ctx context.Context, id int64, on, personal *bool) (store.BrainExport, *ExportResult, error) {
	if err := store.SetBrainExport(ctx, x.Store.DB(), id, on, personal); err != nil {
		return store.BrainExport{}, nil, err
	}
	e, err := store.GetBrainExport(ctx, x.Store.DB(), id)
	if err != nil || !e.On {
		return e, nil, err
	}
	e, r, err := x.Write(ctx, id)
	return e, &r, err
}

// Write writes one copy now, switched on or not: Write now.
func (x *Exporter) Write(ctx context.Context, id int64) (store.BrainExport, ExportResult, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	db := x.Store.DB()
	e, err := store.GetBrainExport(ctx, db, id)
	if err != nil {
		return e, ExportResult{}, err
	}
	r, err := x.write(ctx, e)
	msg := ""
	if err != nil {
		msg = err.Error()
		if errors.Is(err, ErrNotFolder) {
			msg = "the folder is not there"
		}
	}
	if rerr := store.RecordBrainExport(ctx, db, id, r.Memories, r.Kept, msg, x.now().UnixMilli()); rerr != nil && err == nil {
		err = rerr
	}
	if e2, gerr := store.GetBrainExport(ctx, db, id); gerr == nil {
		e = e2
	}
	return e, r, err
}

// RemoveResult is what removing a copy did.
type RemoveResult struct {
	Removed int                     `json:"removed"`
	Kept    []store.BrainExportKept `json:"kept"`
}

// Remove deletes a copy: the files in its subfolder that are Caprock's and
// unchanged since it wrote them, the folders that leaves empty, and the
// setting. Every other file stays, and is reported.
func (x *Exporter) Remove(ctx context.Context, id int64) (RemoveResult, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	db := x.Store.DB()
	out := RemoveResult{Kept: []store.BrainExportKept{}}
	e, err := store.GetBrainExport(ctx, db, id)
	if err != nil {
		return out, err
	}
	delete(x.seen, id)
	if dir, err := CleanPath(e.Dir); err == nil {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return out, err
		}
		defer root.Close()
		files, dirs, err := listCopy(root, e.Subfolder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return out, err
		}
		for _, rel := range sortedKeys(files) {
			data, err := readCopy(root, rel)
			if err != nil {
				continue
			}
			switch own(data) {
			case ownYes:
				if err := root.Remove(rel); err == nil {
					out.Removed++
				}
			case ownEdited:
				out.Kept = append(out.Kept, store.BrainExportKept{Path: rel, Why: "edited"})
			default:
				out.Kept = append(out.Kept, store.BrainExportKept{Path: rel, Why: "not_caprock"})
			}
		}
		// Deepest first; a folder with anything left in it stays.
		sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
		for _, d := range dirs {
			_ = root.Remove(d)
		}
	}
	return out, store.DeleteBrainExport(ctx, db, id)
}

// write brings one copy's subfolder up to date.
func (x *Exporter) write(ctx context.Context, e store.BrainExport) (ExportResult, error) {
	start := x.now()
	r := ExportResult{Kept: []store.BrainExportKept{}}
	dir, err := CleanPath(e.Dir)
	if err != nil {
		return r, err
	}
	db := x.Store.DB()
	data, err := store.ReadBrainExport(ctx, db)
	if err != nil {
		return r, err
	}
	var personal []string
	if !e.Personal {
		labels, err := store.ListFolderLabels(ctx, db)
		if err != nil {
			return r, err
		}
		for _, l := range labels {
			if l.Label == store.FolderLabelPersonal {
				personal = append(personal, filepath.Clean(l.Dir))
			}
		}
	}
	var exclude []string
	if x.Exclude != nil {
		exclude = x.Exclude()
	}
	want, mems := Render(data, RenderOptions{Subfolder: e.Subfolder, Exclude: exclude, Personal: personal})
	r.Memories, r.Index = mems, len(want)-mems
	root, err := os.OpenRoot(dir)
	if err != nil {
		return r, err
	}
	defer root.Close()
	for _, d := range []string{e.Subfolder, path.Join(e.Subfolder, dirMemories), path.Join(e.Subfolder, dirTopics), path.Join(e.Subfolder, dirPeople), path.Join(e.Subfolder, dirProjects)} {
		if err := root.MkdirAll(d, 0o755); err != nil {
			return r, err
		}
	}
	have, _, err := listCopy(root, e.Subfolder)
	if err != nil {
		return r, err
	}
	// Case-insensitive disks (macOS, Windows): one file answers to every
	// spelling of its name, so files are matched by folded name.
	fold := map[string][]string{}
	for rel := range have {
		k := strings.ToLower(rel)
		fold[k] = append(fold[k], rel)
	}
	if x.seen == nil {
		x.seen = map[int64]map[string]wrote{}
	}
	seen := x.seen[e.ID]
	if seen == nil {
		seen = map[string]wrote{}
		x.seen[e.ID] = seen
	}
	keep := func(rel, why string) {
		r.Kept = append(r.Kept, store.BrainExportKept{Path: rel, Why: why})
	}
	wanted := map[string]bool{}
	for _, rel := range sortedKeys(want) {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		content := want[rel]
		wanted[rel] = true
		sum := sumOf(content)
		on := rel
		if _, ok := have[rel]; !ok {
			if names := fold[strings.ToLower(rel)]; len(names) > 0 {
				on = names[0]
			} else {
				on = ""
			}
		}
		if on != "" {
			st := have[on]
			if w, ok := seen[on]; ok && w.sum == sum && w.mtime == st.mtime && w.size == st.size {
				r.Unchanged++
				continue
			}
			old, err := readCopy(root, on)
			if err != nil {
				return r, err
			}
			// The same bytes under another spelling of the name: a disk that
			// folds case kept the old spelling, and the file is right.
			if string(old) == content {
				seen[on] = wrote{sum: sum, mtime: st.mtime, size: st.size}
				r.Unchanged++
				continue
			}
			switch own(old) {
			case ownEdited:
				keep(on, "edited")
				continue
			case ownNo:
				keep(on, "not_caprock")
				continue
			}
		}
		if err := writeAtomic(root, rel, content); err != nil {
			return r, err
		}
		if info, err := root.Stat(rel); err == nil {
			seen[rel] = wrote{sum: sum, mtime: info.ModTime().UnixMilli(), size: info.Size()}
		}
		r.Written++
	}
	wantFold := map[string]bool{}
	for rel := range wanted {
		wantFold[strings.ToLower(rel)] = true
	}
	for _, rel := range sortedKeys(have) {
		if wanted[rel] {
			continue
		}
		// Another spelling of a wanted name is the same file on a disk that
		// folds case, unless the wanted spelling is listed beside it.
		if wantFold[strings.ToLower(rel)] && !twoSpellings(fold[strings.ToLower(rel)], wanted) {
			continue
		}
		data, err := readCopy(root, rel)
		if err != nil {
			continue
		}
		switch own(data) {
		case ownYes:
			if err := root.Remove(rel); err != nil {
				return r, err
			}
			delete(seen, rel)
			r.Removed++
		case ownEdited:
			keep(rel, "edited")
		default:
			keep(rel, "not_caprock")
		}
	}
	r.Ms = x.now().Sub(start).Milliseconds()
	return r, nil
}

// twoSpellings reports whether names (one folded name's files as listed)
// hold a wanted spelling too: then they are two files, not one.
func twoSpellings(names []string, wanted map[string]bool) bool {
	for _, n := range names {
		if wanted[n] {
			return true
		}
	}
	return false
}

type stat struct {
	mtime, size int64
}

// listCopy lists the Markdown files under a copy's subfolder, by path
// relative to the root, and its folders. Links are never followed, and a
// temporary file (a dot name) is not listed.
func listCopy(root *os.Root, sub string) (map[string]stat, []string, error) {
	files := map[string]stat{}
	var dirs []string
	err := fs.WalkDir(root.FS(), sub, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		name := d.Name()
		if !d.Type().IsRegular() || strings.HasPrefix(name, ".") || !strings.EqualFold(path.Ext(name), ".md") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files[p] = stat{mtime: info.ModTime().UnixMilli(), size: info.Size()}
		return nil
	})
	return files, dirs, err
}

func readCopy(root *os.Root, rel string) ([]byte, error) {
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, MaxNoteBytes))
}

// writeAtomic writes a temporary file beside rel and renames it over rel,
// so Obsidian never sees half a file.
func writeAtomic(root *os.Root, rel, content string) error {
	var b [6]byte
	_, _ = rand.Read(b[:])
	tmp := path.Join(path.Dir(rel), ".caprock-"+hex.EncodeToString(b[:])+".tmp")
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := io.WriteString(f, content)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = root.Rename(tmp, rel)
	}
	if werr != nil {
		_ = root.Remove(tmp)
		return fmt.Errorf("write %s: %w", rel, werr)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sumOf(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// ownership is what a file in a copy's subfolder is to Caprock.
type ownership int

const (
	ownNo     ownership = iota // no marker: the user's file
	ownEdited                  // Caprock's marker, changed since it wrote it
	ownYes                     // Caprock's, exactly as it wrote it
)

// own reads a file's frontmatter for Caprock's marker and checks its hash:
// the file's SHA-256 without the hash line.
func own(data []byte) ownership {
	text := string(data)
	if strings.HasPrefix(text, "---\r\n") {
		// Line ends changed (a Git checkout on Windows): Caprock's, edited.
		fm, _, _ := strings.Cut(text[5:], "\r\n---\r\n")
		if strings.Contains("\r\n"+fm+"\r\n", "\r\n"+markerLine+"\r\n") {
			return ownEdited
		}
		return ownNo
	}
	if !strings.HasPrefix(text, "---\n") {
		return ownNo
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return ownNo
	}
	fm := text[4 : 4+end+1]
	marked := false
	sum := ""
	at := -1
	for off := 0; off < len(fm); {
		j := strings.IndexByte(fm[off:], '\n')
		line := fm[off : off+j]
		if line == markerLine {
			marked = true
		}
		if strings.HasPrefix(line, hashKey) && at < 0 {
			sum, at = strings.TrimPrefix(line, hashKey), 4+off
		}
		off += j + 1
	}
	if !marked {
		return ownNo
	}
	if at < 0 {
		return ownEdited
	}
	line := hashKey + sum + "\n"
	if sumOf(text[:at]+text[at+len(line):]) == sum {
		return ownYes
	}
	return ownEdited
}

// seal finishes a file: frontmatter lines, Caprock's marker first, then
// the hash of the whole without its own line, then the body.
func seal(fm []string, body string) string {
	head := "---\n" + markerLine + "\n" + strings.Join(fm, "\n")
	if len(fm) > 0 {
		head += "\n"
	}
	unsealed := head + "---\n" + body
	return head + hashKey + sumOf(unsealed) + "\n---\n" + body
}
