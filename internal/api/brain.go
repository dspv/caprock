package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/store"
)

// Second Brain (ADR-063; contract in 03-contracts.md § Second Brain): a graph
// of what the user's sessions did, decided and found. Read by every screen
// and every paired device; written on the machine. All of it is free — no
// cap on the memories, and the automatic extraction for anyone who says yes
// (owner decision, 2026-10-14): it runs on the user's own claude.

// brainTextBytes caps what one capture may carry; the node keeps a title and
// a paragraph of it.
const brainTextBytes = 64 << 10

// brainTopicsMax is how many topics one drop may name.
const brainTopicsMax = 8

// BrainStatus is GET /v1/brain/status.
type BrainStatus struct {
	// Memories is how many memories there are; Manual how many were dropped
	// in by hand.
	Notes    int                       `json:"notes"`
	Memories int                       `json:"memories"`
	Manual   int                       `json:"manual"`
	Projects []store.BrainProjectCount `json:"projects"`
	// Auto is the automatic extraction's state, when it is wired.
	Auto any `json:"auto,omitempty"`
	// DBPath is the database the memories live in, resolved from the
	// daemon's data directory (config.DBPath), so the screen's "Where it's
	// kept" names the real file, not a guess per OS. Omitted without one.
	DBPath string `json:"db_path,omitempty"`
}

// BrainAuto is the automatic extraction (internal/brain), wired by the
// daemon. Nil in builds and tests without it.
type BrainAuto interface {
	// Status is its state for GET /v1/brain/status.
	Status(ctx context.Context) any
	// CheckAPI asks the user's own API for one word (ADR-138); nil when it
	// answered.
	CheckAPI(ctx context.Context) error
	// Configure applies PUT /v1/brain/settings and saves it.
	Configure(ctx context.Context, set BrainSettings) error
	// Estimate is what a backfill of the last days would read.
	Estimate(ctx context.Context, days int) (any, error)
	// Backfill asks for the last days to be read.
	Backfill(ctx context.Context, days int) error
	// DailyTokens is the daily limit the reads keep to.
	DailyTokens() int64
	// ExcludedProjects are the project labels of the excluded folders
	// (brain.ExcludedProjects), left out of the graph, search, the handoff
	// and the current decisions unless the project is named.
	ExcludedProjects() []string
	// DraftRule asks the reader for a rule replacing both decisions of a
	// conflict (brain.Engine.DraftRule), within the daily limit; without
	// one it says why. It never fails.
	DraftRule(ctx context.Context, c store.BrainConflict) BrainRuleDraft
	// MemoriesUsed queues the old decisions among nodes about to reach an
	// agent for a conflict check on use (brain.Engine.MemoriesUsed). It
	// never blocks.
	MemoriesUsed(nodes []store.BrainNode)
}

// BrainRuleDraft is POST /v1/brain/conflicts/{id}/draft's draft: a title
// and text the reader wrote (drafted), or none and why — off, no_reader,
// limit or failed — and the editor opens empty with both decisions quoted.
type BrainRuleDraft struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Drafted bool   `json:"drafted"`
	Why     string `json:"why,omitempty"`
}

// brainUsed hands the memories an agent is about to read to the conflict
// check on use; nothing without the extraction wired.
func (s *Server) brainUsed(nodes []store.BrainNode) {
	if s.d.BrainAuto != nil {
		s.d.BrainAuto.MemoriesUsed(nodes)
	}
}

