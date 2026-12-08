package api

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/store"
)

// The Jarvis brief, the CI rows of Needs you and Handled for you
// (.ai/03-contracts.md § Jarvis, ADR-094 amended 2026-12-08). Like the rest of
// the digest: deterministic, read from what is already recorded or kept, no
// model, nothing written, nothing sent to GitHub.

// NeedsCI is a project's default branch red on GitHub Actions.
const NeedsCI = "ci"

// Handled kinds: what Caprock did on its own.
const (
	HandledIdleEnd = "idle_end"
	HandledMorning = "morning"
)

const (
	// briefSpan is how far back the brief reaches at least: since local
	// midnight, or this long back when that is earlier — so at 08:00 it
	// still covers the evening before.
	briefSpan = 12 * time.Hour
	// briefNamed is how many finished sessions the brief names.
	briefNamed = 3
	// briefEndedMax bounds the ended sessions read for it.
	briefEndedMax = 500
	// handledSpan and handledMax bound Handled for you.
	handledSpan = 24 * time.Hour
	handledMax  = 20
	// jarvisCIKept is how old a kept GitHub read may be and still give a CI
	// row: older, it may well have been fixed since.
	jarvisCIKept = 24 * time.Hour
)

// JarvisBrief is the facts the screen's few sentences are written from; the
// words are the screen's, so they can be put in another language.
type JarvisBrief struct {
	// Since is the window's start (unix ms): local midnight, or 12 hours
	// back when that is earlier.
	Since int64 `json:"since"`
	// Finished names the newest sessions that finished in the window (at
	// most 3); FinishedCount counts them all.
	Finished      []JarvisBriefSession `json:"finished"`
	FinishedCount int                  `json:"finished_count"`
	// Broken is each project whose default branch is red, its newest red
	// workflow (the CI rows of needs_you).
	Broken []JarvisBriefCI `json:"broken"`
	// Spend today and yesterday (local days) at API list price.
	SpendTodayUSD     float64 `json:"spend_today_usd"`
	SpendYesterdayUSD float64 `json:"spend_yesterday_usd"`
}

// JarvisBriefSession is one finished session.
type JarvisBriefSession struct {
	SessionID string `json:"session_id"`
	Project   string `json:"project"`
	Title     string `json:"title"`
	// At is when it finished (unix ms).
	At int64 `json:"at"`
	// Live: still open at its prompt; otherwise it ended.
	Live bool `json:"live"`
}

// JarvisBriefCI is one project's red default branch.
type JarvisBriefCI struct {
	Project  string `json:"project"`
	Branch   string `json:"branch"`
	Workflow string `json:"workflow"`
	URL      string `json:"url,omitempty"`
	At       int64  `json:"at"`
}

// JarvisHandled is one thing Caprock did on its own.
type JarvisHandled struct {
	Kind      string `json:"kind"`
	At        int64  `json:"at"`
	SessionID string `json:"session_id,omitempty"`
	Project   string `json:"project,omitempty"`
	Title     string `json:"title,omitempty"`
	// AfterMS is how long the session had sat idle (idle_end).
	AfterMS int64 `json:"after_ms,omitempty"`
}

// briefSince is the brief's window start.
func briefSince(now time.Time) time.Time {
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	if back := now.Add(-briefSpan); back.Before(midnight) {
		return back
	}
	return midnight
}

// keptRedFor reads a branch's red workflows from GitHub's kept reads; nil
// while GitHub is not connected.
func (s *Server) keptRedFor() func(github.Repo, string) ([]github.RedRun, time.Time, bool) {
	if s.keptRed != nil {
		return s.keptRed
	}
	if !s.githubConnected() {
		return nil
	}
	return s.d.GitHub.KeptRedOnBranch
}

