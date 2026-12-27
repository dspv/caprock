package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/relay"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// A daemon with a store and a fixed clock, enough to answer a SessionStart.
func handoffDaemon(t *testing.T, now time.Time) *Daemon {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tb, err := cost.Load("")
	if err != nil {
		t.Fatal(err)
	}
	rec := rollup.New(st, tb, nil, nil)
	rec.Now = func() time.Time { return now }
	return &Daemon{log: quietLog(), store: st, rec: rec}
}

// Put one assistant passage in a repository, said `ago` before now.
func said(t *testing.T, d *Daemon, project, text string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	id := project + at.Format("150405.000")
	if err := store.UpsertSession(ctx, d.store.DB(), id, store.SessionPatch{Project: project}); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"text": text})
	ev := &event.Event{
		SessionID: id, Source: event.SourceTranscript, Kind: event.KindTurnAssistant,
		Key: "k" + id, Ts: at, Payload: payload,
	}
	if _, err := store.InsertEvent(ctx, d.store.DB(), ev); err != nil {
		t.Fatal(err)
	}
}

func contextOf(t *testing.T, reply []byte) string {
	t.Helper()
	if len(reply) == 0 {
		return ""
	}
	var out struct {
		H struct {
			Event string `json:"hookEventName"`
			Ctx   string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(reply, &out); err != nil {
		t.Fatalf("reply is not the shape Claude Code reads: %v (%s)", err, reply)
	}
	if out.H.Event != "SessionStart" {
		t.Fatalf("hookEventName = %q, want SessionStart — Claude Code ignores anything else", out.H.Event)
	}
	return out.H.Ctx
}

// The whole point: a session opening where work already happened is handed what
// was left there. Verified against a live Claude Code session before this was
// written — the shape below is the one it actually reads.
func TestASessionOpeningKnownGroundIsHandedIt(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	said(t, d, "caprock", strings.Repeat("We settled on process liveness rather than a timeout. ", 12), now.Add(-2*time.Hour))

	got := contextOf(t, d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock",
	}))
	if !strings.Contains(got, "process liveness") {
		t.Fatalf("nothing about the last session came back: %q", got)
	}
	// It must be marked as a record rather than something the user said, or the
	// agent will answer it as if it were an instruction.
	if !strings.Contains(got, "the user has not said this to you") {
		t.Errorf("the handoff does not say where it came from: %q", got)
	}
}

// SessionStart also fires on resume, on /clear and after compaction. Only a
// genuinely new session gets the passage: a resume already holds the
// conversation, and where the last session left the repository is old news
// to one compacted hours into its own work. /clear and compaction lost the
// preamble with the rest, so they get it back; a resume and a fork still
// hold it. What compaction gives back of 2nd Brain is
// TestACompactionGivesBackWhatTheSessionWasBrought's.
func TestOnlyAGenuinelyNewSessionIsHandedAnything(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	for _, source := range []string{"resume", "clear", "compact", "fork", ""} {
		d := handoffDaemon(t, now)
		said(t, d, "caprock", strings.Repeat("something substantial was decided here. ", 15), now.Add(-time.Hour))
		got := contextOf(t, d.handoff(context.Background(), hookd.Payload{
			HookEventName: "SessionStart", Source: source, Cwd: "/home/u/caprock",
		}))
		switch source {
		case "clear", "compact":
			if got != store.BrainPreamble {
				t.Errorf("source %q was handed %q; want the preamble alone", source, got)
			}
		default:
			if got != "" {
				t.Errorf("source %q was handed a briefing; only \"startup\" should be", source)
			}
		}
	}
}

// Every new session learns it runs in Caprock and how to search the one
// memory that spans every project — the agent that answered "never heard of
// it" about a product Second Brain held from another project had never been
// told. It comes first, before the passage, and names the tools.
func TestEveryNewSessionGetsThePreamble(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	got := contextOf(t, d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/brand-new",
	}))
	if got != store.BrainPreamble {
		t.Fatalf("a repository with no history: %q", got)
	}
	for _, w := range []string{"search_memories", "get_memory", "search_prose", "every project"} {
		if !strings.Contains(got, w) {
			t.Errorf("the preamble does not say %q", w)
		}
	}
	if n := utf8.RuneCountInString(store.BrainPreamble); n > 600 {
		t.Errorf("the preamble is %d runes; it rides on every session, keep it short", n)
	}
	said(t, d, "caprock", strings.Repeat("We settled on process liveness rather than a timeout. ", 12), now.Add(-time.Hour))
	got = contextOf(t, d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock",
	}))
	if !strings.HasPrefix(got, store.BrainPreamble+"\n\n") || !strings.Contains(got, "process liveness") {
		t.Errorf("the preamble, then the passage: %q", got)
	}
}