// BrainSettings is PUT /v1/brain/settings; a nil field is left as it is.
type BrainSettings struct {
	Auto        *bool   `json:"auto,omitempty"`
	DailyTokens *int    `json:"daily_tokens,omitempty"`
	Model       *string `json:"model,omitempty"`
	// Exclude replaces the list of folders never read; [] clears it. It is
	// cleaned (brain.CleanExclude) before it is kept.
	Exclude *[]string `json:"exclude,omitempty"`
	// Reader is the agent the reads go through: "auto", "claude", "codex",
	// "cursor" or "gemini" (ADR-103), or "api", the user's own (ADR-138).
	Reader *string `json:"reader,omitempty"`
	// API is the user's own API; its model is Models["api"].
	API *BrainAPISettings `json:"api,omitempty"`
	// Models sets the model per reader other than claude (whose is Model);
	// a key set to "" goes back to that CLI's default. Merged into what is
	// kept: a reader not named is left as it is.
	Models *map[string]string `json:"models,omitempty"`
	// DailyReads caps the calls a rolling day whose agent reports no tokens.
	DailyReads *int `json:"daily_reads,omitempty"`
	// Names turns the names backfill on or off (ADR-112, amended
	// 2026-11-29); on until turned off.
	Names *bool `json:"names,omitempty"`
	// ReadOlder reads the unread sessions older than the recent window too,
	// newest first, within the same daily limit (ADR-063, amended
	// 2026-12-01); off until turned on.
	ReadOlder *bool `json:"read_older,omitempty"`
}

// BrainAPISettings sets the user's own API (ADR-138); a nil field is left as
// it is, except that an address on another host drops the key. URL "" removes
// the address and the key. The key is write-only.
type BrainAPISettings struct {
	URL *string `json:"url,omitempty"`
	Key *string `json:"key,omitempty"`
}

// Limits on the settings: the daily cap a user may choose, the models the
// extraction may ask for (the cheap end; "" is the default), the backfill.
const (
	brainDailyMin    = 20_000
	brainDailyMax    = 5_000_000
	brainBackfillMax = 90
	brainReadsMin    = 4
	brainReadsMax    = 400
)

// brainReaderModel is what a model for a reader other than claude may be:
// one word of letters, digits and . _ : / - (it goes on the CLI's command
// line, through a Windows .cmd shim too), at most 80 bytes.
var brainReaderModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,79}$`)

var brainModels = map[string]bool{"": true, "haiku": true, "sonnet": true}

// handleBrainSettings turns the automatic extraction on or off and sets its
// limits. Nothing reads a session until the user turns it on here.
func (s *Server) handleBrainSettings(w http.ResponseWriter, r *http.Request) {
	if s.d.BrainAuto == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "automatic extraction is not available in this build"})
		return
	}
	var b BrainSettings
	if err := json.NewDecoder(io.LimitReader(r.Body, 128<<10)).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad JSON"})
		return
	}
	if b.DailyTokens != nil && (*b.DailyTokens < brainDailyMin || *b.DailyTokens > brainDailyMax) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("daily_tokens must be between %d and %d", brainDailyMin, brainDailyMax)})
		return
	}
	if b.Model != nil && !brainModels[*b.Model] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model must be haiku or sonnet"})
		return
	}
	if b.Reader != nil && *b.Reader != brain.ReaderAuto && !brain.IsReader(*b.Reader) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reader must be auto, claude, codex, cursor, gemini or api"})
		return
	}
	if b.API != nil {
		if b.API.URL != nil {
			addr, err := brain.CleanAPIURL(*b.API.URL)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			b.API.URL = &addr
		}
		if b.API.Key != nil {
			key := strings.TrimSpace(*b.API.Key)
			if len(key) > 500 || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the API key is one line of letters, digits and signs"})
				return
			}
			b.API.Key = &key
		}
	}
	if b.Models != nil {
		for k, v := range *b.Models {
			if !brain.IsReader(k) || k == brain.ReaderClaude {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "models takes codex, cursor, gemini or api; claude's model is model"})
				return
			}
			if v != "" && !brainReaderModel.MatchString(v) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a model is one word of letters, digits and . _ : / -, at most 80 characters"})
				return
			}
		}
	}
	if b.DailyReads != nil && (*b.DailyReads < brainReadsMin || *b.DailyReads > brainReadsMax) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("daily_reads must be between %d and %d", brainReadsMin, brainReadsMax)})
		return
	}
	if b.Exclude != nil {
		clean, err := brain.CleanExclude(*b.Exclude)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		b.Exclude = &clean
	}
	if err := s.d.BrainAuto.Configure(r.Context(), b); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.d.BrainAuto.Status(r.Context()))
}

// handleBrainAPICheck asks the user's own API for one word, so a wrong
// address, model or key is seen here and not when a session ends.
func (s *Server) handleBrainAPICheck(w http.ResponseWriter, r *http.Request) {
	if s.d.BrainAuto == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "automatic extraction is not available in this build"})
		return
	}
	out := map[string]any{"ok": true}
	if err := s.d.BrainAuto.CheckAPI(r.Context()); err != nil {
		out = map[string]any{"ok": false, "error": err.Error()}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleBrainBackfill estimates, or starts, a read of the last days.
func (s *Server) handleBrainBackfill(w http.ResponseWriter, r *http.Request) {
	if s.d.BrainAuto == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "automatic extraction is not available in this build"})
		return
	}
	var b struct {
		Days   int  `json:"days"`
		DryRun bool `json:"dry_run"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad JSON"})
		return
	}
	if b.Days == 0 {
		b.Days = 30
	}
	if b.Days < 1 || b.Days > brainBackfillMax {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("days must be between 1 and %d", brainBackfillMax)})
		return
	}
	if !b.DryRun {
		if err := s.d.BrainAuto.Backfill(r.Context(), b.Days); err != nil {
			if errors.Is(err, ErrBrainAutoOff) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
				return
			}
			s.fail(w, err)
			return
		}
	}
	est, err := s.d.BrainAuto.Estimate(r.Context(), b.Days)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, est)
}

