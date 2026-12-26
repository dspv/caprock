package api

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/store"
)

// The work report counts the pull requests merged in the period that an
// agent on this computer worked on, each at the Pipeline's cost, and says
// what of the period's spend is tied to none (ADR-134).
func TestWorkReport(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := e.st.DB()
	web, clone, tools := t.TempDir(), t.TempDir(), t.TempDir()
	e.api.repos.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		switch dir {
		case web, clone:
			return gitremote.Repo{Root: dir, URL: "https://github.com/ada/web"}, true
		}
		return gitremote.Repo{}, false
	}
	in := e.now.AddDate(0, 0, -3).UnixMilli()
	old := e.now.AddDate(0, 0, -50).UnixMilli()
	n := 0
	sess := func(id, root, cwd, branch, agent string, costs map[int64]float64) {
		t.Helper()
		if _, err := q.ExecContext(ctx, `INSERT INTO sessions(session_id, cwd, status, repo_root, git_branch, agent) VALUES(?,?,'ended',?,?,?)`, id, cwd, root, branch, agent); err != nil {
			t.Fatal(err)
		}
		total := 0.0
		for at, c := range costs {
			n++
			total += c
			cost := c
			ev := event.Event{SessionID: id, Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Ts: e.now.AddDate(0, 0, int(at)), Key: fmt.Sprint("t", n),
				Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 10, Out: 10}}
			if _, err := store.InsertEvent(ctx, q, &ev); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := q.ExecContext(ctx, `INSERT OR REPLACE INTO session_stats(session_id, cost_usd) VALUES(?,?)`, id, total); err != nil {
			t.Fatal(err)
		}
	}
	// #1: Claude on its branch, $4 before the period and $6 in it.
	sess("s1", web, web, "feat/one", "claude", map[int64]float64{-40: 4, -3: 6})
	// #2: Codex opened it.
	sess("s2", web, web, "main", "codex", map[int64]float64{-3: 2})
	// #3 is still open: tied to a pull request, not merged.
	sess("s3", web, web, "feat/three", "claude", map[int64]float64{-2: 5})
	// No pull request: in the repository, in its second clone, outside any,
	// in a folder with no remote.
	sess("s4", web, web, "main", "claude", map[int64]float64{-2: 3})
	sess("s5", clone, clone, "main", "claude", map[int64]float64{-1: 1})
	sess("s6", "", t.TempDir(), "", "claude", map[int64]float64{-1: 7})
	sess("s7", tools, tools, "main", "claude", map[int64]float64{-1: 0.5})
	// A scheduled run is not hand-run work, as in a Week.
	sess("s8", "", "/", "", "claude", map[int64]float64{-1: 100})
	pr := func(num int, head, state string, merged int64) store.GitHubPR {
		return store.GitHubPR{Number: num, URL: fmt.Sprintf("https://github.com/ada/web/pull/%d", num), Title: fmt.Sprintf("PR %d", num), Head: head, State: state, CreatedAt: old, MergedAt: merged, UpdatedAt: max(merged, old)}
	}
	one := pr(1, "feat/one", "merged", in)
	one.CloudAgent = "claude"
	if err := e.st.UpsertGitHubPRs(ctx, "ada/web", []store.GitHubPR{
		one, pr(2, "feat/two", "merged", in+1), pr(3, "feat/three", "open", 0),
		pr(4, "someone/else", "merged", in+2), // no agent here worked on it
		pr(5, "feat/old", "merged", old),
	}, in); err != nil {
		t.Fatal(err)
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO session_prs(session_id, url, number, title, opened_at, last_at) VALUES('s2','https://github.com/ada/web/pull/2',2,'PR 2',?,?)`, in, in); err != nil {
		t.Fatal(err)
	}

	var rep WorkReport
	if code := e.get(t, "/v1/work-report", &rep); code != 200 {
		t.Fatalf("status %d", code)
	}
	if rep.Days != 30 || rep.RecordedFrom != "" || rep.GitHubConnected || rep.Reading {
		t.Fatalf("head %+v", rep)
	}
	if len(rep.Repos) != 3 || rep.Repos[0].Key != "ada/web" || rep.Repos[0].Name != "web" || !rep.Repos[0].GitHub {
		t.Fatalf("repos %+v", rep.Repos)
	}
	w := rep.Repos[0]
	if len(w.PRs) != 2 || w.PRs[0].Number != 2 || w.PRs[1].Number != 1 {
		t.Fatalf("merged %+v: want #2 and #1, not another person's #4 or the older #5", w.PRs)
	}
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	near("#1, its work before the period too", w.PRs[1].CostUSD, 10)
	if w.PRs[1].CloudAgent != "claude" || w.PRs[0].CloudAgent != "" {
		t.Errorf("cloud agents: %+v", w.PRs)
	}
	near("#2 by Codex", w.PRs[0].Agents["codex"], 2)
	if len(w.Agents) != 2 || w.Agents[0].Agent != "claude" {
		t.Fatalf("agents %+v", w.Agents)
	}
	near("Claude's spend in the period, both clones", w.Agents[0].CostUSD, 15)
	near("Claude's tied to no pull request", w.Agents[0].NoPRUSD, 4)
	near("Codex's tied to no pull request", w.Agents[1].NoPRUSD, 0)
	out := rep.Repos[1]
	if out.Key != "" || out.GitHub || len(out.Agents) != 1 {
		t.Fatalf("outside a repository: %+v", out)
	}
	near("outside a repository", out.Agents[0].NoPRUSD, 7)
	if rep.Repos[2].GitHub || rep.Repos[2].Name == "" {
		t.Fatalf("the folder with no remote: %+v", rep.Repos[2])
	}
	near("the folder with no remote", rep.Repos[2].Agents[0].NoPRUSD, 0.5)

	// A period reaching past the record says from when it is recorded.
	if code := e.get(t, "/v1/work-report?days=90", &rep); code != 200 || rep.RecordedFrom != e.now.AddDate(0, 0, -40).Format("2006-01-02") {
		t.Fatalf("90 days: recorded from %q", rep.RecordedFrom)
	}
	if code := e.get(t, "/v1/work-report?days=5", nil); code != 400 {
		t.Fatalf("days=5: status %d", code)
	}
}