// With nothing worth saying about the repository, a session gets the
// preamble alone — and nothing at all without a working directory.
func TestHandoffStaysSilentWhenItHasNothingWorthSaying(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		setup func(d *Daemon)
		cwd   string
	}{
		{
			// A repository nobody has worked in. Silence, not an error.
			name: "no history at all", setup: func(*Daemon) {}, cwd: "/home/u/brand-new",
		},
		{
			// "Done." is true and says nothing about where the work stood.
			name:  "only one-liners",
			setup: func(d *Daemon) { said(t, d, "caprock", "Done.", now.Add(-time.Hour)) },
			cwd:   "/home/u/caprock",
		},
		{
			// Beyond a fortnight the last thing said is usually not what you
			// are returning to, and presenting it as context misleads.
			name: "too old to be context",
			setup: func(d *Daemon) {
				said(t, d, "caprock", strings.Repeat("a decision from another month entirely. ", 15), now.Add(-30*24*time.Hour))
			},
			cwd: "/home/u/caprock",
		},
		{
			// No cwd means no repository, so there is nothing to be about.
			name: "no working directory",
			setup: func(d *Daemon) {
				said(t, d, "caprock", strings.Repeat("plenty to say. ", 40), now.Add(-time.Hour))
			},
			cwd: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := handoffDaemon(t, now)
			tc.setup(d)
			got := contextOf(t, d.handoff(context.Background(), hookd.Payload{
				HookEventName: "SessionStart", Source: "startup", Cwd: tc.cwd,
			}))
			want := store.BrainPreamble
			if tc.cwd == "" {
				want = ""
			}
			if got != want {
				t.Errorf("handed %q, want %q", got, want)
			}
		})
	}
}

// A handoff sits in front of a prompt and costs the session context window, so
// it is bounded — and Claude Code is reported to drop an oversized reply
// silently, which would make a too-long briefing worse than none.
func TestAHandoffIsBounded(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	said(t, d, "caprock", strings.Repeat("a very long conclusion indeed. ", 4000), now.Add(-time.Hour))

	got := contextOf(t, d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock",
	}))
	if n := len([]rune(got)) - utf8.RuneCountInString(store.BrainPreamble); n > handoffMaxRunes+300 { // +300 for the framing sentence
		t.Fatalf("handoff is %d runes; the passage alone is capped at %d", n, handoffMaxRunes)
	}
}

// The newest passage wins, and only from this repository.
func TestTheHandoffIsThisRepositorysMostRecent(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	said(t, d, "caprock", strings.Repeat("the older conclusion here. ", 20), now.Add(-5*time.Hour))
	said(t, d, "caprock", strings.Repeat("the newest conclusion here. ", 20), now.Add(-1*time.Hour))
	said(t, d, "elsewhere", strings.Repeat("a different repository entirely. ", 20), now.Add(-time.Minute))

	got := contextOf(t, d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock",
	}))
	if !strings.Contains(got, "newest conclusion") {
		t.Errorf("did not hand back the most recent passage: %q", got)
	}
	if strings.Contains(got, "different repository") {
		t.Error("handed back another repository's work")
	}
}

