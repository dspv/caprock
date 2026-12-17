package carry

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// BackupSuffix is added to a file's name when a copy brought here replaces
// it: the first one replaced is kept, so bringing again never loses what was
// there before Caprock.
const BackupSuffix = ".caprock-backup"

// File is one file in flight: its path relative to the folder it belongs in
// (slash-separated), its bytes, and its mode bits.
type File struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
	Mode uint32 `json:"mode,omitempty"`
}

// written is one file a copy wrote here, as the manifest keeps it: where,
// and whether a file was there before (kept as <path>.caprock-backup).
type written struct {
	What   string `json:"what"`
	Path   string `json:"path"`
	Backup bool   `json:"backup"`
}

// manifest is carried-here.json in Caprock's data folder on the computer a
// copy came to: the paths written, never their contents, so *Remove from
// <name>* can put each back as it was.
type manifest struct {
	path string
	mu   *sync.Mutex
}

var manifestMu sync.Mutex

func (e Env) manifest() manifest { return manifest{path: e.Manifest, mu: &manifestMu} }

func (m manifest) load() []written {
	if m.path == "" {
		return nil
	}
	b, err := os.ReadFile(m.path)
	if err != nil {
		return nil
	}
	var list []written
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	return list
}

func (m manifest) save(list []written) error {
	if m.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

// has reports whether an earlier copy wrote path.
func (m manifest) has(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, w := range m.load() {
		if w.Path == path {
			return true
		}
	}
	return false
}

// note keeps that what wrote path; the first entry for a path stands, so
// whether a file was there before Caprock is never forgotten.
func (m manifest) note(what, path string, backup bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.load()
	for _, w := range list {
		if w.Path == path {
			return nil
		}
	}
	return m.save(append(list, written{What: what, Path: path, Backup: backup}))
}

// undo puts back every file what wrote: the backup over it, or the file
// removed when there was none. It answers how many it put back.
func (m manifest) undo(what string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.load()
	var keep []written
	n := 0
	var errs []error
	for _, w := range list {
		if w.What != what {
			keep = append(keep, w)
			continue
		}
		var err error
		if w.Backup {
			err = os.Rename(w.Path+BackupSuffix, w.Path)
		} else {
			err = os.Remove(w.Path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
			keep = append(keep, w)
			continue
		}
		n++
	}
	if err := m.save(keep); err != nil {
		errs = append(errs, err)
	}
	return n, errors.Join(errs...)
}

// writeBacked writes data to path with mode, for what: nothing but the mode
// set again when it already holds exactly that, else the file there kept as
// <path>.caprock-backup unless one is kept already, then written in one
// rename. The folder is made 0700 when missing. Idempotent: a second run with
// the same data changes nothing.
func (e Env) writeBacked(what, path string, data []byte, mode os.FileMode) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return os.Chmod(path, mode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	had := err == nil
	if had && !st.Mode().IsRegular() {
		return errors.New(filepath.Base(path) + " there is not a plain file: left as it is")
	}
	// A file an earlier copy wrote is not what was there before Caprock: only
	// a file the manifest does not list is kept as the backup.
	ours := e.manifest().has(path)
	if had && !ours {
		if _, err := os.Stat(path + BackupSuffix); errors.Is(err, fs.ErrNotExist) {
			if err := copyFile(path, path+BackupSuffix, st.Mode().Perm()); err != nil {
				return err
			}
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".caprock-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(name, mode)); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return e.manifest().note(what, path, had && !ours)
}

func copyFile(from, to string, mode os.FileMode) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, mode)
}
