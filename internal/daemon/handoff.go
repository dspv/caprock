package daemon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/relay"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// The handoff: what the last session in this repository left behind, given to
// the one now opening.
//
// Claude Code asks its SessionStart hook a question and will take text back;
// this answers with the last substantial thing an agent said in the same
// repository. Nothing is typed into anybody's process — the session asked, and
// this is the reply — so rule 7 is untouched.
//
// Why the *last* passage rather than a search: measured on the owner's own
// database, searching prior prose by the terms of the opening prompt helped in
// 4 of 15 resumed sessions and missed the clearest case of all ("remind me what
// we were looking into last time" — 384 candidate passages, no term overlap, because an
// opening question shares no words with its own answer). Recency answered 12 of
// 19. The cheap thing works better than the clever one here.

const (
	// handoffMaxRunes bounds what is injected. Claude Code documents no limit,
	// and there are reports of a SessionStart reply being silently dropped
	// above some undocumented size, so this is deliberately well short of any
	// plausible cap — and short enough that it costs a returning session a
	// couple of hundred tokens rather than a page of its context window.
	handoffMaxRunes = 1200
	// handoffMinRunes is the floor for a passage worth handing back. "Done." is
	// true and says nothing about where the work stood. The store owns the
	// number: idx_events_handoff, which the status screen's coverage reads,
	// is built at it.
	handoffMinRunes = store.HandoffMinRunes
	// handoffMaxAge is how stale a handoff may be. Beyond a fortnight the last
	// thing said is usually not what you are returning to, and presenting it as
	// context is worse than silence.
	handoffMaxAge = 14 * 24 * time.Hour
)

// handoff answers a SessionStart hook. An empty reply means "say nothing", and
// the session then starts exactly as it does today.
func (d *Daemon) handoff(ctx context.Context, p hookd.Payload) []byte {
	body := d.brainHandoff(ctx, p)
	// Caprock Teams' rules (ADR-120) are their own opt-in, Receive at
	// enrolment, so they reach the agent with Memory off too; and they are
	// given again after /clear and compaction, which lost them.
	switch p.Source {
	case "startup", "clear", "compact":
		if rules := d.teamRules(ctx, p.SessionID, p.Cwd); rules != "" {
			body = joinContext(body, rules)
		}
	}
	// The other live sessions in this checkout, on any subscription, and
	// what they left for this one (ADR-123).
	body = joinContext(d.takeMovedNote(p.SessionID), joinContext(body, d.neighbourStart(ctx, p)))
	if body == "" {
		return nil
	}
	return handoffReply(body)
}