// ErrBrainAutoOff is a backfill asked for while the automatic extraction is
// off: it reads nothing until the user has said yes to it.
var ErrBrainAutoOff = errors.New("turn on building 2nd Brain automatically first")

func (s *Server) handleBrainGraph(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	f := store.BrainFilter{
		Query:     strings.TrimSpace(qv.Get("q")),
		Project:   strings.TrimSpace(qv.Get("project")),
		Summaries: qv.Get("summaries") == "1",
		Agents:    qv.Get("agents") == "1",
	}
	for _, p := range []struct {
		name string
		dst  *int64
	}{{"since", &f.Since}, {"until", &f.Until}} {
		if v := qv.Get(p.name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				s.failCode(w, http.StatusBadRequest, fmt.Errorf("%s is unix ms", p.name))
				return
			}
			*p.dst = n
		}
	}
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			s.failCode(w, http.StatusBadRequest, errors.New("limit is a positive number"))
			return
		}
		f.Limit = n
	}
	if v := qv.Get("sample"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			s.failCode(w, http.StatusBadRequest, errors.New("sample is a positive number"))
			return
		}
		f.Sample = n
	}
	f.ExcludeProjects = s.brainExcluded()
	g, err := store.ReadBrainGraph(r.Context(), s.d.Store.DB(), f)
	if err != nil {
		s.fail(w, err)
		return
	}
	if f.Agents {
		// search_memories: the decisions it returns are checked on use.
		s.brainUsed(g.Nodes)
	}
	writeJSON(w, http.StatusOK, g)
}

// brainExcluded is the projects of the excluded folders; nil without the
// extraction wired.
func (s *Server) brainExcluded() []string {
	if s.d.BrainAuto == nil {
		return nil
	}
	return s.d.BrainAuto.ExcludedProjects()
}

// brainProjectExcluded reports whether a project's folder is excluded from
// Second Brain, so nothing of it is handed or listed as current.
func (s *Server) brainProjectExcluded(project string) bool {
	return slices.Contains(s.brainExcluded(), project)
}

// brainCountsMaxAge is how long GET /v1/brain/status's memory counts are
// kept while 2nd Brain's version stands (brainCountsCache).
const brainCountsMaxAge = 30 * time.Second