// Clipping must never cut a rune in half. Handoffs carry whatever the agent
// wrote — Greek, Japanese, emoji — and invalid UTF-8 in a JSON reply is a
// reply Claude Code drops, which would make the feature fail silently on
// exactly the sessions that had the most to say.
func TestClippingNeverBreaksARune(t *testing.T) {
	for _, name := range []string{"greek", "japanese", "emoji"} {
		var src string
		switch name {
		case "greek":
			src = strings.Repeat("γεια σου κόσμε ", 400)
		case "japanese":
			src = strings.Repeat("日本語のテキスト ", 400)
		case "emoji":
			src = strings.Repeat("🔥 emoji heavy ", 400)
		}
		t.Run(name, func(t *testing.T) {
			got := relay.Clip(src, handoffMaxRunes)
			if !utf8.ValidString(got) {
				t.Fatal("clipping produced invalid UTF-8")
			}
			if n := utf8.RuneCountInString(got); n > handoffMaxRunes+1 {
				t.Fatalf("clipped to %d runes, cap is %d", n, handoffMaxRunes)
			}
		})
	}
}

// Switched off means silent, and it takes effect on the next session rather
// than the next restart.
//
// Vova's objection, and it is a real one: "sometimes context is needed and
// sometimes it isn't". He had been bitten by an assistant that remembered he works in MLOps
// and volunteered it while he was asking about Rust. Memory that arrives
// uninvited is worse than none.
func TestSwitchedOffMeansSilent(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	said(t, d, "caprock", strings.Repeat("plenty worth handing over here. ", 20), now.Add(-time.Hour))
	p := hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock"}

	if len(d.handoff(context.Background(), p)) == 0 {
		t.Fatal("nothing came back with memory on, so this test proves nothing")
	}

	off := false
	d.opt.Config.Memory = &off
	if reply := d.handoff(context.Background(), p); len(reply) > 0 {
		t.Fatalf("spoke while switched off: %s", reply)
	}

	on := true
	d.opt.Config.Memory = &on
	if len(d.handoff(context.Background(), p)) == 0 {
		t.Fatal("stayed silent after being switched back on")
	}
}

// A config written before this feature existed has no such field, and must get
// the feature rather than silently missing it — while a config that says false
// keeps saying false. That is why it is a pointer.
func TestAnOlderConfigGetsTheFeature(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now) // Memory is nil, as an old config decodes
	said(t, d, "caprock", strings.Repeat("something to say. ", 40), now.Add(-time.Hour))
	if len(d.handoff(context.Background(), hookd.Payload{
		HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock",
	})) == 0 {
		t.Fatal("a config with no memory field was treated as off")
	}
}