// jarvisCI is a needs-you row per listed repository project whose default
// branch is red in the GitHub reads Caprock already keeps (the session
// deck's CI cell, the PRs & CI tab, the Now screen's CI/CD section), no older
// than jarvisCIKept. The project's remote and default branch are the ones
// recorded on it: no git is run and nothing is asked of GitHub.
func (s *Server) jarvisCI(ctx context.Context, now time.Time) ([]JarvisNeed, error) {
	read := s.keptRedFor()
	if read == nil {
		return nil, nil
	}
	ps, err := store.ListProjects(ctx, s.d.Store.DB(), false)
	if err != nil {
		return nil, err
	}
	var out []JarvisNeed
	seen := map[string]bool{}
	for _, p := range ps {
		if p.Kind != store.ProjectKindRepo {
			continue
		}
		repo, ok := github.ParseRemote(p.RemoteURL)
		if !ok || seen[repo.FullName()] {
			continue
		}
		seen[repo.FullName()] = true
		reds, at, ok := read(repo, p.DefaultBranch)
		if !ok || len(reds) == 0 || now.Sub(at) > jarvisCIKept {
			continue
		}
		r := reds[0]
		n := JarvisNeed{Kind: NeedsCI, Project: p.Name, Dir: p.Root, Branch: r.Branch, URL: r.URL, Since: r.At, Controllable: true,
			Title: oneLine("CI red on "+firstNonEmpty(r.Branch, "the default branch")+": "+firstNonEmpty(r.Workflow, "a workflow"), jarvisTitleRunes)}
		if r.Job != "" {
			n.Detail = "Failed job: " + r.Job
		}
		if len(reds) > 1 {
			more := strconv.Itoa(len(reds)-1) + " more red " + plural(len(reds)-1, "workflow", "workflows")
			if n.Detail != "" {
				n.Detail += " · " + more
			} else {
				n.Detail = more
			}
		}
		n.Workflow, n.Job = r.Workflow, r.Job
		out = append(out, n)
	}
	return out, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// jarvisSlowTTL is how long the brief's and Handled's reads of the store are
// reused. The screen reads the digest every 3 s; what ended, yesterday's
// spend and what Caprock ended on its own move by minutes, and the idle-end
// read scans the sessions table (~50 ms warm on the owner's 12,630 sessions,
// 2026-12-08).
const jarvisSlowTTL = 30 * time.Second

// jarvisSlow is the kept part: the ended sessions of the window (the first
// few described), yesterday's spend and Handled for you.
type jarvisSlow struct {
	since      int64
	at         time.Time
	ended      []JarvisBriefSession
	endedCount int
	yesterday  float64
	handled    []JarvisHandled
}

type jarvisSlowCache struct {
	mu sync.Mutex
	v  *jarvisSlow
}

// slowJarvis reads the kept part, again when it is older than jarvisSlowTTL
// or the window moved (a new day).
func (s *Server) slowJarvis(ctx context.Context, now time.Time) (*jarvisSlow, error) {
	since := briefSince(now)
	s.jslow.mu.Lock()
	defer s.jslow.mu.Unlock()
	if v := s.jslow.v; v != nil && v.since == since.UnixMilli() && now.Sub(v.at) < jarvisSlowTTL && !now.Before(v.at) {
		return v, nil
	}
	db := s.d.Store.DB()
	v := &jarvisSlow{since: since.UnixMilli(), at: now}
	rows, err := store.EndedSince(ctx, db, since.Format("2006-01-02"), since.UnixMilli(), now.UnixMilli()+1, briefEndedMax)
	if err != nil {
		return nil, err
	}
	for _, e := range rows {
		if e.Agent == agents.KindShell || e.Errored() || e.LimitHitAt > 0 {
			continue
		}
		v.endedCount++
		if len(v.ended) == briefNamed {
			continue
		}
		title, _ := describeWith(store.Session{Name: e.Name, Title: e.Title, Prompt: e.Prompt}, func() ([]string, error) {
			return store.FirstPrompts(ctx, db, e.SessionID, promptsScanned)
		})
		v.ended = append(v.ended, JarvisBriefSession{SessionID: e.SessionID, Project: e.Project, Title: title, At: e.LastEventAt})
	}
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	if v.yesterday, err = store.SpendBetween(ctx, db, midnight.AddDate(0, 0, -1).UnixMilli(), midnight.UnixMilli()); err != nil {
		return nil, err
	}
	if v.handled, err = s.jarvisHandled(ctx, now); err != nil {
		return nil, err
	}
	s.jslow.v = v
	return v, nil
}

// jarvisBrief gathers the brief's facts: the sessions that finished in the
// window — ended (not on an error or at a usage limit) or live and done at
// their prompt — the red default branches, and today's and yesterday's spend.
func (s *Server) jarvisBrief(slow *jarvisSlow, live []JarvisAgent, ci []JarvisNeed, today float64) JarvisBrief {
	b := JarvisBrief{Since: slow.since, Finished: []JarvisBriefSession{}, Broken: []JarvisBriefCI{}, SpendTodayUSD: today, SpendYesterdayUSD: slow.yesterday}
	all := append([]JarvisBriefSession(nil), slow.ended...)
	b.FinishedCount = slow.endedCount
	for _, a := range live {
		if a.State == JarvisIdle && a.LastActivityAt >= slow.since {
			all = append(all, JarvisBriefSession{SessionID: a.SessionID, Project: a.Project, Title: a.Title, At: a.LastActivityAt, Live: true})
			b.FinishedCount++
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At > all[j].At })
	if len(all) > briefNamed {
		all = all[:briefNamed]
	}
	b.Finished = append(b.Finished, all...)
	for _, n := range ci {
		b.Broken = append(b.Broken, JarvisBriefCI{Project: n.Project, Branch: n.Branch, Workflow: n.Workflow, URL: n.URL, At: n.Since})
	}
	return b
}

// jarvisHandled is what Caprock did on its own in the last 24 hours, from
// what it records of it: the sessions it ended for sitting idle with no tab
// (sessions.idle_ended_at) and the morning summary it sent (the meta row
// morning_last_sent). Newest first. Nothing else it does on its own leaves a
// durable record today (an end when done, a move at a usage limit), so it is
// not listed.
func (s *Server) jarvisHandled(ctx context.Context, now time.Time) ([]JarvisHandled, error) {
	out := []JarvisHandled{}
	from := now.Add(-handledSpan).UnixMilli()
	idle, err := store.IdleEndedSince(ctx, s.d.Store.DB(), from, handledMax)
	if err != nil {
		return out, err
	}
	for _, e := range idle {
		title, _ := describeWith(store.Session{Name: e.Name, Title: e.Title, Prompt: e.Prompt}, func() ([]string, error) { return nil, nil })
		out = append(out, JarvisHandled{Kind: HandledIdleEnd, At: e.IdleEndedAt, SessionID: e.SessionID, Project: e.Project, Title: title, AfterMS: e.IdleEndedAfter})
	}
	if raw, err := s.d.Store.GetMeta(ctx, store.MetaMorningLastSent); err == nil {
		if at, perr := strconv.ParseInt(raw, 10, 64); perr == nil && at >= from && at <= now.UnixMilli() {
			out = append(out, JarvisHandled{Kind: HandledMorning, At: at})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out, nil
}
