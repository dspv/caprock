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
// were all written before Caprock existed and nobody runs any of them now.
// Imported from their files only, with no process behind them, each must be
// offered Continue on the card — including this morning's, which the 24-hour
// backstop has not ended yet. One written two minutes ago is taken to be live
// and says why it waits.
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

	s := New(Deps{Store: st, Version: "t", Token: "tok", Now: time.Now, Agents: &fakeAgents{avail: true}})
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
	for _, id := range []string{"cx-morning", "cx-app", "cx-old"} {
		if r := by[id]; r == nil || !r.OK || !strings.Contains(r.Command, "codex resume "+id) {
			t.Fatalf("%s, imported, nobody running it: %+v", id, r)
		}
	}
	if r := by["cx-just-now"]; r == nil || r.OK || !strings.HasPrefix(r.Reason, "Not ended in Codex yet.") {
		t.Fatalf("written two minutes ago: %+v", r)
	}
}
