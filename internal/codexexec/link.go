// Package codexexec links `codex exec` runs to the Claude Code session that
// started them and groups them into batches (ADR-121): a Claude Code
// session, or one of its subagents, driving many Codex workers through a
// script is drawn as one branch of its subagent tree.
//
// It only reads the process table (procstat): nothing here signals or opens
// another process (rule 7). Where the table cannot be read, or the run's
// process is already gone, the link falls back to the parent's own hooks.
package codexexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/procstat"
	"github.com/dspv/caprock/internal/store"
)

// startSlack is how far apart a run's session_meta timestamp and its
// process's start may be and still be the same run: Codex writes the file a
// moment after it starts, and the table's start is a second's resolution on
// some systems.
const startSlack = 10 * time.Second

// retryEvery is how often a run that could not be linked is tried again as
// its file grows: the parent's hook may not have arrived yet.
const retryEvery = 30 * time.Second

// maxHops bounds the walk up a process's parents.
const maxHops = 64

// maxTried is how many unlinked runs are remembered before the old are let go.
const maxTried = 512

// Linker links runs as the Codex importer reads them (codex.Ingester.OnExec).
type Linker struct {
	db  store.Querier
	log *slog.Logger
	// Procs reads the process table; procstat.Read, replaced in tests.
	Procs func(ctx context.Context) (*procstat.Table, error)
	// Now is the clock, replaced in tests.
	Now func() time.Time

	mu sync.Mutex
	// tried is when an unlinked run was last tried, by session id.
	tried map[string]time.Time
}

// New builds a linker over the store.
func New(db store.Querier, log *slog.Logger) *Linker {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Linker{db: db, log: log, Procs: procstat.Read, Now: time.Now, tried: map[string]time.Time{}}
}

// PromptHash is the first 16 hex digits of the SHA-256 of a run's prompt,
// "" for none: what tells a retry (codex_exec_runs.prompt_hash).
func PromptHash(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:8])
}

// Observe records what a run's file says: for a run already linked, its
// newest record and how it ended; for one not yet, it tries to link it.
// Best effort: a failure costs the link, never the import.
func (l *Linker) Observe(ctx context.Context, run codex.ExecRun) {
	if run.SessionID == "" || run.StartedAt.IsZero() {
		return
	}
	hash := PromptHash(run.Prompt)
	ended := int64(0)
	if run.End.Outcome != "" && !run.End.At.IsZero() {
		ended = run.End.At.UnixMilli()
	}
	last := run.LastAt.UnixMilli()
	if run.LastAt.IsZero() {
		last = run.StartedAt.UnixMilli()
	}
	found, err := store.UpdateCodexRun(ctx, l.db, run.SessionID, last, ended, run.End.Outcome, hash)
	if err != nil {
		l.log.Debug("codex exec run update", "component", "codex", "session_id", run.SessionID, "err", err)
		return
	}
	if found {
		return
	}
	now := l.Now()
	l.mu.Lock()
	if at, ok := l.tried[run.SessionID]; ok && now.Sub(at) < retryEvery {
		l.mu.Unlock()
		return
	}
	l.tried[run.SessionID] = now
	if len(l.tried) > maxTried {
		// Runs nothing links pile up over a long uptime: forget the old.
		for id, at := range l.tried {
			if now.Sub(at) > 10*retryEvery {
				delete(l.tried, id)
			}
		}
	}
	l.mu.Unlock()

	link, ok := l.find(ctx, run)
	if !ok {
		return
	}
	link.SessionID = run.SessionID
	link.Cwd = run.Cwd
	link.PromptHash = hash
	link.StartedAt = run.StartedAt.UnixMilli()
	link.LastAt = last
	link.EndedAt = ended
	link.Outcome = run.End.Outcome
	if err := store.LinkCodexRun(ctx, l.db, link, now.UnixMilli()); err != nil {
		l.log.Debug("codex exec run link", "component", "codex", "session_id", run.SessionID, "err", err)
		return
	}
	l.mu.Lock()
	delete(l.tried, run.SessionID)
	l.mu.Unlock()
	l.log.Debug("codex exec run linked", "component", "codex", "session_id", run.SessionID,
		"parent", link.Parent, "agent", link.ParentAgent, "by", link.LinkedBy)
}

// find is the parent of a run: by its process first, else by the parent's
// running Bash command. The subagent is the one whose Bash command was
// running when the run started, whichever way the parent was found.
func (l *Linker) find(ctx context.Context, run codex.ExecRun) (store.CodexRun, bool) {
	at := run.StartedAt.UnixMilli()
	link, ok := l.byProcess(ctx, run)
	if !ok {
		link, ok = l.byBash(ctx, run)
	}
	if !ok {
		return store.CodexRun{}, false
	}
	if rb, found, err := store.RunningBashAt(ctx, l.db, link.Parent, at); err == nil && found {
		link.ParentAgent = rb.AgentID
	}
	return link, true
}

