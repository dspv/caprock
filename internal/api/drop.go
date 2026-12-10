package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/store"
)

// Files and folders dropped on a session that runs here, from the owner's
// other computer (issue #1346), the receiving side.
//
// A file dropped from Finder on the laptop has a path only the laptop knows,
// so typing it into a session on this computer gave the agent a path that
// does not exist here. Instead the laptop sends the bytes, in parts, through
// the link it already has (ADR-067: end-to-end encrypted, as this computer's
// paired device of kind machine), and they land in the session's own folder,
// under `dropped/`, where the agent can read them by a path that exists here.
//
// Four calls, in order, all JSON (the forgery guard's rule, csrf.go):
//
//	POST   /v1/drop                {v, session, tops, files, dirs} → {v, id, paths, chunk}
//	POST   /v1/drop/{id}/chunk     {file, off, data: base64}       → {written}
//	POST   /v1/drop/{id}/done      {}                              → {paths}
//	DELETE /v1/drop/{id}                                           → 204
//
// Begin reserves a name for each dropped item under `<folder>/dropped/`
// (`report.pdf`, else `report-2.pdf`, …: nothing already there is ever
// written over) and creates the whole tree empty, so the paths the laptop
// types are known from the start. Parts are written in order, one file at a
// time; Done checks every file is whole. Cancel, or a drop left idle for
// dropIdle, removes what it reserved.
//
// Nothing here runs or opens what it writes. Files are 0644 and folders
// 0755, as a project's own files are; execute bits do not travel.

const (
	// dropVersion is the protocol above. A laptop speaking another one is
	// refused with this one named, so it can say which side to update.
	dropVersion = 1
	// dropLimit caps one drop, every file in it together.
	dropLimit = 1 << 30
	// dropMaxFiles caps the files in one drop: a folder with node_modules in
	// it is not what anyone meant to hand an agent.
	dropMaxFiles = 10_000
	// dropChunkMax is the most file bytes one part may carry. The laptop sends
	// less (dropSendChunk); this bounds what a caller can make this daemon hold.
	dropChunkMax = 4 << 20
	// dropIdle is how long a drop with no part may wait before it is removed.
	dropIdle = 30 * time.Minute
	// dropMaxJobs bounds the drops open at once.
	dropMaxJobs = 8
	// dropFolderName is where drops land inside a session's folder.
	dropFolderName = "dropped"
	// dropNameMax is the longest name one path component may have, in bytes:
	// what macOS, Linux and Windows file systems all take.
	dropNameMax = 255
)

// dropTop is one item the user dropped: a file or a folder, by its name.
type dropTop struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir,omitempty"`
}

// dropFileSpec is one file of a drop: under top, at path (slash-separated,
// relative to the top; empty when the top is this file), of size bytes.
type dropFileSpec struct {
	Top  int    `json:"top"`
	Path string `json:"path,omitempty"`
	Size int64  `json:"size"`
}

// dropDirSpec is one folder inside a dropped folder, kept even when empty.
type dropDirSpec struct {
	Top  int    `json:"top"`
	Path string `json:"path"`
}

// dropBegin is POST /v1/drop's body.
type dropBegin struct {
	V       int            `json:"v"`
	Session string         `json:"session"`
	Tops    []dropTop      `json:"tops"`
	Files   []dropFileSpec `json:"files"`
	Dirs    []dropDirSpec  `json:"dirs,omitempty"`
}

// dropBegun is its answer: paths are the tops' full paths here, in order.
type dropBegun struct {
	V     int      `json:"v"`
	ID    string   `json:"id"`
	Paths []string `json:"paths"`
	Chunk int      `json:"chunk"`
}

// dropJob is one drop under way.
type dropJob struct {
	mu      sync.Mutex
	tops    []string
	files   []dropFileState
	touched time.Time
}

type dropFileState struct {
	path          string
	size, written int64
}

