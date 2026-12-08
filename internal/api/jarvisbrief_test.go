package api

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/store"
)

// ended records a session that ended an ago back, with its daily row (as the
// recorder writes it).
func (f *jarvisFixture) ended(id, project, name string, ago time.Duration, exit int) {
	f.t.Helper()
	ctx := context.Background()
	f.session(id, project, "claude", ago+time.Hour)
	f.add(id, ago, event.Event{Kind: event.KindTurnAssistant, Source: event.SourceTranscript})
	if err := store.UpsertSession(ctx, f.st.DB(), id, store.SessionPatch{Status: store.StatusEnded, LastEventAt: f.now.Add(-ago).UnixMilli()}); err != nil {
		f.t.Fatal(err)
	}
	if _, err := store.SetName(ctx, f.st.DB(), id, name); err != nil {
		f.t.Fatal(err)
	}
	if exit != 0 {
		if err := store.SetExit(ctx, f.st.DB(), id, exit); err != nil {
			f.t.Fatal(err)
		}
	}
	if _, err := store.MarkDailySession(ctx, f.st.DB(), f.now.Add(-ago).Format("2006-01-02"), project, id); err != nil {
		f.t.Fatal(err)
	}
}

// The brief: what finished since midnight (an error exit is not finished),
// the red default branches and yesterday's spend; Handled for you: an idle
// end and the morning summary of the last 24 hours.
func TestJarvisBrief(t *testing.T) {
	f := newJarvisFixture(t)
	ctx := context.Background()
	cost := func(v float64) *float64 { return &v }

	f.ended("done1", "caprock", "Release notes", 3*time.Hour, 0)
	f.ended("done2", "web", "Fix the login", 2*time.Hour, 0)
	f.ended("crashed", "web", "Crashed one", time.Hour, 1)
	f.ended("old", "web", "Before midnight", 13*time.Hour, 0)
	// A live agent done at its prompt counts too, newest first.
	f.session("idle", "caprock", "claude", 2*time.Hour)
	f.add("idle", 20*time.Minute, event.Event{Kind: event.KindTurnAssistant, Source: event.SourceTranscript})
	f.add("idle", 19*time.Minute, event.Event{Kind: event.KindAgentStop})

	// Yesterday's spend, and today's.
	f.add("old", 13*time.Hour, event.Event{Kind: event.KindTurnAssistant, CostUSD: cost(4.5), Model: "claude-sonnet-4-5", Source: event.SourceTranscript})
	f.add("done1", 3*time.Hour, event.Event{Kind: event.KindTurnAssistant, CostUSD: cost(2), Model: "claude-sonnet-4-5", Source: event.SourceTranscript})

	// Caprock ended one for idling, an hour ago; and one two days ago.
	if err := store.MarkIdleEnded(ctx, f.st.DB(), "done2", f.now.Add(-time.Hour).UnixMilli(), (2 * time.Hour).Milliseconds()); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkIdleEnded(ctx, f.st.DB(), "old", f.now.Add(-48*time.Hour).UnixMilli(), time.Hour.Milliseconds()); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetMeta(ctx, store.MetaMorningLastSent, strconv.FormatInt(f.now.Add(-4*time.Hour).UnixMilli(), 10)); err != nil {
		t.Fatal(err)
	}

	d := f.get()
	b := d.Brief
	y, m, dd := f.now.Date()
	if b.Since != time.Date(y, m, dd, 0, 0, 0, 0, f.now.Location()).UnixMilli() {
		t.Fatalf("since %d", b.Since)
	}
	if b.FinishedCount != 3 || len(b.Finished) != 3 {
		t.Fatalf("finished: %d %+v", b.FinishedCount, b.Finished)
	}
	if got := b.Finished[0]; got.SessionID != "idle" || !got.Live {
		t.Fatalf("newest: %+v", got)
	}
	if got := b.Finished[1]; got.SessionID != "done2" || got.Title != "Fix the login" || got.Project != "web" || got.Live {
		t.Fatalf("second: %+v", got)
	}
	if got := b.Finished[2]; got.SessionID != "done1" || got.Title != "Release notes" {
		t.Fatalf("third: %+v", got)
	}
	if b.SpendYesterdayUSD != 4.5 || b.SpendTodayUSD != 2 || len(b.Broken) != 0 {
		t.Fatalf("spend %v / %v, broken %+v", b.SpendTodayUSD, b.SpendYesterdayUSD, b.Broken)
	}
	if len(d.Handled) != 2 {
		t.Fatalf("handled: %+v", d.Handled)
	}
	if h := d.Handled[0]; h.Kind != HandledIdleEnd || h.SessionID != "done2" || h.Title != "Fix the login" || h.AfterMS != (2*time.Hour).Milliseconds() {
		t.Fatalf("idle end: %+v", h)
	}
	if h := d.Handled[1]; h.Kind != HandledMorning || h.At != f.now.Add(-4*time.Hour).UnixMilli() {
		t.Fatalf("morning: %+v", h)
	}

	// The store reads are kept jarvisSlowTTL: one more ended session shows
	// on the read after that, not before.
	f.ended("done3", "web", "Late one", 30*time.Minute, 0)
	if got := f.get().Brief.FinishedCount; got != 3 {
		t.Fatalf("within the TTL: %d", got)
	}
	f.now = f.now.Add(jarvisSlowTTL + time.Second)
	if got := f.get().Brief.FinishedCount; got != 4 {
		t.Fatalf("after the TTL: %d", got)
	}
}