// brainCountsCache keeps GET /v1/brain/status's memory counts by 2nd
// Brain's version (store.BrainVersion), for each of the two answers (with
// and without ?agents=1). Each count walks the memories, and the status is
// asked by the sidebar, the 2nd Brain screen and Settings every few seconds
// while a build runs and on every brain frame (2026-12-12). A vault's agents
// switch moves no version, so a kept count is also at most
// brainCountsMaxAge old.
type brainCountsCache struct {
	mu   sync.Mutex
	kept map[bool]brainCounts
}

type brainCounts struct {
	ver store.BrainVersion
	at  time.Time
	st  BrainStatus
}

// brainStatusCounts is the counts of GET /v1/brain/status: memories,
// manual ones, projects and (without agents) the imported notes.
func (s *Server) brainStatusCounts(ctx context.Context, agents bool) (BrainStatus, error) {
	db := s.d.Store.DB()
	c := &s.brainCounts
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	ver, verErr := store.ReadBrainVersion(ctx, db)
	if k, ok := c.kept[agents]; ok && verErr == nil && k.ver == ver && now.Sub(k.at) < brainCountsMaxAge {
		return k.st, nil
	}
	st := BrainStatus{}
	var err error
	if st.Memories, err = store.CountBrainMemories(ctx, db, false); err != nil {
		return st, err
	}
	if st.Manual, err = store.CountBrainMemories(ctx, db, true); err != nil {
		return st, err
	}
	if st.Projects, err = store.BrainProjects(ctx, db, agents); err != nil {
		return st, err
	}
	if !agents {
		if st.Notes, err = store.CountBrainNotes(ctx, db); err != nil {
			return st, err
		}
	}
	if verErr == nil {
		if c.kept == nil {
			c.kept = map[bool]brainCounts{}
		}
		c.kept[agents] = brainCounts{ver: ver, at: now, st: st}
	}
	return st, nil
}

func (s *Server) handleBrainStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	st, err := s.brainStatusCounts(ctx, r.URL.Query().Get("agents") == "1")
	if err != nil {
		s.fail(w, err)
		return
	}
	if s.d.BrainAuto != nil {
		st.Auto = s.d.BrainAuto.Status(ctx)
	}
	if s.d.DataDir != "" {
		st.DBPath = config.DBPath(s.d.DataDir)
	}
	writeJSON(w, http.StatusOK, st)
}

// BrainHandoffState is whether a new session in a repository would be served
// a handoff, which is what carries Second Brain's memories to it.
type BrainHandoffState struct {
	// On is Settings → Memory between sessions: off, no session is handed
	// anything.
	On bool `json:"on"`
	// LeftOffAt is when the passage a new session would be handed was
	// written, unix ms; 0 when none is recent enough, and then nothing goes.
	LeftOffAt int64 `json:"left_off_at,omitempty"`
	// HoldoutPct is the share of new sessions held back at random to
	// measure whether the handoff helps.
	HoldoutPct int `json:"holdout_pct"`
}

// BrainHandoffView is GET /v1/brain/handoff: the current decisions and the
// memories a new session in the project is handed, picked by the same code
// the SessionStart handoff uses (store.BrainHandoff), and whether one would
// be served now.
type BrainHandoffView struct {
	Project string `json:"project"`
	// Decisions are the current decisions, newest first, handed first.
	Decisions []store.BrainNode `json:"decisions"`
	Memories  []store.BrainNode `json:"memories"`
	// Max is how many memories it may carry; Budget the runes they share.
	// DecisionsMax and DecisionsBudget are the same for the decisions.
	Max             int `json:"max"`
	Budget          int `json:"budget"`
	DecisionsMax    int `json:"decisions_max"`
	DecisionsBudget int `json:"decisions_budget"`
	// Served is BrainHandoffState, when the daemon wires it.
	Served *BrainHandoffState `json:"served,omitempty"`
	// Excluded is set when the project's folder is excluded from Second
	// Brain: a session there is handed nothing, and the lists are empty.
	Excluded bool `json:"excluded,omitempty"`
}

