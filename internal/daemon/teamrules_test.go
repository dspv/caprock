package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// Team rules reach a new session with Memory off, and only in a team.
func TestTeamRulesReachTheSessionStart(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	d.opt.DataDir = t.TempDir()
	off := false
	d.opt.Config.Memory = &off
	cwd := t.TempDir()
	p := hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: cwd, SessionID: "s1"}

	if reply := d.handoff(context.Background(), p); len(reply) != 0 {
		t.Fatalf("a solo install with Memory off spoke: %s", reply)
	}

	d.team = &team.Controller{DataDir: d.opt.DataDir}
	if err := team.Save(d.opt.DataDir, team.State{Server: "https://t.example", MachineID: "m", Team: "Platform", Receive: true}); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(team.Rules{Version: "v", Rules: []teamapi.Rule{{ID: "r1", Text: "Never push to main.", Revision: 2}}})
	if err := os.WriteFile(filepath.Join(d.opt.DataDir, team.RulesFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	got := contextOf(t, d.handoff(context.Background(), p))
	if !strings.HasPrefix(got, "Team rules from Platform") || !strings.Contains(got, "Never push to main.") {
		t.Fatalf("context = %q", got)
	}
	if g, ok := team.GivenTo(d.opt.DataDir, "s1"); !ok || g.Rules[0] != "r1@2" {
		t.Errorf("not recorded: %+v", g)
	}
	p.Source = "resume"
	if reply := d.handoff(context.Background(), p); len(reply) != 0 {
		t.Error("a resumed session was given the rules again")
	}
	if got := d.startContext(context.Background(), "s2", cwd); !strings.Contains(got, "Never push to main.") {
		t.Errorf("Gemini/Cursor start context = %q", got)
	}
}