// With a holdout set, a session that could have had the handoff either gets it
// or is held back as the control — and which one is recorded, because the
// comparison is the only way to learn whether the handoff helps. A session
// with nothing to hand over is in neither group.
func TestTheHoldoutRecordsWhoGotTheHandoffAndWhoDidNot(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	d.opt.Config.MemoryHoldoutPct = 25
	// The sessions here share a folder; what they are told about each other
	// (ADR-123) is not the handoff this test measures.
	off := false
	d.opt.Config.Neighbours = &off
	said(t, d, "caprock", strings.Repeat("We moved the heartbeat into the daemon. ", 15), now.Add(-time.Hour))
	open := func(id string, roll int) []byte {
		t.Helper()
		if err := store.UpsertSession(ctx, d.store.DB(), id, store.SessionPatch{Cwd: "/home/u/caprock", Project: "caprock", StartedAt: now.UnixMilli()}); err != nil {
			t.Fatal(err)
		}
		d.roll = func() int { return roll }
		return d.handoff(ctx, hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock", SessionID: id})
	}
	if got := contextOf(t, open("lucky", 60)); got == "" {
		t.Fatal("a roll above the holdout was not handed anything")
	}
	// The holdout governs the passage and the memories; the preamble goes
	// to both groups, so they still differ by the handoff alone.
	if got := contextOf(t, open("control", 10)); got != store.BrainPreamble {
		t.Fatalf("a roll inside the holdout was handed %q; want the preamble alone", got)
	}
	// Nothing in this folder: no group at all.
	if err := store.UpsertSession(ctx, d.store.DB(), "stranger", store.SessionPatch{Cwd: "/home/u/elsewhere"}); err != nil {
		t.Fatal(err)
	}
	d.handoff(ctx, hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/elsewhere", SessionID: "stranger"})

	// The lucky one edits after two looks and five minutes; the control after
	// four looks and fifteen.
	tool := func(id, name string, at time.Time) {
		t.Helper()
		ev := &event.Event{SessionID: id, Source: event.SourceHook, Kind: event.KindToolPre, Tool: name, Key: id + name + at.String(), Ts: at, Payload: json.RawMessage(`{}`)}
		if _, err := store.InsertEvent(ctx, d.store.DB(), ev); err != nil {
			t.Fatal(err)
		}
	}
	for id, p := range map[string]struct{ looks, mins int }{"lucky": {2, 5}, "control": {4, 15}} {
		for i := 0; i < p.looks; i++ {
			tool(id, "Read", now.Add(time.Duration(i+1)*time.Second))
		}
		tool(id, "Edit", now.Add(time.Duration(p.mins)*time.Minute))
	}
	ms, err := d.memoryStatus(ctx)
	if err != nil || ms.Served == nil || ms.Withheld == nil {
		t.Fatalf("memory status = %+v, %v; want both groups", ms, err)
	}
	if *ms.Served != (store.HandoffGroup{Sessions: 1, Reached: 1, MedianMin: 5, MedianCall: 2}) {
		t.Errorf("served = %+v", *ms.Served)
	}
	if *ms.Withheld != (store.HandoffGroup{Sessions: 1, Reached: 1, MedianMin: 15, MedianCall: 4}) {
		t.Errorf("withheld = %+v", *ms.Withheld)
	}
}

// "/", the home directory and a temp directory are nobody's repository. A
// background `claude` on the owner's Mac opened in "/" every ten minutes, and
// each one ran the lookup — so these get nothing, and run nothing.
func TestNoHandoffOutsideAnyProject(t *testing.T) {
	now := time.Date(2026, 10, 5, 7, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	for _, dir := range []string{"/", home, os.TempDir()} {
		said(t, d, store.ProjectFromCwd(dir), strings.Repeat("What was said here last time. ", 20), now.Add(-time.Hour))
		if reply := d.handoff(context.Background(), hookd.Payload{
			HookEventName: "SessionStart", Source: "startup", Cwd: dir,
		}); len(reply) > 0 {
			t.Errorf("a session opening in %q was handed %.40s", dir, reply)
		}
	}
}

// Second Brain's memories for the repository ride along with a served
// handoff, pinned first, in a budget of their own (ADR-063).
func TestAHandoffCarriesTheRepositorysSecondBrain(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	ctx := context.Background()
	said(t, d, "caprock", strings.Repeat("We settled on process liveness rather than a timeout. ", 12), now.Add(-2*time.Hour))
	start := hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock"}
	if got := contextOf(t, d.handoff(ctx, start)); strings.Contains(got, "2nd Brain for this repository") || strings.Contains(got, "Also kept") {
		t.Fatalf("an empty brain adds nothing: %q", got)
	}
	keep := func(kind, title, project string, pinned bool, at int64) {
		t.Helper()
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: kind, Title: title, Summary: strings.Repeat("why ", 100),
			Source: store.BrainSource{Project: project}, Manual: true, Pinned: pinned}, at); err != nil {
			t.Fatal(err)
		}
	}
	keep("decision", "Keep SQLite in WAL mode", "caprock", true, 1)
	for i := range 8 {
		keep("finding", fmt.Sprintf("Finding %d", i), "caprock", false, int64(10+i))
	}
	keep("idea", "Somebody else's idea", "other", false, 100)
	got := contextOf(t, d.handoff(ctx, start))
	if !strings.Contains(got, "process liveness") || !strings.Contains(got, "2nd Brain for this repository") {
		t.Fatalf("handoff: %q", got)
	}
	_, tail, _ := strings.Cut(got, "2nd Brain for this repository")
	if !regexp.MustCompile(`\n- #\d+ Keep SQLite in WAL mode`).MatchString(tail) || strings.Index(tail, "Keep SQLite") > strings.Index(tail, "Finding 7") {
		t.Errorf("the current decision comes first: %q", tail)
	}
	if strings.Contains(tail, "Somebody else") || strings.Contains(tail, "Finding 0") {
		t.Errorf("another repository's, or past the budget: %q", tail)
	}
	if n := utf8.RuneCountInString(tail); n > store.BrainHandoffDecisionRunes+store.BrainHandoffRunes+300 {
		t.Errorf("%d runes", n)
	}

	// The screen's "What your next session gets" is this pick, and says a
	// handoff would be served: memory on, a passage two hours old.
	pick, err := store.BrainHandoff(ctx, d.store.DB(), "caprock")
	if err != nil || pick.Count() != strings.Count(tail, "\n- ") {
		t.Errorf("the endpoint's pick: %d (%v); the handoff carried %d", pick.Count(), err, strings.Count(tail, "\n- "))
	}
	if st := d.brainHandoffState(ctx, "caprock"); !st.On || st.LeftOffAt != now.Add(-2*time.Hour).UnixMilli() {
		t.Errorf("state: %+v", st)
	}
	if st := d.brainHandoffState(ctx, "nowhere"); st.LeftOffAt != 0 {
		t.Errorf("no passage, nothing served: %+v", st)
	}

	// The session handed them records how many, so the screen can count
	// how often agents start with the brain's memories.
	if err := store.UpsertSession(ctx, d.store.DB(), "s-new", store.SessionPatch{Project: "caprock", StartedAt: now.UnixMilli(), LastEventAt: now.UnixMilli(), FromHook: true}); err != nil {
		t.Fatal(err)
	}
	start.SessionID = "s-new"
	contextOf(t, d.handoff(ctx, start))
	sessions, memories, err := store.BrainHandedSince(ctx, d.store.DB(), now.Add(-time.Hour).UnixMilli())
	if err != nil || sessions != 1 || memories != strings.Count(tail, "\n- ") {
		t.Errorf("handed: %d sessions, %d memories (%v); the tail lists %d", sessions, memories, err, strings.Count(tail, "\n- "))
	}
	// And which, as a handoff injection, so its first turn can be judged.
	var kind, ids string
	if err := d.store.DB().QueryRow(`SELECT kind, node_ids FROM brain_injections WHERE session_id = 's-new'`).Scan(&kind, &ids); err != nil ||
		kind != store.BrainInjectionHandoff || strings.Count(ids, ",")+1 != pick.Count() {
		t.Errorf("injection %q %q (%v), want %d ids", kind, ids, err, pick.Count())
	}
}

// A session handed Second Brain memories is said on the live socket, so the
// sidebar can show them going into its tab; a held-back session, and one
// handed no memories, gets no frame.
func TestAHandoffOfMemoriesIsSaidOnTheLiveSocket(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	d.bus = bus.New()
	sub := d.bus.Subscribe(16)
	defer sub.Unsubscribe()
	said(t, d, "caprock", strings.Repeat("We settled on process liveness rather than a timeout. ", 12), now.Add(-2*time.Hour))
	open := func(id string, roll int) {
		t.Helper()
		d.roll = func() int { return roll }
		d.handoff(ctx, hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock", SessionID: id})
	}
	frames := func() []map[string]any {
		var out []map[string]any
		for len(sub.C) > 0 {
			if f := <-sub.C; f.Type == bus.FrameBrain {
				out = append(out, f.Data.(map[string]any))
			}
		}
		return out
	}
	open("bare", 99)
	if got := frames(); len(got) != 0 {
		t.Fatalf("no memories handed, yet frames: %v", got)
	}
	for i := range 3 {
		if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "finding", Title: fmt.Sprintf("Finding %d", i),
			Source: store.BrainSource{Project: "caprock"}, Manual: true}, int64(10+i)); err != nil {
			t.Fatal(err)
		}
	}
	open("served", 99)
	got := frames()
	if len(got) != 1 || got[0]["op"] != "handoff" || got[0]["session"] != "served" || got[0]["project"] != "caprock" || got[0]["memories"] != 3 {
		t.Fatalf("served: %v", got)
	}
	d.opt.Config.MemoryHoldoutPct = 25
	open("held", 10)
	if got := frames(); len(got) != 0 {
		t.Errorf("a held-back session was said to be handed memories: %v", got)
	}
}

