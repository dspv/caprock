package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
)

// usageTurn stores one priced (or, with cost < 0, unpriced) turn.
func usageTurn(t *testing.T, s *Store, sid, model string, ts time.Time, in, out, write, read int64, cost float64) {
	t.Helper()
	ev := event.Event{
		SessionID: sid, Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Ts: ts, Model: model,
		Tokens:  &event.TokenDelta{In: in, Out: out, CacheWrite: write, CacheRead: read},
		Payload: json.RawMessage(`{}`), Key: fmt.Sprintf("%s-%s-%d", sid, model, ts.UnixNano()),
	}
	if cost >= 0 {
		ev.CostUSD = &cost
	}
	if _, err := InsertEvent(context.Background(), s.DB(), &ev); err != nil {
		t.Fatal(err)
	}
}

func usageSession(t *testing.T, s *Store, id, agent, project, cwd, root, title string) {
	t.Helper()
	ctx := context.Background()
	if err := UpsertSession(ctx, s.DB(), id, SessionPatch{Agent: agent, LastEventAt: 1}); err != nil {
		t.Fatal(err)
	}
	// Straight into the row: UpsertSession looks a folder up on the disk.
	if _, err := s.DB().ExecContext(ctx, `UPDATE sessions SET project = ?, cwd = ?, repo_root = NULLIF(?,'') WHERE session_id = ?`,
		project, cwd, root, id); err != nil {
		t.Fatal(err)
	}
	if title != "" {
		if err := SetTitle(ctx, s.DB(), id, title); err != nil {
			t.Fatal(err)
		}
	}
}

// usageFixture: two sessions of one repository on two agents, a third
// elsewhere, over two days either side of a midnight in Kolkata (UTC+5:30).
func usageFixture(t *testing.T) (s *Store, loc *time.Location, day2 time.Time) {
	t.Helper()
	s = openTest(t)
	loc = time.FixedZone("IST", 5*3600+1800)
	day2 = time.Date(2026, 12, 2, 0, 0, 0, 0, loc)
	usageSession(t, s, "c1", "claude", "shop", "/w/shop", "/w/shop", "Fix checkout")
	usageSession(t, s, "o1", "opencode", "shop", "/w/shop/api", "/w/shop", "")
	usageSession(t, s, "x1", "codex", "notes", "/w/notes", "", "")
	usageTurn(t, s, "c1", "claude-opus-5-5", day2.Add(-10*time.Minute), 1, 20, 300, 4000, 2)
	usageTurn(t, s, "c1", "claude-haiku-5-5", day2.Add(10*time.Minute), 10, 0, 0, 0, 0.5)
	usageTurn(t, s, "o1", "claude-opus-5-5", day2.Add(20*time.Minute), 5, 5, 0, 0, 1)
	usageTurn(t, s, "x1", "mystery", day2.Add(30*time.Minute), 7, 3, 0, 0, -1)
	return s, loc, day2
}

func TestUsageCountsByEachThing(t *testing.T) {
	ctx := context.Background()
	s, loc, _ := usageFixture(t)
	for by, want := range map[UsageBy][]string{
		UsageByProject: {"shop /w/shop - 16/25/300/4000 3.5 s2 u0 own", "notes /w/notes codex 7/3/0/0 0 s1 u10"},
		UsageBySession: {"c1 Fix checkout claude 11/20/300/4000 2.5 s1 u0", "o1  opencode 5/5/0/0 1 s1 u0 own", "x1  codex 7/3/0/0 0 s1 u10"},
		UsageByAgent:   {"claude 11/20/300/4000 2.5 s1 u0", "opencode 5/5/0/0 1 s1 u0 own", "codex 7/3/0/0 0 s1 u10"},
		UsageByModel:   {"claude-opus-5-5 6/25/300/4000 3 s2 u0 own", "claude-haiku-5-5 10/0/0/0 0.5 s1 u0", "mystery 7/3/0/0 0 s1 u10"},
		UsageByDay:     {"2026-12-01 1/20/300/4000 2 s1 u0", "2026-12-02 22/8/0/0 1.5 s3 u10 own"},
	} {
		got, err := Usage(ctx, s.DB(), by, UsageFilter{Loc: loc})
		if err != nil {
			t.Fatal(err)
		}
		var rows []string
		for _, r := range got.Rows {
			var name string
			switch by {
			case UsageByProject:
				agent := r.Agent
				if agent == "" {
					agent = "-"
				}
				name = r.Project + " " + r.Dir + " " + agent
			case UsageBySession:
				name = r.SessionID + " " + r.Title + " " + r.Agent
			case UsageByAgent:
				name = r.Agent
			case UsageByModel:
				name = r.Model
			case UsageByDay:
				name = r.Day
			}
			own := ""
			if r.OwnFigure {
				own = " own"
			}
			rows = append(rows, fmt.Sprintf("%s %d/%d/%d/%d %g s%d u%d%s", name, r.TokensIn, r.TokensOut, r.CacheWrite, r.CacheRead, r.CostUSD, r.Sessions, r.UnpricedTokens, own))
		}
		if strings.Join(rows, "\n") != strings.Join(want, "\n") {
			t.Errorf("by %s:\n%s\nwant:\n%s", by, strings.Join(rows, "\n"), strings.Join(want, "\n"))
		}
		if tot := got.Total; tot.TokensIn != 23 || tot.TokensOut != 28 || tot.CostUSD != 3.5 || tot.Sessions != 3 || tot.UnpricedTokens != 10 || !tot.OwnFigure {
			t.Errorf("by %s: total %+v", by, tot)
		}
	}
}