// dropName reports why one path component cannot be written, or nil. The
// user's own names are kept — a folder's files must keep theirs for the
// folder to make sense — so this refuses only what is not a name at all:
// empty, `.` and `..`, a separator, a control character, invalid UTF-8.
func dropName(s string) error {
	switch {
	case s == "" || s == "." || s == "..":
		return fmt.Errorf("%q is not a file name", s)
	case len(s) > dropNameMax:
		return fmt.Errorf("%q is longer than %d bytes", s[:40]+"…", dropNameMax)
	case !utf8.ValidString(s):
		return errors.New("a name is not valid UTF-8")
	case strings.ContainsAny(s, `/\`):
		return fmt.Errorf("%q has a path separator in it", s)
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%q has a control character in it", s)
		}
	}
	return nil
}

// dropRel checks a slash-separated path inside a dropped folder.
func dropRel(p string) error {
	if p == "" {
		return errors.New("a path inside a folder is empty")
	}
	for _, c := range strings.Split(p, "/") {
		if err := dropName(c); err != nil {
			return err
		}
	}
	return nil
}

// checkDrop validates a begin request on its own: shape, names, sizes, and
// that no path is both a file and a folder or named twice.
func checkDrop(b dropBegin) error {
	if len(b.Tops) == 0 {
		return errors.New("nothing was dropped")
	}
	if len(b.Files) > dropMaxFiles {
		return fmt.Errorf("%d files: a drop takes at most %d", len(b.Files), dropMaxFiles)
	}
	for _, t := range b.Tops {
		if err := dropName(t.Name); err != nil {
			return err
		}
	}
	files := map[string]bool{}
	dirs := map[string]bool{}
	fileTops := map[int]bool{}
	var total int64
	for _, f := range b.Files {
		if f.Top < 0 || f.Top >= len(b.Tops) {
			return errors.New("a file names an item that was not dropped")
		}
		if f.Size < 0 {
			return errors.New("a file has a negative size")
		}
		total += f.Size
		if total > dropLimit {
			return fmt.Errorf("%s: a drop takes at most %s", humanBytes(total), humanBytes(dropLimit))
		}
		top := b.Tops[f.Top]
		if !top.Dir {
			if f.Path != "" || fileTops[f.Top] {
				return fmt.Errorf("%q is a file, not a folder", top.Name)
			}
			fileTops[f.Top] = true
			continue
		}
		if err := dropRel(f.Path); err != nil {
			return err
		}
		k := fmt.Sprintf("%d/%s", f.Top, f.Path)
		if files[k] {
			return fmt.Errorf("%q is named twice", f.Path)
		}
		files[k] = true
	}
	for i, t := range b.Tops {
		if !t.Dir && !fileTops[i] {
			return fmt.Errorf("%q is a file with no size sent", t.Name)
		}
	}
	for _, d := range b.Dirs {
		if d.Top < 0 || d.Top >= len(b.Tops) || !b.Tops[d.Top].Dir {
			return errors.New("a folder names an item that is not a dropped folder")
		}
		if err := dropRel(d.Path); err != nil {
			return err
		}
		dirs[fmt.Sprintf("%d/%s", d.Top, d.Path)] = true
	}
	// A file may not sit where a folder is, nor inside another file.
	for k := range files {
		if dirs[k] {
			return fmt.Errorf("%q is both a file and a folder", k[strings.IndexByte(k, '/')+1:])
		}
		for i := strings.LastIndexByte(k, '/'); i > strings.IndexByte(k, '/'); i = strings.LastIndexByte(k[:i], '/') {
			if files[k[:i]] {
				return fmt.Errorf("%q is inside a file", k[strings.IndexByte(k, '/')+1:])
			}
		}
	}
	return nil
}

// humanBytes is a size as the refusals say it.
func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// reserveDropName creates name under dir — an empty file, or a folder — or,
// when something of that name is there, the first free `stem-2.ext`,
// `stem-3.ext`, … . Created exclusively, so two drops of one name at once get
// two names and nothing already there is ever opened.
func reserveDropName(dir, name string, isDir bool) (string, error) {
	stem, ext := name, ""
	if !isDir {
		if e := filepath.Ext(name); e != name {
			stem, ext = strings.TrimSuffix(name, e), e
		}
	}
	for i := 1; i <= 999; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		p := filepath.Join(dir, n)
		var err error
		if isDir {
			err = os.Mkdir(p, 0o755)
		} else {
			var f *os.File
			if f, err = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
				err = f.Close()
			}
		}
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("%q: too many of that name in %s already", name, dir)
}

// dropFolder is where a session's drops land: its folder (a shell tab's, or
// the session's working folder, else its repository's root) plus `dropped`.
func (s *Server) dropFolder(ctx context.Context, session string) (string, error) {
	dir := ""
	if s.d.Shells != nil {
		for _, sh := range s.d.Shells.Shells() {
			if sh.ID == session {
				dir = sh.Cwd
			}
		}
	}
	if dir == "" && s.d.Store != nil {
		sess, err := store.GetSession(ctx, s.d.Store.DB(), session)
		if err != nil {
			return "", errors.New("no such session on this computer")
		}
		dir = sess.Cwd
		if dir == "" {
			dir = sess.RepoRoot
		}
	}
	if dir == "" || !filepath.IsAbs(dir) {
		return "", errors.New("that session has no folder on this computer")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("the session's folder %s is not there", dir)
	}
	return filepath.Join(dir, dropFolderName), nil
}

// handleDropBegin reserves the names, creates the tree empty and answers
// where each dropped item is.
func (s *Server) handleDropBegin(w http.ResponseWriter, r *http.Request) {
	var b dropBegin
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the body is not the JSON this endpoint takes"})
		return
	}
	if b.V != dropVersion {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": fmt.Sprintf("this computer takes dropped files in version %d and was sent version %d: update Caprock on the computer you dropped from", dropVersion, b.V),
			"v":     dropVersion,
		})
		return
	}
	if err := checkDrop(b); err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "at most") {
			code = http.StatusRequestEntityTooLarge
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	root, err := s.dropFolder(r.Context(), b.Session)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	s.sweepDrops(time.Now())
	s.dropMu.Lock()
	open := len(s.drops)
	s.dropMu.Unlock()
	if open >= dropMaxJobs {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many drops are under way on this computer: wait for one to finish"})
		return
	}
	job, err := makeDrop(root, b)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot write: " + err.Error()})
		return
	}
	var idb [12]byte
	if _, err := rand.Read(idb[:]); err != nil {
		job.remove()
		s.fail(w, err)
		return
	}
	id := hex.EncodeToString(idb[:])
	s.dropMu.Lock()
	if s.drops == nil {
		s.drops = map[string]*dropJob{}
	}
	s.drops[id] = job
	s.dropMu.Unlock()
	s.d.Log.Info("drop begun", "component", "api", "drop", id, "files", len(job.files), "into", root)
	writeJSON(w, http.StatusOK, dropBegun{V: dropVersion, ID: id, Paths: job.tops, Chunk: dropChunkMax})
}

// makeDrop reserves the tops under root and creates every folder and file
// empty. On failure nothing it made is left.
func makeDrop(root string, b dropBegin) (*dropJob, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	job := &dropJob{touched: time.Now()}
	for _, t := range b.Tops {
		p, err := reserveDropName(root, t.Name, t.Dir)
		if err != nil {
			job.remove()
			return nil, err
		}
		job.tops = append(job.tops, p)
	}
	for _, d := range b.Dirs {
		if err := os.MkdirAll(filepath.Join(job.tops[d.Top], filepath.FromSlash(d.Path)), 0o755); err != nil {
			job.remove()
			return nil, err
		}
	}
	for _, f := range b.Files {
		p := job.tops[f.Top]
		if f.Path != "" {
			p = filepath.Join(p, filepath.FromSlash(f.Path))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				job.remove()
				return nil, err
			}
			fh, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				job.remove()
				return nil, err
			}
			_ = fh.Close()
		}
		job.files = append(job.files, dropFileState{path: p, size: f.Size})
	}
	return job, nil
}

// remove deletes what the drop reserved: only paths it created itself.
func (j *dropJob) remove() {
	for _, p := range j.tops {
		_ = os.RemoveAll(p)
	}
}

// sweepDrops removes drops idle since before now-dropIdle: a laptop that went
// away mid-drop leaves no half-written files behind for good.
func (s *Server) sweepDrops(now time.Time) {
	s.dropMu.Lock()
	var stale []*dropJob
	for id, j := range s.drops {
		j.mu.Lock()
		old := now.Sub(j.touched) > dropIdle
		j.mu.Unlock()
		if old {
			stale = append(stale, j)
			delete(s.drops, id)
		}
	}
	s.dropMu.Unlock()
	for _, j := range stale {
		j.remove()
	}
}

// dropJobOf is drop id, or an answer saying it is gone.
func (s *Server) dropJobOf(w http.ResponseWriter, id string) *dropJob {
	s.dropMu.Lock()
	j := s.drops[id]
	s.dropMu.Unlock()
	if j == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such drop on this computer: it finished, was cancelled or waited too long"})
	}
	return j
}

// handleDropChunk writes one part of one file at the offset it says, which
// must be where that file has got to — so a part sent twice is refused, not
// written twice, and the answer says where to go on from.
func (s *Server) handleDropChunk(w http.ResponseWriter, r *http.Request) {
	var b struct {
		File int    `json:"file"`
		Off  int64  `json:"off"`
		Data string `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, dropChunkMax/3*4+(64<<10))).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the body is not the JSON this endpoint takes, or the part is too large"})
		return
	}
	j := s.dropJobOf(w, r.PathValue("id"))
	if j == nil {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(b.Data)
	if err != nil || len(raw) > dropChunkMax {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "data is not valid base64, or the part is too large"})
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if b.File < 0 || b.File >= len(j.files) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no such file in this drop"})
		return
	}
	f := &j.files[b.File]
	if b.Off != f.written {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "that part is not where the file has got to", "written": f.written})
		return
	}
	if f.written+int64(len(raw)) > f.size {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that part runs past the file's size"})
		return
	}
	fh, err := os.OpenFile(f.path, os.O_WRONLY, 0)
	if err == nil {
		_, err = fh.WriteAt(raw, b.Off)
		if cerr := fh.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot write: " + err.Error()})
		return
	}
	f.written += int64(len(raw))
	j.touched = time.Now()
	writeJSON(w, http.StatusOK, map[string]int64{"written": f.written})
}

// handleDropDone checks every file is whole and answers the tops' paths.
func (s *Server) handleDropDone(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j := s.dropJobOf(w, id)
	if j == nil {
		return
	}
	j.mu.Lock()
	for _, f := range j.files {
		if f.written != f.size {
			j.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("%s has %d of its %d bytes", filepath.Base(f.path), f.written, f.size)})
			return
		}
	}
	tops := j.tops
	j.mu.Unlock()
	s.dropMu.Lock()
	delete(s.drops, id)
	s.dropMu.Unlock()
	writeJSON(w, http.StatusOK, map[string][]string{"paths": tops})
}

// handleDropCancel removes what a drop reserved and forgets it.
func (s *Server) handleDropCancel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.dropMu.Lock()
	j := s.drops[id]
	delete(s.drops, id)
	s.dropMu.Unlock()
	if j != nil {
		j.mu.Lock()
		j.remove()
		j.mu.Unlock()
	}
	w.WriteHeader(http.StatusNoContent)
}
