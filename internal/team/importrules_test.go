package team

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

func TestAnInstructionsFileSplitsIntoRules(t *testing.T) {
	long := strings.Repeat("Every word of this section counts toward its length. ", 14)
	in := "---\nalwaysApply: true\n---\nWrite plain English.\n<!-- a note to people -->\n\n# Tests\n\n@docs/testing.md\nRun `make test`.\n\n```sh\n# not a heading\nmake test\n```\n\n## Empty\n\n## **Style**\n" +
		long + "\n\n- **Errors.** Wrap them.\n  With context.\n- Name things plainly.\n"
	got := splitRules(in)
	type rule struct{ title, text string }
	want := []rule{
		{"", "Write plain English."},
		{"Tests", "Run `make test`.\n\n```sh\n# not a heading\nmake test\n```"},
		{"Style", strings.TrimSpace(long)},
		{"Errors", "**Errors.** Wrap them.\nWith context."},
		{"Style", "Name things plainly."},
	}
	if len(got) != len(want) {
		t.Fatalf("%d rules: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Title != w.title || got[i].Text != w.text {
			t.Errorf("rule %d = %q / %q, want %q / %q", i, got[i].Title, got[i].Text, w.title, w.text)
		}
	}
}

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportedRulesAreProposedAndOnlyThePickedOnes(t *testing.T) {
	ctx := context.Background()
	m := &memServer{features: []string{teamapi.FeatureProposals}}
	c := memCtl(t, m, nil)
	root := t.TempDir()
	c.Git = fakeGit{root: {"https://github.com/ex/svc", "me@ex.com"}}
	put(t, root, "AGENTS.md", "# Tests\nRun make test.\n# Old\nA rule the team has.\n# Key\npassword: hunter2hunter2 and AKIAIOSFODNN7EXAMPLE\n")
	put(t, root, "CLAUDE.md", "# The same in other words\nRun   make test.\n# Commits\nNever push to main.\n")
	put(t, root, ".cursor/rules/a.mdc", "---\nalwaysApply: true\n---\nUse tabs.\n")
	b, _ := json.Marshal(Rules{Version: "v", Rules: []teamapi.Rule{{ID: "r", Text: "A rule the team has."}}})
	if err := os.WriteFile(filepath.Join(c.DataDir, RulesFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := c.RuleDrafts(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var line []string
	ids := map[string]string{}
	for _, r := range d.Drafts {
		line = append(line, r.File+":"+r.Title+":"+r.Skip)
		ids[r.Title] = r.ID
	}
	want := "AGENTS.md:Tests:|AGENTS.md:Old:" + DraftIsRule + "|AGENTS.md:Key:" + DraftSecret + "|CLAUDE.md:Commits:|.cursor/rules/a.mdc::"
	if got := strings.Join(line, "|"); got != want {
		t.Fatalf("drafts\n%s\nwant\n%s", got, want)
	}
	if len(m.proposals) != 0 {
		t.Fatal("looking sent something")
	}
	for _, bad := range [][]string{{ids["Old"]}, {ids["Key"]}, {ids["Tests"], "feedbeef"}} {
		if _, err := c.ProposeRules(ctx, root, bad, false); err == nil || len(m.proposals) != 0 {
			t.Errorf("%v went: %v %v", bad, err, m.proposals)
		}
	}
	if n, err := c.ProposeRules(ctx, root, []string{ids["Commits"]}, false); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	var p teamapi.Proposal
	if err := json.Unmarshal([]byte(m.proposals[0]), &p); err != nil || len(m.proposals) != 1 {
		t.Fatal(err, m.proposals)
	}
	p.ID = ""
	if got, _ := json.Marshal(p); string(got) != `{"id":"","kind":"rule","title":"Commits","text":"Never push to main.","repo":"https://github.com/ex/svc"}` {
		t.Errorf("sent %s", got)
	}
	d, _ = c.RuleDrafts(ctx, root)
	for _, r := range d.Drafts {
		if r.Title == "Commits" && r.Skip != DraftProposed {
			t.Errorf("offered again: %+v", r)
		}
	}
}

func TestNothingIsImportedFromAFolderKeptFromTheTeam(t *testing.T) {
	root := t.TempDir()
	put(t, root, "CLAUDE.md", "# A\nText.\n")
	c := memCtl(t, &memServer{}, func(s *State) { s.Exclude = []string{root} })
	if _, err := c.RuleDrafts(context.Background(), root); err == nil {
		t.Error("an excluded folder's rules were offered")
	}
	if _, err := c.RuleDrafts(context.Background(), ""); err == nil {
		t.Error("no repository, and yet drafts")
	}
}

func TestALinkOutOfTheRepositoryIsNotRead(t *testing.T) {
	out, root := t.TempDir(), t.TempDir()
	put(t, out, "private.md", "# Private\nMine alone.\n")
	if err := os.Symlink(filepath.Join(out, "private.md"), filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	c := memCtl(t, &memServer{}, nil)
	d, err := c.RuleDrafts(context.Background(), root)
	if err != nil || len(d.Drafts) != 0 {
		t.Errorf("%v %+v", err, d.Drafts)
	}
}

func TestASessionsRulesAreToldAsTheyStandNow(t *testing.T) {
	c := memCtl(t, &memServer{}, nil)
	save := func(rs ...teamapi.Rule) {
		if err := saveRules(c.DataDir, Rules{Version: "v", Rules: rs}); err != nil {
			t.Fatal(err)
		}
	}
	save(teamapi.Rule{ID: "a", Title: "Tests", Text: "Run them.", Revision: 1}, teamapi.Rule{ID: "b", Text: "Never push.\nReally.", Revision: 1},
		teamapi.Rule{ID: "c", Title: "Gone", Text: "x", Revision: 1}, teamapi.Rule{ID: "d", Text: strings.Repeat("y", RulesMaxRunes)})
	if ForSession(context.Background(), c.DataDir, "s1", "/w/svc", "", nil) == "" {
		t.Fatal("no rules given")
	}
	save(teamapi.Rule{ID: "a", Title: "Tests", Text: "Run them.", Revision: 1}, teamapi.Rule{ID: "b", Text: "Never push.", Revision: 2})
	v, err := ViewGiven(c.DataDir, "s1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v.Rules)
	if string(b) != `[{"title":"Tests","text":"Run them.","state":"same"},{"title":"Never push.","state":"changed"},{"title":"Gone","state":"gone"}]` || v.Left != 1 || v.Team != "Platform" {
		t.Errorf("given = %s left %d", b, v.Left)
	}
	if v, err := ViewGiven(c.DataDir, "other"); err != nil || v.Rules == nil || len(v.Rules) != 0 {
		t.Errorf("a session given none: %+v %v", v, err)
	}
}

func TestAProposalSaysWhichTeamMemoryItContradicts(t *testing.T) {
	ctx := context.Background()
	m := &memServer{features: []string{teamapi.FeatureProposals}, memories: teamapi.MemoriesResponse{Version: "v", Memories: []teamapi.Memory{
		{ID: "e", Kind: "decision", Title: "Errors are 400", Text: "Every error.", Revision: 1},
		{ID: "z", Kind: "decision", Title: "Deploy on Tuesday", Revision: 1},
	}}}
	c := memCtl(t, m, nil)
	round(t, c)
	id := addMemory(t, c.Store, store.BrainNode{Kind: store.BrainDecision, Title: "Validation errors are 422", Summary: "They say what failed."})
	var asked []teamapi.Memory
	c.Compare = func(_ context.Context, _ int64, _ teamapi.Memory, theirs []teamapi.Memory) ([]CompareHit, string) {
		asked = theirs
		return []CompareHit{{At: 0, Class: Contradicts, Reason: "422 against 400"}, {At: 7, Class: Same}}, ""
	}
	in := Proposing{Memory: id, Kind: "decision", Title: "Validation errors are 422", Text: "They say what failed.", Everywhere: true}
	r, err := c.Rivals(ctx, in)
	if err != nil || len(r.Found) != 1 || r.Found[0].Memory != "e" || r.Found[0].Text != "Every error." || len(asked) != 1 {
		t.Fatalf("%v %+v asked %+v", err, r, asked)
	}
	if len(m.proposals) != 0 {
		t.Fatal("comparing sent something")
	}
	in.Conflicts = []teamapi.Conflict{{Memory: "e", Reason: "422 against 400"}}
	if _, err := c.Propose(ctx, in); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.proposals[0], `"conflicts":[{"memory":"e","reason":"422 against 400"}]`) {
		t.Errorf("sent %s", m.proposals[0])
	}
}
