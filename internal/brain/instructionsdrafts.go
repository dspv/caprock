package brain

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// A project's instructions kept current (ADR-122). Draft runs one draft when
// the user asks (Draft / Update on the Project instructions row); Suggest
// runs one in the background after 2nd Brain kept a new decision of a
// project whose Suggest updates switch is on — at most once a SuggestEvery
// per project, and only when the project gained decisions since its
// instructions were last drafted, saved or a suggestion dismissed. Never at
// a session's start: that would slow every start and spend tokens on each.
// Either way the draft waits, one per project, for the user's Save or
// Dismiss; nothing is ever applied by itself.

// SuggestEvery is the least time between two background suggestions for one
// project.
const SuggestEvery = 24 * time.Hour

// instructionsKey is the meta row that holds a project's draft state.
func instructionsKey(id int64) string { return "project_instructions:" + strconv.FormatInt(id, 10) }

// ErrDraftRunning is returned when a project already has a draft being written.
var ErrDraftRunning = errors.New("a draft of this project's instructions is already being written")

// ErrNoProject is returned for a project that is not listed.
var ErrNoProject = errors.New("no such project")

// InstructionsProject is what a draft needs of a listed project.
type InstructionsProject struct {
	ID   int64
	Root string
	// Current is its instructions now (defaults.system_prompt).
	Current string
	// Suggest is its Suggest updates switch (defaults.suggest_instruction_updates).
	Suggest bool
}

// instructionsState is a project's meta row, as JSON.
type instructionsState struct {
	// Pending is the draft waiting for Save or Dismiss.
	Pending *InstructionsDraft `json:"pending,omitempty"`
	// Seen is the newest decision of the project when its instructions were
	// last drafted or saved: a suggestion needs a newer one.
	Seen int64 `json:"seen,omitempty"`
	// SuggestedAt is when a background suggestion last ran, unix ms.
	SuggestedAt int64 `json:"suggested_at,omitempty"`
}

// Instructions keeps the projects' drafts.
type Instructions struct {
	Engine *Engine
	Store  *store.Store
	Log    *slog.Logger
	Now    func() time.Time
	// Project is a listed project by id.
	Project func(id int64) (InstructionsProject, bool)
	// Files reads the repository's own instruction files at a folder.
	Files func(root string) []InstructionsFile
	// Changed is told when a project's draft state changed (a draft started,
	// ended, was dismissed or saved), so its view can be sent again.
	Changed func(id int64)

	// wg holds the background suggestions SuggestLater started (Wait).
	wg sync.WaitGroup

	mu      sync.Mutex
	running map[int64]context.CancelFunc
	// has caches, per project asked about, whether a draft is pending.
	has map[int64]bool
}

func (in *Instructions) now() time.Time {
	if in.Now != nil {
		return in.Now()
	}
	return time.Now()
}

func (in *Instructions) log() *slog.Logger {
	if in.Log != nil {
		return in.Log
	}
	return slog.Default()
}

func (in *Instructions) changed(id int64) {
	if in.Changed != nil {
		in.Changed(id)
	}
}

func (in *Instructions) load(ctx context.Context, id int64) (instructionsState, error) {
	var st instructionsState
	v, err := in.Store.GetMeta(ctx, instructionsKey(id))
	if err != nil || v == "" {
		return st, err
	}
	if err := json.Unmarshal([]byte(v), &st); err != nil {
		return instructionsState{}, nil //nolint:nilerr // a row that does not read is as good as none
	}
	return st, nil
}

func (in *Instructions) save(ctx context.Context, id int64, st instructionsState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := in.Store.SetMeta(ctx, instructionsKey(id), string(b)); err != nil {
		return err
	}
	in.mu.Lock()
	if in.has == nil {
		in.has = map[int64]bool{}
	}
	in.has[id] = st.Pending != nil
	in.mu.Unlock()
	return nil
}