// handleBrainHandoff reads what Second Brain would hand a new session in a
// project. It writes nothing.
func (s *Server) handleBrainHandoff(w http.ResponseWriter, r *http.Request) {
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("project is required"))
		return
	}
	var pick store.BrainHandoffPick
	excluded := s.brainProjectExcluded(project)
	if !excluded {
		var err error
		if pick, err = store.BrainHandoff(r.Context(), s.d.Store.DB(), project); err != nil {
			s.fail(w, err)
			return
		}
	}
	v := BrainHandoffView{Project: project, Decisions: pick.Decisions, Memories: pick.Memories,
		Max: store.BrainHandoffMax, Budget: store.BrainHandoffRunes,
		DecisionsMax: store.BrainHandoffDecisions, DecisionsBudget: store.BrainHandoffDecisionRunes, Excluded: excluded}
	if v.Memories == nil {
		v.Memories = []store.BrainNode{}
	}
	if v.Decisions == nil {
		v.Decisions = []store.BrainNode{}
	}
	if s.d.BrainHandoffState != nil {
		st := s.d.BrainHandoffState(r.Context(), project)
		v.Served = &st
	}
	writeJSON(w, http.StatusOK, v)
}

// BrainDecisionsMax is the most current decisions GET /v1/brain/decisions
// returns.
const BrainDecisionsMax = 100

// handleBrainDecisions is GET /v1/brain/decisions: a project's current
// decisions — the ones no newer memory supersedes — newest first.
func (s *Server) handleBrainDecisions(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	project := strings.TrimSpace(qv.Get("project"))
	if project == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("project is required"))
		return
	}
	limit := 50
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			s.failCode(w, http.StatusBadRequest, errors.New("limit is a positive number"))
			return
		}
		limit = min(n, BrainDecisionsMax)
	}
	decs := []store.BrainNode{}
	if !s.brainProjectExcluded(project) {
		var err error
		if decs, err = store.BrainCurrentDecisions(r.Context(), s.d.Store.DB(), project, limit, qv.Get("agents") == "1"); err != nil {
			s.fail(w, err)
			return
		}
		if qv.Get("agents") == "1" {
			// current_decisions: checked on use.
			s.brainUsed(decs)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": project, "decisions": decs})
}

// handleBrainDictation answers the names the iPhone app's dictation is told
// to expect (03-contracts.md § 2nd Brain, *Names for dictation*): the named
// entities and people, `project`'s first, at most `limit` (40, at most
// 100), none of a project that is never read. A read; it writes nothing.
func (s *Server) handleBrainDictation(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	limit := store.BrainDictationDefault
	if v := qv.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			s.failCode(w, http.StatusBadRequest, errors.New("limit is a positive number"))
			return
		}
		limit = n
	}
	names, err := store.BrainDictationNames(r.Context(), s.d.Store.DB(), strings.TrimSpace(qv.Get("project")), limit, s.brainExcluded())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"names": names})
}

// brainID reads {id}; ok is false once it has answered.
func brainID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": store.ErrBrainNotFound.Error()})
		return 0, false
	}
	return id, true
}

func (s *Server) brainErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrBrainNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": store.ErrBrainNotFound.Error()})
	case errors.Is(err, store.ErrBrainDuplicate):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, store.ErrBrainInvalid):
		// The joined error's second line is the reason.
		msg := err.Error()
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
	default:
		s.fail(w, err)
	}
}

