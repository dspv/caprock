package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/store"
)

// A run a script started is told apart from a person's session (owner,
// 2026-12-12): a `codex exec` run the Codex importer reported, a `claude -p`
// run by its transcript's entrypoint. A Codex TUI session, an interactive
// Claude Code one, one Caprock started and one already ended are not.
func TestScriptRunsAreToldApart(t *testing.T) {
	d := handoffDaemon(t, time.Now())
	fixture := func(name string) string {
		p, err := filepath.Abs(filepath.Join("..", "..", "testdata", "transcripts", name))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	d.observeExec(context.Background(), codex.ExecRun{SessionID: "exec-run", StartedAt: time.Now()})
	for _, c := range []struct {
		name string
		s    store.Session
		want bool
	}{
		{"codex exec", store.Session{SessionID: "exec-run", Agent: "codex", Status: store.StatusActive}, true},
		{"codex tui", store.Session{SessionID: "tui", Agent: "codex", Status: store.StatusActive}, false},
		{"claude -p", store.Session{SessionID: "print", Status: store.StatusActive, TranscriptPath: fixture("print_mode.jsonl")}, true},
		{"claude", store.Session{SessionID: "interactive", Agent: "claude", Status: store.StatusIdle, TranscriptPath: fixture("normal.jsonl")}, false},
		{"started by Caprock", store.Session{SessionID: "exec-run", Agent: "codex", Status: store.StatusActive, Owned: true}, false},
		{"ended", store.Session{SessionID: "exec-run", Agent: "codex", Status: store.StatusEnded}, false},
	} {
		if got := d.scriptRun(c.s); got != c.want {
			t.Errorf("%s: scriptRun = %v, want %v", c.name, got, c.want)
		}
	}
}
