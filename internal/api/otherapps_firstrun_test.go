package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// The first run that matters most: a new user's Codex threads (CLI and app)
// were all written before Caprock existed. Imported from their files only,
// whether each can be continued is decided by the process table, never by
// how long it has been quiet: with no Codex process, every one is offered
// Continue (this morning's, which the 24-hour backstop has not ended, and
// one written two minutes ago); a process on one refuses it with the reason;
// no table refuses what has not ended.
func TestFirstRunImportedCodexSessionsCanBeContinued(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	sessions := filepath.Join(home, ".codex", "sessions")
	project := filepath.Join(home, "dev", "kestrel")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rollout := func(id, originator string, ago time.Duration) {
		at := now.Add(-ago)
		ts := func(d time.Duration) string { return at.Add(-d).UTC().Format("2006-01-02T15:04:05.000Z") }
		lines := []map[string]any{
			{"timestamp": ts(5 * time.Minute), "type": "session_meta", "payload": map[string]any{"id": id, "timestamp": ts(5 * time.Minute), "cwd": project, "cli_version": "0.150.0", "originator": originator, "model_provider": "openai"}},
			{"timestamp": ts(5 * time.Minute), "type": "turn_context", "payload": map[string]any{"turn_id": "t1", "cwd": project, "model": "gpt-5-codex"}},
			{"timestamp": ts(4 * time.Minute), "type": "event_msg", "payload": map[string]any{"type": "user_message", "message": "speed up the import"}},
			{"timestamp": ts(time.Minute), "type": "event_msg", "payload": map[string]any{"type": "agent_message", "message": "Done."}},
			{"timestamp": ts(0), "type": "event_msg", "payload": map[string]any{"type": "task_complete", "turn_id": "t1"}},
		}
		var b strings.Builder
		for _, l := range lines {
			j, _ := json.Marshal(l)
			b.Write(j)
			b.WriteByte('\n')
		}
		dir := filepath.Join(sessions, at.Format("2006/01/02"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "rollout-"+id+".jsonl")
		if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	rollout("cx-morning", "codex-tui", 5*time.Hour)        // CLI, this morning
	rollout("cx-app", "Codex Desktop", 3*time.Hour)        // the Codex app, today
	rollout("cx-old", "codex-tui", 3*24*time.Hour)         // CLI, days ago
	rollout("cx-just-now", "Codex Desktop", 2*time.Minute) // still being written

	st, err := store.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tb, _ := cost.Embedded()
	rec := rollup.New(st, tb, nil, nil)
	// The daemon's own path: import the files, then its start-up sweep with
	// its defaults (idle after 15 minutes, ended after 24 hours of silence).
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	in := codex.NewIngester([]string{sessions}, rec, lg, time.Hour)
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { _ = in.Run(runCtx); close(done) }()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var n int
		_ = st.DB().QueryRow(`SELECT COUNT(*) FROM sessions WHERE agent='codex'`).Scan(&n)
		if n == 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("imported %d of 4 Codex sessions", n)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	<-done
	if err := rec.MarkIdle(ctx, 15*time.Minute, 24*time.Hour); err != nil {
		t.Fatal(err)
	}

	// The card's answer with a given process table (nil: none readable).
	card := func(procs *otherapps.Procs) map[string]*ResumeInfo {
		t.Helper()
		s := New(Deps{Store: st, Version: "t", Token: "tok", Now: time.Now, Agents: &fakeAgents{avail: true},
			AgentProcs: func(context.Context) *otherapps.Procs { return procs }})
		s.d.OtherApps = func(context.Context) (otherapps.Report, error) {
			var recent []otherapps.Session
			for _, id := range []string{"cx-morning", "cx-app", "cx-old", "cx-just-now"} {
				recent = append(recent, otherapps.Session{SessionID: id, Agent: "codex", Source: otherapps.Codex, SourceName: "Codex"})
			}
			return otherapps.Report{Sessions: 4, Recent: recent}, nil
		}
		req := httptest.NewRequest("GET", "/v1/other-apps", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
		}
		var v OtherAppsView
		if err := json.Unmarshal(rr.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		by := map[string]*ResumeInfo{}
		for _, r := range v.Recent {
			by[r.SessionID] = r.Resume
		}
		return by
	}
	ok := func(by map[string]*ResumeInfo, ids ...string) {
		t.Helper()
		for _, id := range ids {
			if r := by[id]; r == nil || !r.OK || !strings.Contains(r.Command, "codex resume "+id) {
				t.Fatalf("%s should be continued: %+v", id, r)
			}
		}
	}
	refused := func(by map[string]*ResumeInfo, prefix string, ids ...string) {
		t.Helper()
		for _, id := range ids {
			if r := by[id]; r == nil || r.OK || !strings.HasPrefix(r.Reason, prefix) {
				t.Fatalf("%s should be refused with %q: %+v", id, prefix, r)
			}
		}
	}

	// No process of Codex's anywhere: every one is continued at once, the
	// one written two minutes ago too.
	ok(card(otherapps.NewProcs(nil)), "cx-morning", "cx-app", "cx-old", "cx-just-now")

	// A terminal still runs `codex resume cx-morning` (from another folder):
	// that one is refused with the reason; the rest are continued.
	terminal := otherapps.NewProcs([]otherapps.Process{{PID: 101, Agent: "codex", Argv: []string{"codex", "resume", "cx-morning"}, Cwd: t.TempDir()}})
	by := card(terminal)
	refused(by, "Still running in Codex.", "cx-morning")
	ok(by, "cx-app", "cx-old", "cx-just-now")

	// A codex process open in the sessions' folder: it might hold any of
	// them, so all are refused, the ended one included.
	refused(card(otherapps.NewProcs([]otherapps.Process{{PID: 102, Agent: "codex", Argv: []string{"codex"}, Cwd: project}})),
		"A Codex process is open in its folder", "cx-morning", "cx-app", "cx-old", "cx-just-now")

	// The Codex app's `codex app-server` names no thread: the ones not ended
	// are refused (it may hold any of them); the one ended days ago is not.
	by = card(otherapps.NewProcs([]otherapps.Process{{PID: 103, Agent: "codex", Argv: []string{"/Applications/Codex.app/Contents/Resources/codex", "app-server"}, Cwd: "/"}}))
	refused(by, "`codex app-server` is running", "cx-morning", "cx-app", "cx-just-now")
	ok(by, "cx-old")

	// No process table at all: never guessed "not running".
	by = card(nil)
	refused(by, "Caprock cannot read the running processes here", "cx-morning", "cx-app", "cx-just-now")
	ok(by, "cx-old")
}