// brainHandoff is 2nd Brain's part of a SessionStart reply; "" says nothing.
func (d *Daemon) brainHandoff(ctx context.Context, p hookd.Payload) string {
	// Switched off is switched off, read here rather than at registration so a
	// change takes effect on the next session rather than the next restart —
	// and under the lock, because the settings endpoint writes this while
	// sessions are opening.
	d.cfgMu.RLock()
	on := d.opt.Config.MemoryOn()
	holdout := d.opt.Config.MemoryHoldoutPct
	d.cfgMu.RUnlock()
	if !on {
		return ""
	}
	// Only a genuinely new session gets the passage. SessionStart also fires
	// on resume, on /clear and after compaction: a resume already has the
	// conversation, and where the previous session left the repository says
	// nothing to one hours into its own work. /clear and compaction did lose
	// the preamble, though, so they get it again (ADR-063, amended
	// 2026-11-28); after compaction the memories come back with it
	// (memoriesAfterCompaction).
	preambleOnly := false
	switch p.Source {
	case "startup":
	case "clear", "compact":
		preambleOnly = true
	default:
		return ""
	}
	// "/", the home directory and a temp directory are nobody's repository:
	// there is nothing of theirs to hand over, so the lookup is not even run.
	if store.NotAProject(p.Cwd) {
		return ""
	}
	project := store.ProjectFromCwd(p.Cwd)
	if project == "" {
		return ""
	}
	// A scheduled job's session (`automation: true` at its spawn) is handed
	// nothing and counted in neither group: it is not a person returning to
	// the repository, and Second Brain never reads it either.
	if auto, err := store.BrainAutomation(ctx, d.store.DB(), p.SessionID); err != nil {
		d.log.Warn("handoff automation lookup failed", "component", "daemon", "err", err)
	} else if auto {
		return ""
	}
	if p.Source == "compact" {
		return joinContext(store.BrainPreamble, d.memoriesAfterCompaction(ctx, p, project))
	}
	if preambleOnly {
		return store.BrainPreamble
	}
	now := d.rec.Now()
	// The passage where the repository was left, when one is recent enough.
	text := ""
	var age time.Duration
	note, err := store.WhereWeLeftOff(ctx, d.store.DB(), project, now.UnixMilli(), handoffMinRunes)
	switch {
	case err == nil:
		age = now.Sub(time.UnixMilli(note.Ts))
		if age <= handoffMaxAge {
			text = relay.Clip(strings.TrimSpace(note.Text), handoffMaxRunes)
		}
	case !errors.Is(err, sql.ErrNoRows):
		d.log.Warn("handoff lookup failed", "component", "daemon", "project", project, "err", err)
	}
	// Second Brain's current decisions and memories go with it, or alone
	// when there is no recent passage — unless the folder is one the user
	// excluded from Second Brain, which is handed the passage only.
	var pick store.BrainHandoffPick
	if !d.brainExcludedFolder(p.Cwd) {
		var err error
		if pick, err = store.BrainHandoff(ctx, d.store.DB(), project); err != nil {
			d.log.Warn("handoff memories lookup failed", "component", "daemon", "project", project, "err", err)
			pick = store.BrainHandoffPick{}
		}
	}
	// The preamble goes to every new session, with history or without: an
	// agent in a repository nobody has worked in can still find what another
	// project decided.
	body := store.BrainPreamble
	if text == "" && pick.Text == "" {
		d.recordHandoffRunes(ctx, p.SessionID, body)
		return body // a repository nobody has worked in is not an error
	}
	// There is something to hand over. Whether it was, is recorded either way,
	// so the sessions that got it can be compared with the ones that could
	// have and did not — the only way to learn whether it helps (see
	// store.HandoffEffect). Held back at random, never by any property of the
	// session, or the two groups would differ for reasons of their own. The
	// holdout governs the passage and the memories, not the preamble: both
	// groups get that, so they still differ by the handoff alone.
	state := store.HandoffServed
	if holdout > 0 && d.holdoutRoll() < holdout {
		state = store.HandoffWithheld
	}
	if err := store.SetHandoff(ctx, d.store.DB(), p.SessionID, state); err != nil {
		d.log.Warn("could not record the handoff", "component", "daemon", "err", err)
	}
	if state == store.HandoffWithheld {
		d.recordHandoffRunes(ctx, p.SessionID, body)
		return body
	}
	if text != "" {
		body += "\n\n" + fmt.Sprintf(
			"Where this repository was left, %s ago (from Caprock's record of the previous session — "+
				"the user has not said this to you, and it may be stale):\n\n%s",
			relay.HumanAge(age), text)
	}
	if pick.Text != "" {
		body += "\n\n" + pick.Text
	}
	d.recordHandoffRunes(ctx, p.SessionID, body)
	if n := pick.Count(); n > 0 {
		// Counted, so the Second Brain screen can say how often agents start
		// with its memories (migration 0058).
		if err := store.SetHandoffBrain(ctx, d.store.DB(), p.SessionID, n); err != nil {
			d.log.Warn("could not record the handoff's memories", "component", "daemon", "err", err)
		}
		// Which memories, so whether the first turn used them can be
		// judged (migration 0100).
		handed := append(slices.Clone(pick.Decisions), pick.Memories...)
		ids := make([]int64, 0, n)
		for _, m := range handed {
			ids = append(ids, m.ID)
		}
		// The old decisions handed are checked against newer ones in the
		// background (brain.Engine.MemoriesUsed); queuing never waits.
		if d.brain != nil {
			d.brain.MemoriesUsed(handed)
		}
		if err := store.InsertBrainInjection(ctx, d.store.DB(), store.BrainInjection{
			SessionID: p.SessionID, Ts: now.UnixMilli(), Kind: store.BrainInjectionHandoff,
			NodeIDs: ids, Terms: []string{}, Runes: utf8.RuneCountInString(pick.Text),
		}); err != nil {
			d.log.Warn("could not record the handoff's memories", "component", "daemon", "err", err)
		}
		// Said on the live socket, so the sidebar can show the memories
		// going into the new session's tab. A held-back session returned
		// above and gets no frame: nothing was handed to it.
		if d.bus != nil {
			d.bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{
				"op": "handoff", "session": p.SessionID, "project": project, "memories": n,
			}})
		}
	}
	return body
}

