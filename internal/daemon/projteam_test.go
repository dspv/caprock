package daemon

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/store"
)

// A session starting in a project with a team is given its roster, with the
// team's live sessions; a project without one, or a folder in none, gives
// nothing.
func TestProjectTeamRoster(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := store.Open(ctx, ":memory:", log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := projects.New(st, bus.New(), log)
	cctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	if err := svc.Start(cctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	dir := t.TempDir()
	v, _, err := svc.Add(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	d := &Daemon{store: st, projs: svc}
	if r := d.projectTeamRoster(dir, "claude"); r != "" {
		t.Fatalf("no team, roster %q", r)
	}
	if err := store.SetProjectTeam(ctx, st.DB(), v.ID, []store.TeamMember{{Agent: "codex", Role: "content"}, {Agent: "claude", Role: "deploy", Lead: true}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddTeamSession(ctx, st.DB(), store.TeamSession{SessionID: "mate-1", ProjectID: v.ID, Agent: "codex", Kind: store.TeamTeammate, StartedAt: 1}); err != nil {
		t.Fatal(err)
	}
	r := d.projectTeamRoster(filepath.Join(dir, "sub"), "claude")
	for _, want := range []string{"- Claude Code (lead, you): deploy", "your part is deploy", "Codex (session mate-1)"} {
		if !strings.Contains(r, want) {
			t.Errorf("roster lacks %q:\n%s", want, r)
		}
	}
	if r := d.projectTeamRoster(t.TempDir(), "claude"); r != "" {
		t.Errorf("a folder in no project: %q", r)
	}
	if r := (&Daemon{store: st}).projectTeamRoster(dir, "claude"); r != "" {
		t.Errorf("no projects list: %q", r)
	}
}
