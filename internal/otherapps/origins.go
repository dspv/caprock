package otherapps

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // read-only look at Codex's thread list
)

// The Claude and Codex desktop apps run the same agents, which mark each
// session at the top of its transcript with who started it:
//
//   - Claude Code writes "entrypoint" on its lines: "cli" from a terminal,
//     "sdk-cli" from a program; "claude-desktop" is the value the Claude app's
//     Code tab is expected to write (none on the machine this was built on);
//   - Codex writes "originator" in its first line, session_meta: "codex-tui"
//     from the terminal, "codex_exec" for `codex exec`, and "Codex Desktop" or
//     "codex_work_desktop" from the Codex app (both seen, 2026-12-05).
//
// Only the head of a transcript is read, once per file, and only that field.

const (
	originClaudeDesktop = "claude-desktop"
	originCodexDesktop  = "codex-desktop"
	// headLines and headBytes bound what is read of one transcript: Codex's
	// first line carries its whole system prompt, tens of kilobytes.
	headLines = 40
	headBytes = 4 << 20
)

// OriginCache remembers each transcript's marker for the daemon's life.
type OriginCache struct {
	mu sync.Mutex
	m  map[string]string
}

// NewOriginCache makes an empty cache.
func NewOriginCache() *OriginCache { return &OriginCache{m: map[string]string{}} }

func (c *OriginCache) get(path string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[path]
	return v, ok
}

// read reads a transcript's head and keeps what it said. A file that cannot
// be opened is not kept, so it is tried again on a later scan.
func (c *OriginCache) read(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	origin := transcriptOrigin(io.LimitReader(f, headBytes))
	c.mu.Lock()
	c.m[path] = origin
	c.mu.Unlock()
	return origin
}

// transcriptOrigin is the app a transcript's head names, or "".
func transcriptOrigin(r io.Reader) string {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), headBytes)
	for n := 0; n < headLines && sc.Scan(); n++ {
		var line struct {
			Entrypoint string `json:"entrypoint"`
			Type       string `json:"type"`
			Payload    struct {
				Originator string `json:"originator"`
			} `json:"payload"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		if line.Entrypoint != "" {
			if line.Entrypoint == "claude-desktop" {
				return originClaudeDesktop
			}
			return "claude:" + line.Entrypoint
		}
		if line.Type == "session_meta" {
			if isCodexDesktop(line.Payload.Originator) {
				return originCodexDesktop
			}
			return "codex:" + line.Payload.Originator
		}
	}
	return ""
}

func isCodexDesktop(originator string) bool {
	return strings.Contains(strings.ToLower(originator), "desktop")
}

// openReadOnly opens another tool's SQLite file read-only, and never makes a
// file beside it. While that tool has it open in WAL mode its newest rows, or
// all of a young database, are only in the -wal file; with the -shm file there
// too, SQLite reads both without creating anything. Otherwise it is opened
// immutable, which skips a -wal and writes not even a -shm.
func openReadOnly(path string) (*sql.DB, error) {
	query := "mode=ro&immutable=1"
	if fi, err := os.Stat(path + "-wal"); err == nil && fi.Size() > 0 && exists(path+"-shm") {
		query = "mode=ro&_pragma=busy_timeout(2000)"
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: query}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path // C:/… on Windows
	}
	return sql.Open("sqlite", u.String())
}

// newest is the last of the files matching pattern, by name: the newest
// schema of a store whose file name carries its version.
func newest(pattern string) string {
	paths, _ := filepath.Glob(pattern)
	if len(paths) == 0 {
		return ""
	}
	sort.Strings(paths)
	return paths[len(paths)-1]
}

func queryCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}