// The table and the Cost screen answer the same question, so they agree on
// the total, on each project's name and on what it cost.
func TestUsageAgreesWithTheSummary(t *testing.T) {
	ctx := context.Background()
	s, loc, day2 := usageFixture(t)
	// A second repository of the same name, which both must tell apart.
	usageSession(t, s, "c2", "claude", "shop", "/old/shop", "/old/shop", "")
	usageTurn(t, s, "c2", "claude-opus-5-5", day2.Add(time.Hour), 100, 1, 0, 0, 9)
	// And a session whose row is gone: its spend still counts.
	usageSession(t, s, "gone", "claude", "lost", "/w/lost", "", "")
	usageTurn(t, s, "gone", "claude-opus-5-5", day2.Add(time.Hour), 1, 1, 0, 0, 0.25)
	s.DB().SetMaxOpenConns(1) // the pragma is one connection's
	for _, q := range []string{`PRAGMA foreign_keys = OFF`, `DELETE FROM sessions WHERE session_id = 'gone'`} {
		if _, err := s.DB().ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, from := range []int64{0, day2.UnixMilli()} {
		sum, err := Summarize(ctx, s.DB(), from)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Usage(ctx, s.DB(), UsageByProject, UsageFilter{From: from, Loc: loc})
		if err != nil {
			t.Fatal(err)
		}
		if tot := got.Total; tot.TokensIn != sum.TokensIn || tot.TokensOut != sum.TokensOut || tot.CacheRead != sum.CacheRead ||
			tot.CacheWrite != sum.CacheWrite || math.Abs(tot.CostUSD-sum.CostUSD) > 1e-9 {
			t.Errorf("from %d: total %+v, the summary says %+v", from, tot, sum)
		}
		want := map[string]float64{}
		for _, p := range sum.Projects {
			want[p.Project] = p.CostUSD
		}
		if len(got.Rows) != len(want) {
			t.Errorf("from %d: %d projects, the summary has %d", from, len(got.Rows), len(want))
		}
		for _, r := range got.Rows {
			if c, ok := want[r.Project]; !ok || math.Abs(c-r.CostUSD) > 1e-9 {
				t.Errorf("from %d: project %q cost %g, the summary says %g (%v)", from, r.Project, r.CostUSD, c, ok)
			}
		}
	}
}

func TestUsageOfOneProjectAndRange(t *testing.T) {
	ctx := context.Background()
	s, loc, day2 := usageFixture(t)
	usageSession(t, s, "c2", "claude", "shop", "/old/shop", "/old/shop", "")
	usageTurn(t, s, "c2", "claude-opus-5-5", day2.Add(time.Hour), 100, 1, 0, 0, 9)
	for name, want := range map[string]float64{
		"SHOP":      12.5, // the bare name is both repositories'
		"/w/shop":   3.5,
		"old/shop":  9, // as the table tells them apart
		"notes":     0,
		"elsewhere": 0,
	} {
		got, err := Usage(ctx, s.DB(), UsageByAgent, UsageFilter{Project: name, Loc: loc})
		if err != nil {
			t.Fatal(err)
		}
		if got.Total.CostUSD != want {
			t.Errorf("project %q: %g, want %g", name, got.Total.CostUSD, want)
		}
		if (len(got.Rows) == 0) != (name == "elsewhere") {
			t.Errorf("project %q: %d rows", name, len(got.Rows))
		}
	}
	got, err := Usage(ctx, s.DB(), UsageByDay, UsageFilter{From: day2.UnixMilli(), Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || got.Rows[0].Day != "2026-12-02" {
		t.Errorf("from the second day: %+v", got.Rows)
	}
	if want := day2.Add(-10 * time.Minute).UnixMilli(); got.RecordsFrom != want {
		t.Errorf("records from %d, want the first turn of all, %d", got.RecordsFrom, want)
	}
}

func TestUsageOfNothing(t *testing.T) {
	got, err := Usage(context.Background(), openTest(t).DB(), UsageByProject, UsageFilter{})
	if err != nil || got.Rows == nil || len(got.Rows) != 0 || got.RecordsFrom != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestSearchNotesInAScope(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i, x := range []struct{ id, agent, project string }{{"a", "claude", "shop"}, {"b", "codex", "shop"}, {"c", "claude", "Notes"}} {
		usageSession(t, s, x.id, x.agent, x.project, "/w/"+x.id, "", "")
		// Every session has one reply found by its words and one by its question.
		for j, ev := range []struct {
			kind    event.Kind
			payload string
		}{
			{event.KindTurnAssistant, `{"text":"the redirect loops"}`},
			{event.KindTurnUser, `{"prompt":"why does the redirect loop"}`},
			{event.KindTurnAssistant, `{"text":"a cookie is missing"}`},
		} {
			e := event.Event{SessionID: x.id, Source: event.SourceTranscript, Kind: ev.kind, Payload: json.RawMessage(ev.payload),
				Ts: base.Add(time.Duration(i)*24*time.Hour + time.Duration(j)*time.Minute), Key: fmt.Sprint(x.id, j)}
			if _, err := InsertEvent(ctx, s.DB(), &e); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		scope NotesScope
		want  string
	}{
		{NotesScope{}, "c c b b a a"},
		{NotesScope{Agent: "claude"}, "c c a a"},
		{NotesScope{Project: "SHOP"}, "b b a a"},
		{NotesScope{Project: "notes", Agent: "codex"}, ""},
		{NotesScope{SinceMs: base.Add(24 * time.Hour).UnixMilli()}, "c c b b"},
	} {
		// A page the text matches fill and one they do not take different reads.
		for _, limit := range []int{50, 1} {
			notes, err := SearchNotesIn(ctx, s.DB(), "redirect", limit, 0, tc.scope)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, n := range notes {
				got = append(got, n.SessionID)
			}
			want := strings.Fields(tc.want)
			want = want[:min(limit, len(want))]
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("%+v, limit %d: %v, want %v", tc.scope, limit, got, want)
			}
		}
	}
}

func TestNoteLine(t *testing.T) {
	long := strings.Repeat("word ", 60)
	for _, tc := range []struct {
		name, text, search string
		width              int
		want               string
		found              bool
	}{
		{"its own line", "First.\n\n- The  SSO\tredirect loops.\nLast.", "sso", 80, "- The SSO redirect loops.", true},
		{"no terminal escapes", "a \x1b[31mred\x1b[0m word", "red", 80, "a [31mred [0m word", true},
		{"found by its question", "\n\nThe cookie is missing.\nMore.", "redirect", 80, "The cookie is missing.", false},
		{"cut at both ends", long + "needle " + long, "needle", 30, "…rd word needle word word word…", true},
		{"cut at the end only", "needle " + long, "needle", 20, "needle word word wor…", true},
		{"other alphabets", "Καλημέρα κόσμε, 世界", "κόσμε", 80, "Καλημέρα κόσμε, 世界", true},
		{"nothing to show", " \n ", "x", 80, "", false},
	} {
		got, found := NoteLine(tc.text, tc.search, tc.width)
		if got != tc.want || found != tc.found {
			t.Errorf("%s: %q, %v; want %q, %v", tc.name, got, found, tc.want, tc.found)
		}
	}
}
