package team

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

// Controller is the daemon's handle on Teams: it starts the Service when this
// computer joins and stops it when it leaves, without a restart, and answers
// the dashboard's Teams section. On a computer that never joined, Reload
// starts nothing and every other method returns ErrNotEnrolled.
type Controller struct {
	DataDir    string
	Store      *store.Store
	Table      *cost.Table
	Secret     secret.Store
	Version    string
	Log        *slog.Logger
	LoopK      int
	LoopWindow time.Duration
	// Go runs f as a background task the daemon waits for on shutdown.
	Go func(f func())
	// Git and NewClient replace the real ones in tests.
	Git       Git
	NewClient func(base, caFile, secret string) (*Client, error)
	// Compare is the user's own agent asked about the team's memories; nil
	// where there is none.
	Compare Compare

	mu     sync.Mutex
	parent context.Context
	cancel context.CancelFunc
	svc    *Service
	keys   passKeys
}

// Start remembers the daemon's context and starts the Service if this
// computer has joined. Call once at boot.
func (c *Controller) Start(ctx context.Context) {
	c.mu.Lock()
	c.parent = ctx
	c.mu.Unlock()
	_, _ = c.Reload(ctx)
}

// Reload starts or stops the Service to match team.json. It reports whether
// the Service runs afterwards.
func (c *Controller) Reload(_ context.Context) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.parent == nil {
		return false, errors.New("teams: controller not started")
	}
	enrolled := Enrolled(c.DataDir)
	switch {
	case enrolled && c.cancel == nil:
		ctx, cancel := context.WithCancel(c.parent)
		c.cancel = cancel
		c.svc = &Service{DataDir: c.DataDir, Store: c.Store, Table: c.Table, Secret: c.Secret, Git: c.Git,
			Version: c.Version, Log: c.Log, LoopK: c.LoopK, LoopWindow: c.LoopWindow, NewClient: c.NewClient}
		svc := c.svc
		run := func() { svc.Run(ctx) }
		if c.Go != nil {
			c.Go(run)
		} else {
			go run()
		}
		if c.Log != nil {
			c.Log.Info("Teams: reporting started", "component", "teams")
		}
	case !enrolled && c.cancel != nil:
		c.cancel()
		c.cancel, c.svc = nil, nil
		if c.Log != nil {
			c.Log.Info("Teams: stopped; this computer left its team", "component", "teams")
		}
	}
	return c.cancel != nil, nil
}

// Running reports whether the Service runs.
func (c *Controller) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancel != nil
}

// View is what the dashboard shows of the enrolment. No secret.
type View struct {
	Team       string   `json:"team"`
	Server     string   `json:"server"`
	Person     string   `json:"person,omitempty"` // the person code another of the user's computers joins with
	JoinedAt   int64    `json:"joined_at"`
	Report     bool     `json:"report"`
	Receive    bool     `json:"receive"`
	HideEmail  bool     `json:"hide_email"`
	HideBranch bool     `json:"hide_branch"`
	HideDir    bool     `json:"hide_dir"`
	Exclude    []string `json:"exclude"`
	LastSent   int64    `json:"last_sent,omitempty"`
	LastError  string   `json:"last_error,omitempty"`
	Running    bool     `json:"running"`
	Rules      int      `json:"rules"`              // team rules on this computer now
	RulesAt    int64    `json:"rules_at,omitempty"` // when they were last taken, unix ms
	Memories   int      `json:"memories"`           // current team memories on this computer
}

func (c *Controller) view(s State) View {
	ex := s.Exclude
	if ex == nil {
		ex = []string{}
	}
	v := View{Team: s.Team, Server: s.Server, Person: s.Person, JoinedAt: s.JoinedAt, Report: s.Report, Receive: s.Receive,
		HideEmail: s.HideEmail, HideBranch: s.HideBranch, HideDir: s.HideDir, Exclude: ex,
		LastSent: s.LastSent, LastError: s.LastErr, Running: c.Running()}
	if rs, err := LoadRules(c.DataDir); err == nil {
		v.Rules, v.RulesAt = len(rs.Rules), rs.FetchedAt
	}
	if ms, err := LoadMemories(c.DataDir); err == nil {
		v.Memories = len(CurrentMemories(ms.Memories))
	}
	return v
}

// View returns the enrolment, or ErrNotEnrolled.
func (c *Controller) View(_ context.Context) (View, error) {
	s, err := Load(c.DataDir)
	if err != nil {
		return View{}, err
	}
	return c.view(s), nil
}

// Patch changes switches and exclusions; a nil field is left as it is.
type Patch struct {
	Report     *bool     `json:"report,omitempty"`
	Receive    *bool     `json:"receive,omitempty"`
	HideEmail  *bool     `json:"hide_email,omitempty"`
	HideBranch *bool     `json:"hide_branch,omitempty"`
	HideDir    *bool     `json:"hide_dir,omitempty"`
	Exclude    *[]string `json:"exclude,omitempty"`
}