// State is a project's draft state for its view: "drafting" while one is
// written, "ready" while one waits for review, "" otherwise. It reads the
// database once per project, then its cache.
func (in *Instructions) State(id int64) string {
	in.mu.Lock()
	_, running := in.running[id]
	has, known := in.has[id]
	in.mu.Unlock()
	if running {
		return "drafting"
	}
	if !known {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		st, err := in.load(ctx, id)
		cancel()
		if err != nil {
			return ""
		}
		has = st.Pending != nil
		in.mu.Lock()
		if in.has == nil {
			in.has = map[int64]bool{}
		}
		in.has[id] = has
		in.mu.Unlock()
	}
	if has {
		return "ready"
	}
	return ""
}

// Pending is the draft waiting for review, nil when none, and whether one
// is being written now.
func (in *Instructions) Pending(ctx context.Context, id int64) (*InstructionsDraft, bool, error) {
	in.mu.Lock()
	_, running := in.running[id]
	in.mu.Unlock()
	st, err := in.load(ctx, id)
	if err != nil {
		return nil, running, err
	}
	return st.Pending, running, nil
}

// newestDecision is the newest decision's id among decs, 0 with none.
func newestDecision(decs []store.BrainNode) int64 {
	var n int64
	for _, d := range decs {
		n = max(n, d.ID)
	}
	return n
}

// gather is what a draft of p reads: the brain's current decisions and
// newest other memories of its project, and its repository's files.
func (in *Instructions) gather(ctx context.Context, p InstructionsProject) (InstructionsInput, error) {
	input := InstructionsInput{Current: p.Current}
	if in.Files != nil && p.Root != "" {
		input.Files = in.Files(p.Root)
	}
	if p.Root == "" || store.NotAProject(p.Root) {
		return input, nil
	}
	input.Project = store.ProjectFromCwd(p.Root)
	if input.Project == "" {
		return input, nil
	}
	db := in.Store.DB()
	decs, err := store.BrainCurrentDecisions(ctx, db, input.Project, InstructionsDecisions, false)
	if err != nil {
		return input, err
	}
	input.Decisions = decs
	// The newest memories but decisions, which are listed already (current
	// ones) or replaced (the rest).
	recent, err := store.BrainRecentMemories(ctx, db, input.Project, InstructionsMemories*3)
	if err != nil {
		return input, err
	}
	for _, m := range recent {
		if m.Kind == store.BrainDecision {
			continue
		}
		if len(input.Memories) == InstructionsMemories {
			break
		}
		input.Memories = append(input.Memories, m)
	}
	return input, nil
}

// begin marks a draft of id running; false when one already is.
func (in *Instructions) begin(id int64, cancel context.CancelFunc) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	if _, ok := in.running[id]; ok {
		return false
	}
	if in.running == nil {
		in.running = map[int64]context.CancelFunc{}
	}
	in.running[id] = cancel
	return true
}

func (in *Instructions) end(id int64) {
	in.mu.Lock()
	delete(in.running, id)
	in.mu.Unlock()
}

// Draft writes a draft of a project's instructions now, at the user's ask,
// and keeps it as the project's pending draft when the reader wrote one.
// Without a draft it says why (InstructionsDraft.Why) and keeps nothing.
func (in *Instructions) Draft(ctx context.Context, id int64) (InstructionsDraft, error) {
	return in.draft(ctx, id, false)
}

