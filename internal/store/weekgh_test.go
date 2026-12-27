package store

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
)

// The year card's short count finds the same pull requests as the whole Week:
// calls with and without a recorded call, both planes, a call that started
// before the window, failures, other tools' and internal calls.
func TestWeekPRsOnlyCountsTheSamePullRequests(t *testing.T) {
	ctx := context.Background()
	f := &weekFixture{t: t, s: openTest(t), loc: time.UTC}
	from := time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)
	at := func(d, h int) time.Time { return from.AddDate(0, 0, d).Add(time.Duration(h) * time.Hour) }
	repo := t.TempDir()
	f.session("main", "claude", repo)
	f.turn("main", "", at(1, 1), 2, 10)

	n := 0
	// call records a Bash call and its result a minute later; plane says where
	// the input is.
	call := func(plane string, start time.Time, cmd, out string, edit func(map[string]any)) {
		n++
		id := "tu" + itoa(n)
		in := map[string]any{"command": cmd}
		pre, _ := json.Marshal(map[string]any{"cwd": repo, "tool_input": in})
		post := bash(repo, cmd, out)
		if plane == "transcript" {
			post = map[string]any{"is_error": false, "tool_use_id": id, "cwd": repo, "tool_response": out}
		}
		if edit != nil {
			edit(post)
		}
		b, _ := json.Marshal(post)
		if plane != "orphan" {
			f.put(event.Event{SessionID: "main", Source: event.SourceHook, Kind: event.KindToolPre, Tool: "Bash", Ts: start, Key: "pre:" + id, Payload: pre})
		}
		f.put(event.Event{SessionID: "main", Source: event.SourceHook, Kind: event.KindToolPost, Tool: "Bash", Ts: start.Add(time.Minute), Key: "post:" + id, Payload: b})
	}
	url := func(n string) string { return "https://github.com/acme/api/pull/" + n }
	call("hook", at(1, 2), `git push && gh pr create --fill`, url("10"), nil)
	call("transcript", at(2, 2), `cd sub && gh pr create --fill`, url("11"), nil)
	call("orphan", at(3, 2), `gh pr create --fill`, url("12"), nil)
	call("hook", from.Add(-30*time.Second), `gh pr create --fill`, url("13"), nil)
	call("hook", at(3, 3), `gh pr merge 10 --squash`, "", nil)
	call("transcript", at(3, 4), `gh pr merge `+url("11"), "", nil)
	call("orphan", at(3, 5), `gh pr merge $N`, "", nil)
	call("hook", at(3, 6), `gh pr create`, url("98"), func(p map[string]any) { p["hook_event_name"] = "PostToolUseFailure" })
	call("transcript", at(3, 7), `gh pr create`, url("99"), func(p map[string]any) { p["is_error"] = true })
	call("hook", at(3, 8), `echo "gh pr create" && gh pr view 10`, url("97"), nil)
	call("hook", at(-1, 2), `gh pr create`, url("96"), nil) // ended before the window

	o := WeekOptions{From: from, To: from.AddDate(0, 0, 7), Loc: time.UTC}
	o.Progress = &WeekProgress{}
	if done, total := o.Progress.Read(); done != 0 || total != 0 {
		t.Fatalf("before the count: %d of %d", done, total)
	}
	whole, err := WeekStats(ctx, f.s.DB(), o)
	if err != nil {
		t.Fatal(err)
	}
	if whole.PRsOpened != 4 || whole.PRsMerged != 2 || whole.MergesUnresolved != 1 {
		t.Fatalf("the whole Week: opened %d merged %d unresolved %d, want 4, 2 and 1", whole.PRsOpened, whole.PRsMerged, whole.MergesUnresolved)
	}
	if done, total := o.Progress.Read(); done != total || total == 0 {
		t.Errorf("the whole count read %d of %d calls", done, total)
	}
	o.PRsOnly, o.Progress = true, &WeekProgress{}
	brief, err := WeekStats(ctx, f.s.DB(), o)
	if err != nil {
		t.Fatal(err)
	}
	sameYearCard(t, whole, brief)
	if done, total := o.Progress.Read(); done != total || total != 9 {
		t.Errorf("the short count read %d of %d calls, want all 9 recorded", done, total)
	}
	if brief.Loop != nil || brief.Biggest != nil || len(brief.Models) != 0 || brief.Commits != 0 || brief.ToolMs != 0 {
		t.Errorf("the short count filled more than the card shows: %+v", brief)
	}
}

// sameYearCard compares everything the year card reads.
func sameYearCard(t *testing.T, whole, brief Week) {
	t.Helper()
	for _, c := range []struct {
		name string
		a, b any
	}{
		{"opened", whole.PRsOpened, brief.PRsOpened}, {"merged", whole.PRsMerged, brief.PRsMerged},
		{"unresolved", whole.MergesUnresolved, brief.MergesUnresolved}, {"pull requests", whole.AgentPRs, brief.AgentPRs},
		{"days", whole.Days, brief.Days}, {"sessions", whole.Sessions, brief.Sessions},
		{"active days", whole.ActiveDays, brief.ActiveDays}, {"agents", whole.Agents, brief.Agents}, {"repos", whole.Repos, brief.Repos},
	} {
		if !reflect.DeepEqual(c.a, c.b) {
			t.Errorf("%s: whole %+v, short %+v", c.name, c.a, c.b)
		}
	}
}