// Apply changes s by p.
func (p Patch) Apply(s *State) {
	set := func(dst *bool, v *bool) {
		if v != nil {
			*dst = *v
		}
	}
	set(&s.Report, p.Report)
	set(&s.Receive, p.Receive)
	set(&s.HideEmail, p.HideEmail)
	set(&s.HideBranch, p.HideBranch)
	set(&s.HideDir, p.HideDir)
	if p.Exclude != nil {
		var ex []string
		for _, e := range *p.Exclude {
			if e = strings.TrimSpace(e); e != "" && !slices.Contains(ex, e) {
				ex = append(ex, e)
			}
		}
		s.Exclude = ex
	}
}

// Patch applies p to the enrolment and returns it.
func (c *Controller) Patch(_ context.Context, p Patch) (View, error) {
	s, err := Load(c.DataDir)
	if err != nil {
		return View{}, err
	}
	p.Apply(&s)
	if err := Save(c.DataDir, s); err != nil {
		return View{}, err
	}
	return c.view(s), nil
}

// Summary says in figures what a batch holds.
type Summary struct {
	Buckets   int      `json:"buckets"`
	Sessions  int      `json:"sessions"`
	Repos     []string `json:"repos"`
	CostUSD   float64  `json:"cost_usd"`
	FirstHour int64    `json:"first_hour,omitempty"` // unix seconds
	LastHour  int64    `json:"last_hour,omitempty"`
	Commits   int      `json:"commits"`
	Loops     int      `json:"loops"`
	Skipped   Skipped  `json:"skipped"`
}

// Summarize sums a batch.
func Summarize(b Batch) Summary {
	sm := Summary{Buckets: len(b.Buckets), Repos: []string{}, Skipped: b.Skipped}
	sessions, repos := map[string]bool{}, map[string]bool{}
	for i, bk := range b.Buckets {
		sessions[bk.SessionID] = true
		if bk.Repo != "" {
			repos[bk.Repo] = true
		}
		if i == 0 || bk.Hour < sm.FirstHour {
			sm.FirstHour = bk.Hour
		}
		sm.LastHour = max(sm.LastHour, bk.Hour)
		sm.CostUSD += bk.CostUSD
		sm.Commits += len(bk.Commits)
		sm.Loops += len(bk.Loops)
	}
	sm.CostUSD = round6(sm.CostUSD)
	sm.Sessions = len(sessions)
	for r := range repos {
		sm.Repos = append(sm.Repos, r)
	}
	sort.Strings(sm.Repos)
	return sm
}

// Preview is the next report: its summary and the exact pages.
type Preview struct {
	Summary Summary               `json:"summary"`
	Pages   []teamapi.UsageReport `json:"pages"`
}

// Preview builds the next report from the database, the way a round would.
func (c *Controller) Preview(ctx context.Context) (Preview, error) {
	s, err := Load(c.DataDir)
	if err != nil {
		return Preview{}, err
	}
	g := c.Git
	if g == nil {
		g = RealGit()
	}
	b, err := Build(ctx, c.Store.DB(), Params{Table: c.Table, Git: g, LoopK: c.LoopK, LoopWindow: c.LoopWindow, Now: time.Now()}, s)
	if err != nil {
		return Preview{}, err
	}
	pages := Pages(s, b, c.Version)
	if pages == nil {
		pages = []teamapi.UsageReport{}
	}
	return Preview{Summary: Summarize(b), Pages: pages}, nil
}

// Leave asks the server to delete this computer's data (unless keepServer),
// forgets the enrolment here and stops the Service. serverErr says why the
// server could not be asked; the local leave happens regardless.
func (c *Controller) Leave(ctx context.Context, keepServer bool) (serverErr error, err error) {
	serverErr, err = Leave(ctx, c.DataDir, c.Secret, keepServer, c.NewClient)
	if err != nil {
		return serverErr, err
	}
	_, err = c.Reload(ctx)
	return serverErr, err
}

// Leave is the leave the CLI and the dashboard share.
func Leave(ctx context.Context, dataDir string, sec secret.Store, keepServer bool, mk func(base, caFile, secret string) (*Client, error)) (serverErr error, err error) {
	st, err := Load(dataDir)
	if err != nil {
		return nil, err
	}
	if !keepServer {
		if mk == nil {
			mk = NewClient
		}
		s, _ := sec.Get(ctx)
		c, cerr := mk(st.Server, st.CAFile, s)
		if cerr == nil {
			cerr = c.Leave(ctx)
		}
		serverErr = cerr
	}
	return serverErr, Forget(ctx, dataDir, sec)
}