// byProcess finds the run's process — a process named like codex that
// started within startSlack of the run — and walks up its parents to a
// Claude Code session's recorded pid. Among several such processes (workers
// started in the same second), a parent whose directory holds the run's
// wins. Nothing when the run has already ended (its process is gone) or the
// table cannot be read.
func (l *Linker) byProcess(ctx context.Context, run codex.ExecRun) (store.CodexRun, bool) {
	if run.End.Outcome != "" || l.Procs == nil {
		return store.CodexRun{}, false
	}
	t, err := l.Procs(ctx)
	if err != nil || t == nil {
		return store.CodexRun{}, false
	}
	at := run.StartedAt.UnixMilli()
	type cand struct {
		p    procstat.Proc
		diff int64
	}
	var cands []cand
	for _, p := range t.Procs {
		if p.StartMs <= 0 || !strings.Contains(strings.ToLower(p.Name), "codex") {
			continue
		}
		d := p.StartMs - at
		if d < 0 {
			d = -d
		}
		if d <= startSlack.Milliseconds() {
			cands = append(cands, cand{p, d})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].diff != cands[j].diff {
			return cands[i].diff < cands[j].diff
		}
		return cands[i].p.PID < cands[j].p.PID
	})
	var first *store.CodexRun
	for _, c := range cands {
		parent := l.ancestorSession(ctx, t, c.p.PID, at)
		if parent == "" {
			continue
		}
		r := store.CodexRun{Parent: parent, LinkedBy: store.CodexLinkedByProcess, PID: c.p.PID, PIDStart: c.p.StartMs}
		if l.covers(ctx, parent, run.Cwd) {
			return r, true
		}
		if first == nil {
			first = &r
		}
	}
	if first != nil {
		return *first, true
	}
	return store.CodexRun{}, false
}

// ancestorSession walks up from pid to the nearest process that is a live
// Claude Code session's recorded pid.
func (l *Linker) ancestorSession(ctx context.Context, t *procstat.Table, pid int32, at int64) string {
	seen := map[int32]bool{pid: true}
	cur := t.Procs[pid].PPID
	for hop := 0; hop < maxHops && cur > 1 && !seen[cur]; hop++ {
		seen[cur] = true
		id, err := store.ClaudeSessionAtPID(ctx, l.db, cur, at+startSlack.Milliseconds())
		if err != nil {
			return ""
		}
		if id != "" {
			return id
		}
		p, ok := t.Procs[cur]
		if !ok {
			return ""
		}
		cur = p.PPID
	}
	return ""
}

// covers reports whether the session's directory is the run's or holds it.
func (l *Linker) covers(ctx context.Context, sessionID, dir string) bool {
	s, err := store.GetSession(ctx, l.db, sessionID)
	if err != nil {
		return false
	}
	return Covers(s.Cwd, dir)
}

// byBash finds, among the Claude Code sessions around when the run started
// whose directory is the run's or holds it, the one with the newest Bash
// command running at that moment.
func (l *Linker) byBash(ctx context.Context, run codex.ExecRun) (store.CodexRun, bool) {
	if run.Cwd == "" {
		return store.CodexRun{}, false
	}
	at := run.StartedAt.UnixMilli()
	sessions, err := store.ClaudeSessionsAround(ctx, l.db, at)
	if err != nil {
		return store.CodexRun{}, false
	}
	var best store.CodexRun
	var bestAt int64 = -1
	for _, s := range sessions {
		if !Covers(s.Cwd, run.Cwd) {
			continue
		}
		rb, ok, err := store.RunningBashAt(ctx, l.db, s.SessionID, at)
		if err != nil || !ok {
			continue
		}
		if rb.At > bestAt {
			bestAt = rb.At
			best = store.CodexRun{Parent: s.SessionID, LinkedBy: store.CodexLinkedByBash}
		}
	}
	return best, bestAt >= 0
}

// Covers reports whether dir is parent or a directory under it, as written
// or once symbolic links are resolved: macOS's /var is /private/var, and one
// agent may record a directory the one way and another the other. Case is
// folded on Windows, where paths are not case-sensitive.
func Covers(parent, dir string) bool {
	if covers(parent, dir) {
		return true
	}
	p, err1 := filepath.EvalSymlinks(parent)
	d, err2 := filepath.EvalSymlinks(dir)
	return err1 == nil && err2 == nil && covers(p, d)
}

func covers(parent, dir string) bool {
	if parent == "" || dir == "" {
		return false
	}
	p, d := filepath.Clean(parent), filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		p, d = strings.ToLower(p), strings.ToLower(d)
	}
	if p == d {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(p, sep) {
		p += sep
	}
	return strings.HasPrefix(d, p)
}