// With no recent passage the memories go alone: current decisions first,
// a superseded one left out, then at most one memory per source session.
// The reply's length is recorded on the session (migration 0069).
func TestAHandoffCarriesDecisionsWithoutAPassage(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	db := d.store.DB()
	add := func(kind, title, session string, at int64) store.BrainNode {
		t.Helper()
		n, _, err := store.InsertBrainNode(ctx, db, store.BrainNode{Kind: kind, Title: title,
			Source: store.BrainSource{Project: "caprock", SessionID: session}}, at)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	old := add("decision", "Premium is five dollars a month", "s-a", 1)
	cur := add("decision", "Premium is thirty dollars a year", "s-b", 2)
	if err := store.BrainSupersede(ctx, db, cur.ID, old.ID, 3); err != nil {
		t.Fatal(err)
	}
	add("finding", "Scout stays read-only", "s-c", 4)
	add("finding", "Scout writes nothing", "s-c", 5)
	add("finding", "Hero says no account", "s-d", 6)
	if err := store.UpsertSession(ctx, db, "s-new", store.SessionPatch{Project: "caprock", StartedAt: now.UnixMilli(), LastEventAt: now.UnixMilli(), FromHook: true}); err != nil {
		t.Fatal(err)
	}
	got := contextOf(t, d.handoff(ctx, hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock", SessionID: "s-new"}))
	if got == "" || strings.Contains(got, "Where this repository was left") {
		t.Fatalf("memories alone: %q", got)
	}
	if !strings.Contains(got, fmt.Sprintf("#%d Premium is thirty dollars a year", cur.ID)) || strings.Contains(got, "five dollars") {
		t.Errorf("current decisions only: %q", got)
	}
	if strings.Index(got, "thirty dollars") > strings.Index(got, "Hero says") {
		t.Errorf("decisions come first: %q", got)
	}
	if strings.Contains(got, "Scout stays read-only") || !strings.Contains(got, "Scout writes nothing") {
		t.Errorf("one memory per source session, the newest: %q", got)
	}
	var runes int
	if err := db.QueryRowContext(ctx, `SELECT handoff_runes FROM sessions WHERE session_id = 's-new'`).Scan(&runes); err != nil || runes != utf8.RuneCountInString(got) {
		t.Errorf("handoff_runes %d (%v), the reply is %d", runes, err, utf8.RuneCountInString(got))
	}
}

// A session started with automation: true is handed nothing at all and
// counted in neither group of the experiment; a session in a folder the user
// excluded from Second Brain is handed the passage but none of its memories.
func TestAutomationAndExcludedFoldersGetNoMemories(t *testing.T) {
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	d := handoffDaemon(t, now)
	ctx := context.Background()
	said(t, d, "caprock", strings.Repeat("We settled on process liveness rather than a timeout. ", 12), now.Add(-2*time.Hour))
	if _, _, err := store.InsertBrainNode(ctx, d.store.DB(), store.BrainNode{Kind: "decision", Title: "Keep SQLite in WAL mode", Summary: "why",
		Source: store.BrainSource{Project: "caprock"}, Manual: true}, 1); err != nil {
		t.Fatal(err)
	}
	start := hookd.Payload{HookEventName: "SessionStart", Source: "startup", Cwd: "/home/u/caprock", SessionID: "s-job"}
	if got := contextOf(t, d.handoff(ctx, start)); !strings.Contains(got, "Keep SQLite") {
		t.Fatalf("a person's session is handed the memories: %q", got)
	}
	if err := store.MarkBrainAutomation(ctx, d.store.DB(), "s-job", now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if reply := d.handoff(ctx, start); len(reply) != 0 {
		t.Fatalf("an automation session is handed nothing: %s", reply)
	}
	if err := store.UpsertSession(ctx, d.store.DB(), "s-job", store.SessionPatch{Project: "caprock", StartedAt: now.UnixMilli(), LastEventAt: now.UnixMilli(), FromHook: true}); err != nil {
		t.Fatal(err)
	}
	if s, w, err := store.HandoffEffect(ctx, d.store.DB(), nil); err != nil || s.Sessions+w.Sessions != 0 {
		t.Errorf("counted in the experiment: %+v %+v %v", s, w, err)
	}

	d.opt.Config.Brain.Exclude = []string{"/home/u/caprock"}
	start.SessionID = "s-person"
	got := contextOf(t, d.handoff(ctx, start))
	if !strings.Contains(got, "process liveness") || strings.Contains(got, "Keep SQLite") {
		t.Fatalf("an excluded folder gets the passage, not the memories: %q", got)
	}
}
