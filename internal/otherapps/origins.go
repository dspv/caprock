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

// codexThreadsGone counts the threads in Codex's own list whose transcript
// file no longer exists and that Caprock does not hold: their history lives
// only in Codex's database now (seen 2026-12-05: 729 of 1,310 threads,
// every one older than a week). desktop is how many of them the Codex app
// started. The database is opened read-only and immutable, which also makes
// SQLite skip its -wal file: the newest few rows may be missed, and nothing
// is ever written beside Codex's files.
func codexThreadsGone(env Env, have map[string]int) (gone, desktop int, problem string) {
	paths, _ := filepath.Glob(filepath.Join(env.Home, ".codex", "state_*.sqlite"))
	if len(paths) == 0 {
		return 0, 0, ""
	}
	sort.Strings(paths)
	path := paths[len(paths)-1] // the newest schema
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=ro&immutable=1"}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path // C:/… on Windows
	}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return 0, 0, "Codex's thread list: could not be opened"
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT id, rollout_path, COALESCE(originator, '') FROM threads WHERE archived = 0`)
	if err != nil {
		// Older schemas have no originator column.
		rows, err = db.QueryContext(ctx, `SELECT id, rollout_path, '' FROM threads`)
	}
	if err != nil {
		return 0, 0, "Codex's thread list: not in a format Caprock knows"
	}
	defer rows.Close()
	for rows.Next() {
		var id, rollout, originator string
		if rows.Scan(&id, &rollout, &originator) != nil {
			continue
		}
		if _, ok := have[id]; ok || rollout == "" || exists(rollout) {
			continue
		}
		gone++
		if isCodexDesktop(originator) {
			desktop++
		}
	}
	if rows.Err() != nil {
		problem = "Codex's thread list: stopped part way"
	}
	return gone, desktop, problem
}