func (in *Instructions) draft(ctx context.Context, id int64, auto bool) (InstructionsDraft, error) {
	p, ok := in.Project(id)
	if !ok {
		return InstructionsDraft{}, ErrNoProject
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !in.begin(id, cancel) {
		return InstructionsDraft{}, ErrDraftRunning
	}
	in.changed(id)
	defer func() {
		in.end(id)
		in.changed(id)
	}()
	input, err := in.gather(ctx, p)
	if err != nil {
		return InstructionsDraft{}, err
	}
	d := in.Engine.DraftInstructions(ctx, input)
	d.Auto = auto
	if !d.Drafted {
		return d, nil
	}
	if ctx.Err() != nil {
		// Cancelled while the reader answered: nothing is kept.
		return InstructionsDraft{}, ctx.Err()
	}
	wctx, wcancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer wcancel()
	st, err := in.load(wctx, id)
	if err != nil {
		return d, err
	}
	st.Seen = max(st.Seen, newestDecision(input.Decisions))
	// A suggestion that changes nothing is not one: no draft waits.
	if !auto || !sameInstructions(d.Text, p.Current) {
		st.Pending = &d
	}
	return d, in.save(wctx, id, st)
}

// sameInstructions compares two texts line by line, blank lines and the
// space around each line aside.
func sameInstructions(a, b string) bool {
	norm := func(s string) string {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	return norm(a) == norm(b)
}

// Suggest is the background suggestion for a project after 2nd Brain kept a
// decision of it: a draft, when its switch is on, no suggestion ran within
// SuggestEvery, and it gained a decision newer than the last draft, save or
// dismiss saw. It says whether a draft was asked for, and why not.
func (in *Instructions) Suggest(ctx context.Context, id int64) (bool, string) {
	p, ok := in.Project(id)
	switch {
	case !ok:
		return false, "no project"
	case !p.Suggest:
		return false, "off"
	case !in.Engine.Enabled():
		return false, "reading off"
	}
	st, err := in.load(ctx, id)
	if err != nil {
		return false, err.Error()
	}
	now := in.now()
	if st.SuggestedAt > 0 && now.Sub(time.UnixMilli(st.SuggestedAt)) < SuggestEvery {
		return false, "suggested within a day"
	}
	input, err := in.gather(ctx, p)
	if err != nil {
		return false, err.Error()
	}
	if newestDecision(input.Decisions) <= st.Seen {
		return false, "no new decisions"
	}
	// Counted from the attempt, so a failing reader is tried once a day.
	st.SuggestedAt = now.UnixMilli()
	if err := in.save(ctx, id, st); err != nil {
		return false, err.Error()
	}
	d, err := in.draft(ctx, id, true)
	if err != nil {
		return true, err.Error()
	}
	if !d.Drafted {
		return true, d.Why
	}
	return true, ""
}

// SuggestLater runs Suggest on a goroutine of its own, under ctx (the
// daemon's), and never blocks: a read that kept a decision calls it.
func (in *Instructions) SuggestLater(ctx context.Context, id int64) {
	in.wg.Add(1)
	go func() {
		defer in.wg.Done()
		if ran, why := in.Suggest(ctx, id); ran && why != "" && ctx.Err() == nil {
			in.log().Info("project instructions: no suggestion written", "component", "brain", "project", id, "why", why)
		}
	}()
}

// Wait blocks until every suggestion SuggestLater started has returned.
func (in *Instructions) Wait() { in.wg.Wait() }

// Dismiss clears a project's pending draft and stops one being written. A
// suggestion comes again only once the project gains a newer decision.
func (in *Instructions) Dismiss(ctx context.Context, id int64) error {
	in.mu.Lock()
	cancel := in.running[id]
	in.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	st, err := in.load(ctx, id)
	if err != nil {
		return err
	}
	if st.Pending == nil {
		return nil
	}
	st.Seen = max(st.Seen, in.newestNow(ctx, id))
	st.Pending = nil
	if err := in.save(ctx, id, st); err != nil {
		return err
	}
	in.changed(id)
	return nil
}

// Saved is told a project's instructions were saved: any pending draft was
// either taken or overtaken, and the decisions so far are seen.
func (in *Instructions) Saved(ctx context.Context, id int64) {
	st, err := in.load(ctx, id)
	if err != nil {
		in.log().Warn("project instructions: reading the draft state failed", "component", "brain", "project", id, "err", err)
		return
	}
	had := st.Pending != nil
	st.Pending = nil
	st.Seen = max(st.Seen, in.newestNow(ctx, id))
	if err := in.save(ctx, id, st); err != nil {
		in.log().Warn("project instructions: saving the draft state failed", "component", "brain", "project", id, "err", err)
		return
	}
	if had {
		in.changed(id)
	}
}

// newestNow is the project's newest current decision now.
func (in *Instructions) newestNow(ctx context.Context, id int64) int64 {
	p, ok := in.Project(id)
	if !ok || p.Root == "" || store.NotAProject(p.Root) {
		return 0
	}
	name := store.ProjectFromCwd(p.Root)
	if name == "" {
		return 0
	}
	decs, err := store.BrainCurrentDecisions(ctx, in.Store.DB(), name, 1, false)
	if err != nil {
		return 0
	}
	return newestDecision(decs)
}