func (s *Server) handleBrainNode(w http.ResponseWriter, r *http.Request) {
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	agents := r.URL.Query().Get("agents") == "1"
	if agents {
		allowed, err := store.BrainAgentNodes(r.Context(), s.d.Store.DB(), []int64{id})
		if err != nil {
			s.fail(w, err)
			return
		}
		if !allowed[id] {
			s.brainErr(w, store.ErrBrainNotFound)
			return
		}
	}
	n, err := store.GetBrainNode(r.Context(), s.d.Store.DB(), id)
	if err != nil {
		s.brainErr(w, err)
		return
	}
	if err := store.BrainNodeConflicts(r.Context(), s.d.Store.DB(), &n); err != nil {
		s.fail(w, err)
		return
	}
	// The whole summary of a memory from an export, when it holds its start.
	body, err := store.ImportBody(r.Context(), s.d.Store.DB(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(body) <= len(n.Summary) {
		body = ""
	}
	links, err := store.BrainNeighbours(r.Context(), s.d.Store.DB(), id, 200)
	if err != nil {
		s.fail(w, err)
		return
	}
	if agents {
		ids := make([]int64, 0, len(links))
		for _, l := range links {
			ids = append(ids, l.Node.ID)
		}
		allowed, err := store.BrainAgentNodes(r.Context(), s.d.Store.DB(), ids)
		if err != nil {
			s.fail(w, err)
			return
		}
		links = slices.DeleteFunc(links, func(l store.BrainLink) bool { return !allowed[l.Node.ID] })
		// get_memory: checked on use.
		s.brainUsed([]store.BrainNode{n})
		writeJSON(w, http.StatusOK, map[string]any{"node": n, "links": links, "body": body})
		return
	}
	sources, err := store.BrainNodeSources(r.Context(), s.d.Store.DB(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(sources) > 0 {
		n.Vault = sources[0].Vault
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": n, "links": links, "sources": sources, "body": body})
}

// brainDrop is POST /v1/brain/nodes.
type brainDrop struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// Text is what was captured: a line typed into the quick capture, or a
	// passage. Title and summary are taken from it when not given.
	Text string `json:"text"`
	// EventID drops an assistant note: its text, session, time and project
	// are read from the record, not trusted from the client.
	EventID   int64    `json:"event_id"`
	SessionID string   `json:"session_id"`
	Project   string   `json:"project"`
	Topics    []string `json:"topics"`
	Pinned    bool     `json:"pinned"`
}

func (s *Server) handleBrainDrop(w http.ResponseWriter, r *http.Request) {
	bad := func(msg string) { writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg}) }
	var b brainDrop
	if err := json.NewDecoder(io.LimitReader(r.Body, brainTextBytes+(16<<10))).Decode(&b); err != nil {
		bad("body is {text | title, summary?, kind?, event_id?, session_id?, project?, topics?}")
		return
	}
	for _, v := range append([]string{b.Text, b.Title, b.Summary, b.Project, b.SessionID}, b.Topics...) {
		if strings.ContainsRune(v, 0) || !utf8.ValidString(v) {
			bad("the text holds a character that cannot be stored")
			return
		}
	}
	if len(b.Text) > brainTextBytes {
		bad(fmt.Sprintf("the text is longer than %d KiB", brainTextBytes>>10))
		return
	}
	if len(b.Topics) > brainTopicsMax {
		bad(fmt.Sprintf("at most %d topics with one memory", brainTopicsMax))
		return
	}
	if b.Kind == "" {
		b.Kind = store.BrainIdea
	}
	if b.Kind == store.BrainNote {
		bad("notes are imported from an Obsidian vault")
		return
	}
	if !store.IsBrainKind(b.Kind) {
		bad("kind is one of " + strings.Join(store.BrainKinds, ", "))
		return
	}
	ctx := r.Context()
	db := s.d.Store.DB()
	n := store.BrainNode{Kind: b.Kind, Title: b.Title, Summary: b.Summary, Manual: true, Pinned: b.Pinned}
	text := b.Text
	switch {
	case b.EventID > 0:
		// The same answer dropped twice is one memory.
		if prev, err := store.BrainNodeByEvent(ctx, db, b.EventID); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"node": prev, "created": false})
			return
		}
		src, noteText, err := store.BrainNoteSource(ctx, db, b.EventID)
		if errors.Is(err, store.ErrBrainNotFound) {
			bad("event_id is not an answer Claude wrote in a session's main thread")
			return
		}
		if err != nil {
			s.fail(w, err)
			return
		}
		n.Source = src
		if strings.TrimSpace(text) == "" {
			text = noteText
		}
	case b.SessionID != "":
		project, err := store.SessionProject(ctx, db, b.SessionID)
		if errors.Is(err, store.ErrBrainNotFound) {
			bad("no such session")
			return
		}
		if err != nil {
			s.fail(w, err)
			return
		}
		n.Source = store.BrainSource{SessionID: b.SessionID, Ts: s.d.Now().UnixMilli(), Project: project}
	}
	if n.Source.Project == "" {
		n.Source.Project = strings.TrimSpace(b.Project)
	}
	if strings.TrimSpace(n.Title) == "" {
		n.Title, n.Summary = brainTitleSummary(text, n.Summary)
	} else if strings.TrimSpace(n.Summary) == "" && strings.TrimSpace(text) != "" {
		_, n.Summary = brainTitleSummary(text, "")
	}
	if strings.TrimSpace(n.Title) == "" {
		bad("there is nothing to keep: give text or a title")
		return
	}
	now := s.d.Now().UnixMilli()
	var out store.BrainNode
	var created bool
	err := s.d.Store.WithTx(ctx, func(q store.Querier) error {
		var err error
		out, created, err = store.InsertBrainNode(ctx, q, n, now)
		if err != nil {
			return err
		}
		// A memory hangs off its project and its topics, so the graph clusters
		// by them from the first drop.
		if store.IsBrainEntity(out.Kind) {
			return nil
		}
		if out.Source.Project != "" {
			pid, err := store.EnsureBrainEntity(ctx, q, store.BrainProject, out.Source.Project, store.BrainSource{}, false, 0, now)
			if err != nil {
				return err
			}
			if err := store.LinkBrain(ctx, q, out.ID, pid, store.EdgePartOf, 1, now); err != nil {
				return err
			}
		}
		for _, t := range b.Topics {
			if store.NormTitle(t) == "" {
				continue
			}
			tid, err := store.EnsureBrainEntity(ctx, q, store.BrainTopic, t, store.BrainSource{}, true, 0, now)
			if err != nil {
				return err
			}
			if err := store.LinkBrain(ctx, q, out.ID, tid, store.EdgePartOf, 1, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.brainErr(w, err)
		return
	}
	if created {
		s.publishBrain(out, "added")
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": out, "created": created})
}

func (s *Server) handlePatchBrainNode(w http.ResponseWriter, r *http.Request) {
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	var p store.BrainPatch
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {kind?, title?, summary?, pinned?}"})
		return
	}
	n, err := store.UpdateBrainNode(r.Context(), s.d.Store.DB(), id, p, s.d.Now().UnixMilli())
	if err != nil {
		s.brainErr(w, err)
		return
	}
	s.publishBrain(n, "changed")
	writeJSON(w, http.StatusOK, map[string]any{"node": n})
}

func (s *Server) handleDeleteBrainNode(w http.ResponseWriter, r *http.Request) {
	id, ok := brainID(w, r)
	if !ok {
		return
	}
	n, err := store.GetBrainNode(r.Context(), s.d.Store.DB(), id)
	if err != nil {
		s.brainErr(w, err)
		return
	}
	if n.Kind == store.BrainNote {
		s.brainErr(w, errors.Join(store.ErrBrainInvalid, errors.New("delete the source note in Obsidian or remove its vault import")))
		return
	}
	if err := store.DeleteBrainNode(r.Context(), s.d.Store.DB(), id); err != nil {
		s.brainErr(w, err)
		return
	}
	s.publishBrain(store.BrainNode{ID: id}, "deleted")
	w.WriteHeader(http.StatusNoContent)
}

// brainLinkBody is POST and DELETE /v1/brain/links.
type brainLinkBody struct {
	From int64  `json:"from"`
	To   int64  `json:"to"`
	Kind string `json:"kind"`
}

func (s *Server) handleBrainLink(w http.ResponseWriter, r *http.Request) {
	var b brainLinkBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&b); err != nil || b.From <= 0 || b.To <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is {from, to, kind?}"})
		return
	}
	if b.From == b.To {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a memory cannot be linked to itself"})
		return
	}
	explicitKind := b.Kind != ""
	if b.Kind == "" {
		b.Kind = store.EdgeRelates
	}
	ctx := r.Context()
	db := s.d.Store.DB()
	for _, id := range []int64{b.From, b.To} {
		if _, err := store.GetBrainNode(ctx, db, id); err != nil {
			s.brainErr(w, err)
			return
		}
	}
	switch {
	case r.Method == http.MethodDelete && explicitKind:
		// One edge of one kind, from → to: undoing a wrong supersedes
		// leaves the two memories otherwise linked.
		if err := store.UnlinkBrainKind(ctx, db, b.From, b.To, b.Kind); err != nil {
			s.brainErr(w, err)
			return
		}
		s.publishBrain(store.BrainNode{ID: b.To}, "changed")
	case r.Method == http.MethodDelete:
		if err := store.UnlinkBrain(ctx, db, b.From, b.To); err != nil {
			s.fail(w, err)
			return
		}
	default:
		if err := s.d.Store.WithTx(ctx, func(q store.Querier) error {
			if b.Kind == store.EdgeSupersedes {
				return store.BrainSupersede(ctx, q, b.From, b.To, s.d.Now().UnixMilli())
			}
			return store.LinkBrain(ctx, q, b.From, b.To, b.Kind, 1, s.d.Now().UnixMilli())
		}); err != nil {
			s.brainErr(w, err)
			return
		}
	}
	s.publishBrain(store.BrainNode{ID: b.From}, "changed")
	w.WriteHeader(http.StatusNoContent)
}

