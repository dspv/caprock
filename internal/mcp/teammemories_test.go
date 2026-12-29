package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

func teamTools(t *testing.T, cwd string, st *team.State) *tools {
	t.Helper()
	dir := t.TempDir()
	if st != nil {
		if err := team.Save(dir, *st); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(team.Memories{Version: "v", Memories: []teamapi.Memory{
			{ID: "new", Kind: "decision", Title: "Validation errors are 422", Text: "All of the text.", Repos: []string{"https://github.com/ex/svc"}, UpdatedAt: 3},
			{ID: "old", Kind: "decision", Title: "Validation errors are 400", Repos: []string{"https://github.com/ex/svc"}, SupersededBy: "new", UpdatedAt: 2},
			{ID: "wide", Kind: "convention", Title: "Squash every merge", UpdatedAt: 1},
			{ID: "fact", Kind: "finding", Title: "The queue drops at 10 MB", UpdatedAt: 1},
		}})
		if err := os.WriteFile(filepath.Join(dir, team.MemoriesFile), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return &tools{cwd: cwd, dataDir: func() (string, error) { return dir, nil }}
}

func titles(a teamAnswer) string {
	var out []string
	for _, m := range a.Memories {
		out = append(out, m.Title)
	}
	return strings.Join(out, "|")
}

func TestAgentsFindTeamMemories(t *testing.T) {
	joined := team.State{Server: "https://t.example", MachineID: "m", Team: "Platform", Receive: true}
	tl := teamTools(t, "/w/svc", &joined)
	a := tl.teamFound("validation", "")
	if titles(a) != "Validation errors are 422|Validation errors are 400" || a.Memories[1].SupersededBy != "Validation errors are 422" || a.Memories[0].Text != "All of the text." {
		t.Errorf("found = %+v", a)
	}
	if got := titles(tl.teamFound("validation", "web")); got != "" {
		t.Errorf("another project's memories: %s", got)
	}
	if got := titles(tl.teamDecisions(context.Background(), "SVC", true)); got != "Validation errors are 422|Squash every merge" {
		t.Errorf("decisions = %s", got)
	}
	res := map[string]any{}
	noteTeam(res, a)
	if b, _ := json.Marshal(res); !strings.Contains(string(b), `"layer":"team"`) || !strings.Contains(string(b), `"team":"Platform"`) {
		t.Errorf("answer = %s", b)
	}

	off, excluded := joined, joined
	off.Receive = false
	excluded.Exclude = []string{"/w/svc"}
	for name, st := range map[string]*team.State{"in no team": nil, "Receive off": &off, "an excluded folder": &excluded} {
		x := teamTools(t, "/w/svc", st)
		a, b := x.teamFound("validation", ""), x.teamDecisions(context.Background(), "svc", true)
		res := map[string]any{}
		noteTeam(res, a)
		if len(a.Memories)+len(b.Memories)+len(res) != 0 {
			t.Errorf("%s: %+v %+v", name, a, b)
		}
	}
}

func TestAnUnsettledTeamConflictReachesTheAgentWithBothSides(t *testing.T) {
	a := teamOut(team.State{Team: "Platform"}, []teamapi.Memory{
		{ID: "a", Title: "Errors are 422", Conflicts: []teamapi.Conflict{{Memory: "b", Reason: "422 against 400"}, {Memory: "deleted", Reason: "x"}}},
		{ID: "b", Title: "Errors are 400", Text: "Every error."},
	}, []teamapi.Memory{{ID: "a", Title: "Errors are 422", Conflicts: []teamapi.Conflict{{Memory: "b", Reason: "422 against 400"}, {Memory: "deleted", Reason: "x"}}}})
	res := map[string]any{}
	noteTeam(res, a)
	b, _ := json.Marshal(res)
	if !strings.Contains(string(b), `"conflicts":[{"title":"Errors are 400","text":"Every error.","reason":"422 against 400"}]`) || !strings.Contains(string(b), "Ask the user") {
		t.Errorf("answer = %s", b)
	}
	res = map[string]any{}
	noteTeam(res, teamAnswer{Team: "Platform", Memories: []teamMemory{{Title: "x"}}})
	if b, _ := json.Marshal(res); strings.Contains(string(b), "note") {
		t.Errorf("a settled answer warns: %s", b)
	}
}

// A search only the team's memories answer is not "not found".
func TestTheHintPointsToTheTeamsAnswer(t *testing.T) {
	weak := []termHits{{Term: "refund"}}
	for _, c := range []struct {
		own, shared int
		terms       []termHits
		starts      string
		notFound    bool
	}{
		{0, 0, weak, "No memory matched.", false},
		{0, 1, weak, "The team has an answer: read team_memories first.", false},
		{0, 1, nil, "The team has an answer: read team_memories first.", false},
		{2, 1, weak, "The team has memories on this too: read team_memories. In memories: 'refund' has no exact match", true},
		{2, 0, weak, "'refund' has no exact match", true},
	} {
		h := searchHint(c.own, c.shared, c.terms)
		if !strings.HasPrefix(h, c.starts) || strings.Contains(h, "Treat as not found") != c.notFound {
			t.Errorf("%d own, %d of the team: %q", c.own, c.shared, h)
		}
	}
	if h := searchHint(2, 1, nil); h != "" {
		t.Errorf("exact hits need no hint: %q", h)
	}
}