// At 08:00 the brief still covers the evening before: 12 hours back.
func TestBriefSinceReachesBackTwelveHours(t *testing.T) {
	at8 := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)
	if got := briefSince(at8); !got.Equal(time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("08:00: %v", got)
	}
	at15 := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	if got := briefSince(at15); !got.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("15:00: %v", got)
	}
}

// A listed repository whose default branch is red in what Caprock kept gives
// a CI row after the others, and a fact for the brief; a stale read, a green
// branch and a folder project give none.
func TestJarvisCIRows(t *testing.T) {
	f := newJarvisFixture(t)
	ctx := context.Background()
	add := func(name, root, remote, branch, kind string) {
		t.Helper()
		if _, _, err := store.InsertProject(ctx, f.st.DB(), store.Project{Name: name, Root: root, Kind: kind, Source: store.ProjectSourceFolder,
			RemoteURL: remote, DefaultBranch: branch, AddedAt: 1}); err != nil {
			t.Fatal(err)
		}
	}
	add("caprock", "/w/caprock", "https://github.com/ada/caprock.git", "master", store.ProjectKindRepo)
	add("web", "/w/web", "git@github.com:ada/web.git", "main", store.ProjectKindRepo)
	add("stale", "/w/stale", "https://github.com/ada/stale", "main", store.ProjectKindRepo)
	add("notes", "/w/notes", "", "", store.ProjectKindFolder)
	// A question waiting, to see the CI row come after it.
	f.session("q", "web", "claude", time.Hour)
	f.add("q", time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "AskUserQuestion",
		Payload: []byte(`{"tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which?","options":[{"label":"A"}]}]}}`)})

	asked := map[string]string{}
	f.srv = New(f.deps)
	f.srv.keptRed = func(repo github.Repo, branch string) ([]github.RedRun, time.Time, bool) {
		asked[repo.FullName()] = branch
		switch repo.FullName() {
		case "ada/caprock":
			return []github.RedRun{
				{Workflow: "CI", Job: "test (windows-latest)", URL: "https://github.com/ada/caprock/actions/runs/1/job/2", At: f.now.Add(-40 * time.Minute).UnixMilli(), Branch: branch},
				{Workflow: "Docs", At: f.now.Add(-2 * time.Hour).UnixMilli(), Branch: branch},
			}, f.now.Add(-5 * time.Minute), true
		case "ada/stale":
			return []github.RedRun{{Workflow: "CI", Branch: branch}}, f.now.Add(-25 * time.Hour), true
		}
		return []github.RedRun{}, f.now, true
	}
	d := f.get()
	if asked["ada/caprock"] != "master" || asked["ada/web"] != "main" || len(asked) != 3 {
		t.Fatalf("asked %v", asked)
	}
	if len(d.NeedsYou) != 2 || d.NeedsYou[0].Kind != NeedsQuestion {
		t.Fatalf("needs: %+v", d.NeedsYou)
	}
	n := d.NeedsYou[1]
	if n.Kind != NeedsCI || n.Project != "caprock" || n.SessionID != "" || n.Dir != "/w/caprock" || n.Branch != "master" ||
		n.Title != "CI red on master: CI" || n.Detail != "Failed job: test (windows-latest) · 1 more red workflow" ||
		n.Workflow != "CI" || n.Job != "test (windows-latest)" || n.URL != "https://github.com/ada/caprock/actions/runs/1/job/2" ||
		n.Since != f.now.Add(-40*time.Minute).UnixMilli() || !n.Controllable {
		t.Fatalf("ci row: %+v", n)
	}
	if len(d.Brief.Broken) != 1 || d.Brief.Broken[0] != (JarvisBriefCI{Project: "caprock", Branch: "master", Workflow: "CI", URL: n.URL, At: n.Since}) {
		t.Fatalf("broken: %+v", d.Brief.Broken)
	}
}

// Without GitHub connected the digest reads no CI at all.
func TestJarvisCINeedsGitHub(t *testing.T) {
	f := newJarvisFixture(t)
	if got := f.get(); len(got.NeedsYou) != 0 || len(got.Brief.Broken) != 0 {
		t.Fatalf("%+v", got)
	}
}
