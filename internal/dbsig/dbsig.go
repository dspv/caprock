// Package dbsig tells whether another program's SQLite database changed
// since a reader last read it all, by its file's and its -wal's size and
// modification time: a stat of two files instead of a query of every row.
//
// The readers of Cursor's, Hermes Agent's and OpenCode's databases poll every
// few seconds. Each pass listed every session in the database to find the one
// or two that moved, on an idle machine for nothing. A database in WAL mode
// takes a commit into its -wal file and moves it into the main file at a
// checkpoint, so one of the two changes on every write.
package dbsig

import (
	"fmt"
	"os"
	"sync"
)

// Of is the database's and its WAL's size and modification time; a file
// that is missing says so.
func Of(path string) string {
	sig := ""
	for _, p := range []string{path, path + "-wal"} {
		if fi, err := os.Stat(p); err == nil {
			sig += fmt.Sprintf("%d:%d|", fi.Size(), fi.ModTime().UnixNano())
		} else {
			sig += "-|"
		}
	}
	return sig
}

// Gate is one reader's memory of the signature its last complete pass read.
// The zero Gate, or one with no Path, lets every pass through.
type Gate struct {
	// Path is the database file.
	Path string

	mu   sync.Mutex
	last string
}

// Changed reports whether the database moved since the signature last
// passed to Read, and the signature now, to pass to Read once the pass has
// read it all. A pass that fails leaves the gate open for the next one.
func (g *Gate) Changed() (sig string, changed bool) {
	if g == nil || g.Path == "" {
		return "", true
	}
	sig = Of(g.Path)
	g.mu.Lock()
	defer g.mu.Unlock()
	return sig, g.last == "" || sig != g.last
}

// Read records that a pass read everything the database held at sig.
func (g *Gate) Read(sig string) {
	if g == nil || g.Path == "" {
		return
	}
	g.mu.Lock()
	g.last = sig
	g.mu.Unlock()
}