// publishBrain tells live screens the graph changed.
func (s *Server) publishBrain(n store.BrainNode, op string) {
	if s.d.Bus == nil {
		return
	}
	data := map[string]any{"id": n.ID, "op": op}
	if op != "deleted" {
		data["kind"], data["title"] = n.Kind, n.Title
	}
	if op == "added" {
		n.Source.AddToFrame(data)
	}
	s.d.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: data})
}

var (
	mdLead   = regexp.MustCompile(`^(?:#{1,6}\s+|[-*+]\s+|>\s*|\d+[.)]\s+)+`)
	mdInline = strings.NewReplacer("**", "", "__", "", "`", "")
)

// brainTitleSummary makes a title and a summary from captured text: the
// first line that says something, without its Markdown, as the title; the
// whole passage, flattened to one paragraph, as the summary unless one was
// given — and none when the title already says all of it.
func brainTitleSummary(text, summary string) (string, string) {
	var title string
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(mdInline.Replace(mdLead.ReplaceAllString(strings.TrimSpace(l), "")))
		if l == "" || strings.Trim(l, "-=|:*_ ") == "" {
			continue
		}
		if title == "" {
			title = headline(l)
		}
		lines = append(lines, l)
	}
	if strings.TrimSpace(summary) != "" {
		return title, summary
	}
	flat := strings.Join(lines, " ")
	if utf8.RuneCountInString(flat) <= store.BrainTitleRunes && len(lines) <= 1 {
		return title, ""
	}
	return title, flat
}

// headline shortens a first line that is longer than a title: to its first
// sentence when that fits, else at the last word that fits, so a title never
// ends mid-word.
func headline(l string) string {
	r := []rune(l)
	if len(r) <= store.BrainTitleRunes {
		return l
	}
	for i := 12; i < store.BrainTitleRunes && i+1 < len(r); i++ {
		if (r[i] == '.' || r[i] == '!' || r[i] == '?' || r[i] == ';') && r[i+1] == ' ' {
			if r[i] == '?' || r[i] == '!' {
				return string(r[:i+1])
			}
			return string(r[:i])
		}
	}
	cut := store.BrainTitleRunes - 1
	for i := cut; i > store.BrainTitleRunes/2; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(r[:cut]), " ,;:-") + "…"
}
