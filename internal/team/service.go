package team

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"runtime"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

// DefaultTick is how often the daemon looks for new turns to report. A design
// choice, not a measurement: a lead reads Team week daily, and five minutes
// keeps "last report" honest without a request per turn.
const DefaultTick = 5 * time.Minute

// Pages splits a batch into the reports that carry it, at most
// teamapi.MaxBuckets buckets each. `caprock team preview` prints exactly
// these; the Service sends exactly these.
func Pages(s State, b Batch, version string) []teamapi.UsageReport {
	st := StatusOf(s, version)
	var out []teamapi.UsageReport
	for i := 0; i < len(b.Buckets); i += teamapi.MaxBuckets {
		j := min(i+teamapi.MaxBuckets, len(b.Buckets))
		out = append(out, teamapi.UsageReport{Major: teamapi.Major, Minor: teamapi.Minor, Status: st, Buckets: b.Buckets[i:j]})
	}
	if len(out) > 0 {
		out[0].Merges, out[0].Tags = b.Merges, b.Tags
	}
	return out
}

// StatusOf is the machine status sent with enrolment and every report.
func StatusOf(s State, version string) teamapi.Status {
	return teamapi.Status{
		CaprockVersion: version, Major: teamapi.Major, Minor: teamapi.Minor, OS: runtime.GOOS,
		Hidden: s.Hidden(), Excluded: len(s.Exclude), Person: s.Person,
	}
}

// Service sends usage reports while this computer is enrolled with reporting
// on. The daemon starts it only when Enrolled(DataDir) is true.
type Service struct {
	DataDir string
	Store   *store.Store
	Table   *cost.Table
	// LoopK and LoopWindow are the loop detector's settings (config).
	LoopK      int
	LoopWindow time.Duration
	Secret     secret.Store
	Git        Git
	Version    string
	Log        *slog.Logger
	Now        func() time.Time
	Tick       time.Duration
	// NewClient builds the client; tests replace it.
	NewClient func(base, caFile, secret string) (*Client, error)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.New(slog.DiscardHandler)
}

// Run reports every Tick until ctx ends. It returns at once when this computer
// is not enrolled: Teams is inert without an enrolment.
func (s *Service) Run(ctx context.Context) {
	if !Enrolled(s.DataDir) {
		return
	}
	tick := s.Tick
	if tick <= 0 {
		tick = DefaultTick
	}
	first := time.NewTimer(30 * time.Second)
	defer first.Stop()
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-t.C:
		}
		if err := s.Round(ctx); err != nil && !errors.Is(err, errOff) {
			s.log().Warn("Teams: report not sent", "component", "teams", "err", err)
		}
	}
}

var errOff = errors.New("teams: reporting is off")

// Round sends whatever changed since the cursor, page by page, and moves the
// cursor once every page was accepted. The server upserts each bucket, so a
// round cut short is simply sent again.
func (s *Service) Round(ctx context.Context) error {
	st, err := Load(s.DataDir)
	if err != nil {
		if errors.Is(err, ErrNotEnrolled) {
			return errOff
		}
		return err
	}
	if !st.Receive {
		_ = dropRules(s.DataDir)
		_ = dropMemories(s.DataDir)
	}
	waiting := hasPending(s.DataDir)
	if !st.Report && !st.Receive && !waiting {
		return errOff
	}
	sec, err := s.Secret.Get(ctx)
	if err != nil {
		return err
	}
	if sec == "" {
		return s.fail(st, errors.New("the machine secret is missing; run caprock team join again"))
	}
	mk := s.NewClient
	if mk == nil {
		mk = NewClient
	}
	if st.Receive {
		if c, err := mk(st.Server, st.CAFile, sec); err == nil {
			if err := syncRules(ctx, s.DataDir, c); err != nil {
				s.log().Warn("Teams: rules not taken", "component", "teams", "err", err)
			}
			if err := syncMemories(ctx, s.DataDir, c); err != nil {
				s.log().Warn("Teams: memories not taken", "component", "teams", "err", err)
			}
		}
	}
	if waiting {
		if c, err := mk(st.Server, st.CAFile, sec); err == nil {
			if err := syncProposals(ctx, s.DataDir, c); err != nil {
				s.log().Warn("Teams: proposals not read", "component", "teams", "err", err)
			}
		}
	}
	if !st.Report {
		return nil
	}
	g := s.Git
	if g == nil {
		g = RealGit()
	}
	batch, err := Build(ctx, s.Store.DB(), Params{Table: s.Table, Git: g, LoopK: s.LoopK, LoopWindow: s.LoopWindow, Now: s.now()}, st)
	if err != nil {
		return err
	}
	if len(batch.Buckets) > 0 {
		c, err := mk(st.Server, st.CAFile, sec)
		if err != nil {
			return s.fail(st, err)
		}
		pages := Pages(st, batch, s.Version)
		for _, p := range pages {
			if _, err := c.Report(ctx, p); err != nil {
				if IsRevoked(err) {
					st.Report = false
				}
				return s.fail(st, err)
			}
		}
		if b, err := json.MarshalIndent(pages, "", "  "); err == nil {
			_ = config.WriteFileAtomic(filepath.Join(s.DataDir, LastSentFile), append(b, '\n'), 0o600)
		}
		s.log().Info("Teams: report sent", "component", "teams", "buckets", len(batch.Buckets), "pages", len(pages))
	}
	// Re-read before writing: `caprock team` may have changed a switch since.
	cur, err := Load(s.DataDir)
	if err != nil {
		return err
	}
	cur.Cursor = batch.Ceiling
	if len(batch.Buckets) > 0 {
		cur.LastSent = s.now().UnixMilli()
	}
	cur.LastErr = ""
	return Save(s.DataDir, cur)
}

func (s *Service) fail(st State, err error) error {
	cur, lerr := Load(s.DataDir)
	if lerr == nil {
		cur.LastErr = err.Error()
		if !st.Report {
			cur.Report = false
		}
		_ = Save(s.DataDir, cur)
	}
	return err
}