// memoriesAfterCompaction is what 2nd Brain gives back to a session whose
// context was just compacted (ADR-111, amended 2026-12-27): the repository's
// current decisions and the memories its prompts had brought, which went with
// the rest of the context while recall, keeping each to once per session,
// would never bring them again. From here recall counts anew. "" for a
// session the handoff experiment holds back, a folder excluded from 2nd
// Brain, or when there is nothing to give.
func (d *Daemon) memoriesAfterCompaction(ctx context.Context, p hookd.Payload, project string) string {
	if p.SessionID == "" || d.brainExcludedFolder(p.Cwd) {
		return ""
	}
	db := d.store.DB()
	warn := func(err error) string {
		d.log.Warn("memories after compaction failed", "component", "daemon", "project", project, "err", err)
		return ""
	}
	if state, err := store.SessionHandoffState(ctx, db, p.SessionID); err != nil {
		return warn(err)
	} else if state == store.HandoffWithheld {
		return ""
	}
	var given []store.BrainInjection
	if d.recallOn() {
		var err error
		if given, err = store.BrainInjectionsOf(ctx, db, p.SessionID); err != nil {
			return warn(err)
		}
	}
	pick, terms, err := store.BrainAfterCompaction(ctx, db, project, given)
	if err != nil {
		return warn(err)
	}
	if pick.Text == "" {
		return ""
	}
	back := append(slices.Clone(pick.Decisions), pick.Memories...)
	ids := make([]int64, len(back))
	for i, n := range back {
		ids[i] = n.ID
	}
	if d.brain != nil {
		d.brain.MemoriesUsed(back)
	}
	if err := store.InsertBrainInjection(ctx, db, store.BrainInjection{
		SessionID: p.SessionID, Ts: d.rec.Now().UnixMilli(), Kind: store.BrainInjectionCompact,
		NodeIDs: ids, Terms: terms, Runes: utf8.RuneCountInString(pick.Text),
	}); err != nil {
		d.log.Warn("could not record the memories after compaction", "component", "daemon", "err", err)
	}
	d.recall.forget(p.SessionID)
	return pick.Text
}

// recordHandoffRunes records how long a new session's handoff was, so
// delivery can be measured (migration 0069).
func (d *Daemon) recordHandoffRunes(ctx context.Context, sessionID, body string) {
	if err := store.SetHandoffRunes(ctx, d.store.DB(), sessionID, utf8.RuneCountInString(body)); err != nil {
		d.log.Warn("could not record the handoff's length", "component", "daemon", "err", err)
	}
}

// handoffReply is the SessionStart answer in the shape Claude Code reads.
func handoffReply(body string) []byte {
	reply, err := json.Marshal(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "SessionStart",
			"additionalContext": body,
		},
	})
	if err != nil {
		return nil
	}
	return reply
}

// sessionPreamble is the 2nd Brain preamble every agent's session is given
// one way or another (brainLaunch, startPreamble; ADR-115), while Memory
// between sessions is on. Claude Code gets it from its SessionStart hook.
func (d *Daemon) sessionPreamble() string {
	d.cfgMu.RLock()
	on := d.opt.Config.MemoryOn()
	d.cfgMu.RUnlock()
	if !on {
		return ""
	}
	return store.BrainPreamble
}

