package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"testing"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/store"
)

// `caprock cost --by pr` prints the Pipeline's figure for each pull request,
// and what the range's other sessions cost.
func TestUsageByPR(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	q := e.st.DB()
	web, idle, lab := t.TempDir(), t.TempDir(), t.TempDir()
	e.api.repos.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		switch dir {
		case web:
			return gitremote.Repo{Root: dir, URL: "https://github.com/Ada/Web"}, true
		case idle:
			return gitremote.Repo{Root: dir, URL: "https://github.com/ada/idle"}, true
		}
		return gitremote.Repo{}, false
	}
	day := func(d int) int64 { return e.now.AddDate(0, 0, d).UnixMilli() }
	n := 0
	sess := func(id, root, branch, agent string, costs map[int]float64) {
		t.Helper()
		if _, err := q.ExecContext(ctx, `INSERT INTO sessions(session_id, cwd, project, status, repo_root, git_branch, agent) VALUES(?,?,?,'ended',?,?,?)`,
			id, root, map[string]string{web: "web", idle: "idle", lab: "lab"}[root], root, branch, agent); err != nil {
			t.Fatal(err)
		}
		total := 0.0
		for at, c := range costs {
			n++
			total += c
			cost := c
			ev := event.Event{SessionID: id, Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Ts: e.now.AddDate(0, 0, at), Key: fmt.Sprint("t", n),
				Model: "claude-opus-5", CostUSD: &cost, Tokens: &event.TokenDelta{In: 10, Out: 10}}
			if _, err := store.InsertEvent(ctx, q, &ev); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := q.ExecContext(ctx, `INSERT OR REPLACE INTO session_stats(session_id, cost_usd, tokens_in) VALUES(?,?,?)`, id, total, 10*len(costs)); err != nil {
			t.Fatal(err)
		}
	}
	sess("s1", web, "feat/one", "claude", map[int]float64{-40: 4, -3: 6}) // #1, before the range too
	sess("s2", web, "main", "opencode", map[int]float64{-3: 2})           // recorded opening #2, by its own figure
	sess("s3", web, "main", "claude", map[int]float64{-2: 3})             // none
	sess("s4", web, "feat/old", "claude", map[int]float64{-50: 9})        // #5, which moved before the range
	sess("s5", idle, "feat/idle", "claude", map[int]float64{-35: 1.5})    // a repository with no turn in the range
	sess("s6", lab, "main", "claude", map[int]float64{-1: 5})             // a GitLab merge request
	sess("s7", lab, "main", "claude", map[int]float64{-1: 0.5})           // none, in the same folder
	pr := func(repo string, num int, head, state string, merged int64) store.GitHubPR {
		return store.GitHubPR{Number: num, URL: fmt.Sprintf("https://github.com/%s/pull/%d", repo, num), Title: fmt.Sprintf("PR %d", num), Head: head, State: state,
			CreatedAt: day(-60), MergedAt: merged, UpdatedAt: max(merged, day(-60))}
	}
	one := pr("ada/web", 1, "feat/one", "merged", day(-2))
	one.CloudAgent = "claude"
	if err := e.st.UpsertGitHubPRs(ctx, "ada/web", []store.GitHubPR{one, pr("ada/web", 2, "feat/two", "open", 0),
		pr("ada/web", 4, "someone/else", "merged", day(-1)), pr("ada/web", 5, "feat/old", "merged", day(-49))}, day(0)); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpsertGitHubPRs(ctx, "ada/idle", []store.GitHubPR{pr("ada/idle", 9, "feat/idle", "merged", day(-1))}, day(0)); err != nil {
		t.Fatal(err)
	}
	for _, r := range [][]any{
		{"s2", "https://github.com/ada/web/pull/2", 2, "PR 2", day(-3), 0, day(-3)},
		{"s6", "https://gitlab.example/team/api/-/merge_requests/7", 7, "", 0, day(-1), day(-1)},
	} {
		if _, err := q.ExecContext(ctx, `INSERT INTO session_prs(session_id, url, number, title, opened_at, merged_at, last_at) VALUES(?,?,?,?,?,?,?)`, r...); err != nil {
			t.Fatal(err)
		}
	}

	table := func(query string) ([]string, PRUsageResponse) {
		t.Helper()
		var u PRUsageResponse
		if code := e.get(t, "/v1/usage?by=pr"+query, &u); code != http.StatusOK {
			t.Fatalf("%s: status %d", query, code)
		}
		rows := []string{}
		for _, r := range u.Rows {
			rows = append(rows, fmt.Sprintf("%s %d %s %g own=%v cloud=%s", r.Repo, r.Number, r.State, r.CostUSD, r.OwnFigure, r.CloudAgent))
		}
		return rows, u
	}
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	rows, u := table("")
	want := []string{"ada/web 1 merged 10 own=false cloud=claude", "team/api 7 merged 5 own=false cloud=",
		"ada/web 2 open 2 own=true cloud=", "ada/idle 9 merged 1.5 own=false cloud="}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Errorf("rows\n%v, want\n%v", rows, want)
	}
	near("the range's spend", u.Total.CostUSD, 16.5)
	near("linked to none", u.NoPR.CostUSD, 3.5)
	if u.NoPR.Sessions != 2 || u.By != "pr" || u.RecordsFromMs != day(-50) || u.GitHubConnected || u.Pricing == "" {
		t.Errorf("head %+v", u)
	}

	// The range's spend is every other grouping's, and each row the Pipeline's.
	var by UsageResponse
	e.get(t, "/v1/usage", &by)
	near("--by project's total", by.Total.CostUSD, u.Total.CostUSD)
	known, err := store.KnownPRs(ctx, q, web, "ada/web", e.api.slugOf)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range known {
		for _, r := range u.Rows {
			if r.URL == p.URL {
				near(r.URL, r.CostUSD, p.Spend.CostUSD)
			}
		}
	}

	if rows, u = table("&since=all"); len(rows) != 5 {
		t.Errorf("all time: %v, want #5 too", rows)
	}
	near("all time linked to none", u.NoPR.CostUSD, 3.5)
	if rows, u = table("&project=lab"); len(rows) != 1 || u.Total.CostUSD != 5.5 || u.NoPR.CostUSD != 0.5 {
		t.Errorf("one project: %v, %+v", rows, u)
	}
	if rows, u = table("&project=nope"); len(rows) != 0 || u.Total.CostUSD != 0 {
		t.Errorf("an unknown project: %v, %+v", rows, u)
	}
}
