package projteam

import (
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

func team() []store.TeamMember {
	return []store.TeamMember{
		{Agent: "codex", Role: "data scraping, content"},
		{Agent: "claude", Role: "landing pages and deploy", Lead: true},
	}
}

// Check keeps one row per startable agent, one lead (the first row when none
// is marked), and a role of one line within RoleMax.
func TestCheck(t *testing.T) {
	got, err := Check([]store.TeamMember{{Agent: " codex ", Role: "scraping\n  and   content"}, {Agent: "claude"}})
	if err != nil || len(got) != 2 || got[0].Agent != "codex" || got[0].Role != "scraping and content" || !got[0].Lead || got[1].Lead {
		t.Fatalf("got %+v %v", got, err)
	}
	if got, err := Check(team()); err != nil || got[0].Lead || !got[1].Lead {
		t.Fatalf("a marked lead is kept: %+v %v", got, err)
	}
	if got, err := Check(nil); err != nil || len(got) != 0 {
		t.Fatalf("no rows is no team: %+v %v", got, err)
	}
	for name, bad := range map[string][]store.TeamMember{
		"unknown agent": {{Agent: "copilot"}},
		"empty agent":   {{Agent: ""}},
		"twice":         {{Agent: "codex"}, {Agent: "codex"}},
		"two leads":     {{Agent: "codex", Lead: true}, {Agent: "claude", Lead: true}},
		"long role":     {{Agent: "codex", Role: strings.Repeat("x", RoleMax+1)}},
	} {
		if _, err := Check(bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The roster names every row, marks the lead and the reader, says its part
// and who runs now, and how to reach them; no team says nothing.
func TestRoster(t *testing.T) {
	if Roster(nil, "claude", nil) != "" {
		t.Fatal("no team, no roster")
	}
	r := Roster(team(), "codex", []Live{{SessionID: "abc123", Agent: "claude"}})
	for _, want := range []string{
		"- Codex (you): data scraping, content",
		"- Claude Code (lead): landing pages and deploy",
		"You are Codex: your part is data scraping, content.",
		"Teammates running now: Claude Code (session abc123).",
		"start_teammate", "tell_session",
	} {
		if !strings.Contains(r, want) {
			t.Errorf("roster lacks %q:\n%s", want, r)
		}
	}
	if r := Roster(team(), "gemini", nil); !strings.Contains(r, "are not on this team") {
		t.Errorf("an agent off the team is told so:\n%s", r)
	}
}

// The lead's brief is the task first, then its part and the way to start a
// teammate; a teammate's says who gave it the part and how to answer.
func TestBriefs(t *testing.T) {
	b := LeadBrief(team(), "  Build the spring sale page.  ")
	if !strings.HasPrefix(b, "Build the spring sale page.\n\n---\n") || !strings.Contains(b, "You are its lead, Claude Code, responsible for landing pages and deploy.") ||
		!strings.Contains(b, "- Claude Code (lead, you)") || !strings.Contains(b, "start_teammate") {
		t.Fatalf("lead brief:\n%s", b)
	}
	m := TeammateBrief(team(), "codex", "Scrape the prices.", "lead-1", "claude")
	if !strings.HasPrefix(m, "Scrape the prices.") || !strings.Contains(m, "Claude Code (session lead-1) gave you this part. You are Codex, responsible for data scraping, content.") ||
		!strings.Contains(m, `tell_session (to: "lead-1")`) || !strings.Contains(m, "cannot start teammates") {
		t.Fatalf("teammate brief:\n%s", m)
	}
	if n := SessionName(team()[1], true); n != "Claude Code (lead) · landing pages and deploy" {
		t.Fatalf("name %q", n)
	}
	if n := SessionName(store.TeamMember{Agent: "codex"}, false); n != "Codex" {
		t.Fatalf("name %q", n)
	}
}