// holdoutRoll is a number in [0, 100), behind a field so a test can decide
// which group a session falls in.
func (d *Daemon) holdoutRoll() int {
	if d.roll != nil {
		return d.roll()
	}
	return rand.IntN(100)
}

// memoryStatus is what the status screen shows about the handoff: how many
// repositories it could speak for, and since when.
//
// A feature that acts before anyone types is one nobody can see working. This
// is how a person checks that it can, without opening a session to find out.
func (d *Daemon) memoryStatus(ctx context.Context) (MemoryStatus, error) {
	// A daemon assembled for a test may have no store; status must still answer.
	if d.store == nil || d.rec == nil {
		return MemoryStatus{}, nil
	}
	repos, oldest, err := store.HandoffCoverage(ctx, d.store.DB(),
		d.rec.Now().Add(-handoffMaxAge).UnixMilli(), handoffMinRunes)
	if err != nil {
		return MemoryStatus{}, err
	}
	ms := MemoryStatus{Repos: repos}
	if oldest > 0 {
		ms.Since = time.UnixMilli(oldest).Format("2006-01-02")
	}
	if held, err := store.ProseSince(ctx, d.store.DB()); err == nil && held > 0 {
		ms.Held = time.UnixMilli(held).Format("2006-01-02")
	}
	if s, w, err := store.HandoffEffect(ctx, d.store.DB(), &d.handoffMemo); err == nil && s.Sessions+w.Sessions > 0 {
		ms.Served, ms.Withheld = &s, &w
	}
	return ms, nil
}

// brainHandoffState is whether a new session in the project would be served
// a handoff now, by the rules handoff applies: Memory between sessions on,
// and a passage of the repository's within handoffMaxAge. The holdout is
// reported, not rolled.
func (d *Daemon) brainHandoffState(ctx context.Context, project string) api.BrainHandoffState {
	d.cfgMu.RLock()
	st := api.BrainHandoffState{On: d.opt.Config.MemoryOn(), HoldoutPct: d.opt.Config.MemoryHoldoutPct}
	d.cfgMu.RUnlock()
	now := d.rec.Now()
	if note, err := store.WhereWeLeftOff(ctx, d.store.DB(), project, now.UnixMilli(), handoffMinRunes); err == nil &&
		now.Sub(time.UnixMilli(note.Ts)) <= handoffMaxAge && strings.TrimSpace(note.Text) != "" {
		st.LeftOffAt = note.Ts
	}
	return st
}

// teamRules is the Caprock Teams rules block for a session opening in cwd;
// "" when this computer is not in a team, takes no rules, or the repository
// is excluded (team.ForSession).
func (d *Daemon) teamRules(ctx context.Context, sessionID, cwd string) string {
	if d.team == nil || cwd == "" || d.opt.DataDir == "" {
		return ""
	}
	return team.ForSession(ctx, d.opt.DataDir, sessionID, cwd, store.RepoFromCwd(cwd).Root, team.RealGit())
}

// compareWithTeam asks the user's own reader whether a memory they are about
// to propose repeats, updates or contradicts the team's (brain.CompareTeam).
func (d *Daemon) compareWithTeam(ctx context.Context, memory int64, mine teamapi.Memory, theirs []teamapi.Memory) ([]team.CompareHit, string) {
	if d.brain == nil {
		return nil, brain.RuleOff
	}
	said := func(m teamapi.Memory) brain.Said { return brain.Said{Title: m.Title, Text: m.Text} }
	others := make([]brain.Said, 0, len(theirs))
	for _, m := range theirs {
		others = append(others, said(m))
	}
	found, why := d.brain.CompareTeam(ctx, memory, said(mine), others)
	var out []team.CompareHit
	for _, f := range found {
		out = append(out, team.CompareHit{At: f.At, Class: f.Class, Reason: f.Reason})
	}
	return out, why
}

// joinContext puts two parts of a session's start context together.
func joinContext(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "\n\n" + b
}
