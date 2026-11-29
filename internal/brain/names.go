package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dspv/caprock/internal/store"
)

// The names backfill (ADR-112, amended 2026-11-29): the memories kept before
// a read named entities are read again, a batch of titles and summaries at a
// time, for the people, products, companies, projects and services they
// name; each is kept and merged as a read's entities are (store
// BrainEntityIndex) and linked to the memories that name it with a mentions
// edge. It runs inside a wake, after the reads, the catch-up and the
// re-tag, and only when all of these hold: the extraction and its own
// switch (Settings → Second Brain → names) are on, it is the local night
// (NamesQuietFrom to NamesQuietTo), no session did anything for IdleAfter,
// and the daily limit has room for a batch on top of what the reads of
// sessions spent on their busiest day of the last week — so a night's
// batches never leave tomorrow's reads short. Its batches are brain_runs
// rows of their own (store.BrainNamesSession), counted toward the limit
// and the spend like a read's; their cursor makes it resume after a
// restart, and it stops once every memory in reach is read.

const (
	// NamesBatch is how many memories one names call sends.
	NamesBatch = 40
	// namesSummaryRunes clips a memory's summary in a names prompt.
	namesSummaryRunes = 300
	// MaxNamesEntities is the most entities one names answer keeps.
	MaxNamesEntities = 30
	// NamesQuietFrom and NamesQuietTo are the local hours the backfill runs
	// between: from 01:00 to before 06:00.
	NamesQuietFrom = 1
	NamesQuietTo   = 6
	// namesReserveDays is how far back the reads' busiest day is looked for.
	namesReserveDays = 7
	// NamesBatchTokens is what one batch is expected to cost, input and
	// output: an estimate, not a measurement — 40 memories of about 110
	// tokens, the instructions and the reader's own framing (OverheadTokens,
	// measured for a read) and an answer of about 1,500. Used only to leave
	// room under the limit before a batch is sent.
	NamesBatchTokens = 10_000
	// namesKnown is how many known names a batch is shown to reuse.
	namesKnown = 8
)

// Why the backfill is not running now, as Names.Waiting says it.
const (
	NamesWaitOff   = "off"   // its switch is off
	NamesWaitNight = "night" // outside the quiet hours
	NamesWaitBusy  = "busy"  // a session did something in the last IdleAfter
	NamesWaitLimit = "limit" // the daily limit has no room left for it
)

// NamesSystem is the names backfill's instructions.
const NamesSystem = `You find names in a developer's saved notes. Each note is given as its id, its project, its kind, its title and the start of its summary; they may be in any language.
List the people, products, companies, projects and services the notes name that someone may later ask about by name; never a programming language, library, framework or common developer tool (React, Go, git, SQLite, Docker, npm), and never the user or the agent themselves. At most 30.
Name: as most often written. Type: person, product, company, project or service. Aliases: its other spellings, the original script and Latin letters both when they differ, short forms. What: one line saying what it is. Notes: the ids, exactly as given, of the notes that name it.
When a known name is listed, use its spelling. A note that names nothing is left out. Answer only with the JSON asked for.`

// NamesSchema is the shape of a names answer, for --json-schema.
const NamesSchema = `{"type":"object","properties":{"entities":{"type":"array","maxItems":30,"items":{"type":"object","properties":{"name":{"type":"string"},"type":{"type":"string","enum":["person","product","company","project","service"]},"aliases":{"type":"array","items":{"type":"string"},"maxItems":6},"what":{"type":"string"},"notes":{"type":"array","items":{"type":"integer"}}},"required":["name","type","notes"]}}},"required":["entities"]}`

// NamedEntity is one entity of a names answer, with the ids of the sent
// memories that name it.
type NamedEntity struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Aliases []string `json:"aliases"`
	What    string   `json:"what"`
	Notes   []int64  `json:"notes"`
}

// NamesPrompt lists the known names a batch may reuse, then its memories,
// one per line: `#id [project] kind: title — summary`.
func NamesPrompt(mems []store.BrainNode, known []store.BrainNode) string {
	var b strings.Builder
	if len(known) > 0 {
		b.WriteString("Known names these notes mention (name, type, other spellings, what it is):\n")
		for _, e := range known {
			fmt.Fprintf(&b, "%s\n", entityLine(e))
		}
		b.WriteString("\n")
	}
	b.WriteString("The notes, one per line (id, project, kind, title, summary):\n")
	for _, m := range mems {
		fmt.Fprintf(&b, "#%d", m.ID)
		if m.Source.Project != "" {
			fmt.Fprintf(&b, " [%s]", m.Source.Project)
		}
		fmt.Fprintf(&b, " %s: %s", m.Kind, strings.Join(strings.Fields(m.Title), " "))
		if s := strings.Join(strings.Fields(m.Summary), " "); s != "" {
			fmt.Fprintf(&b, " — %s", clip(s, namesSummaryRunes))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ParseNames reads a names answer, keeping of each entity's notes only the
// ids the batch sent, and at most MaxNamesEntities entities.
func ParseNames(raw json.RawMessage, sent []store.BrainNode) ([]NamedEntity, error) {
	var a struct {
		Entities []NamedEntity `json:"entities"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("the reader did not answer in the expected shape: %s", clip(string(raw), 200))
	}
	in := make(map[int64]bool, len(sent))
	for _, m := range sent {
		in[m.ID] = true
	}
	out := make([]NamedEntity, 0, len(a.Entities))
	for _, en := range a.Entities {
		if len(out) == MaxNamesEntities {
			break
		}
		notes := en.Notes[:0:0]
		for _, id := range en.Notes {
			if in[id] && !slices.Contains(notes, id) {
				notes = append(notes, id)
			}
		}
		en.Notes = notes
		out = append(out, en)
	}
	return out, nil
}

// Names is the backfill's progress for the status: Done of Total memories
// read for names, Found the entities its batches named, and Waiting why it
// is not running now ("" when it may), one of the NamesWait* values. The
// quiet hours ride along so a screen can say when it runs.
type Names struct {
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Found     int    `json:"found"`
	Waiting   string `json:"waiting,omitempty"`
	QuietFrom int    `json:"quiet_from"`
	QuietTo   int    `json:"quiet_to"`
}

// namesStatus is the backfill's progress; nil when nothing is left to read.
func (e *Engine) namesStatus(ctx context.Context) *Names {
	db := e.Store.DB()
	upto, err := store.BrainNamesUpto(ctx, db)
	if err != nil || upto == 0 {
		return nil
	}
	p, err := store.BrainNamesProgressOf(ctx, db, upto)
	if err != nil || p.Done >= p.Total {
		return nil
	}
	return &Names{Done: p.Done, Total: p.Total, Found: p.Found, Waiting: e.namesWait(ctx), QuietFrom: NamesQuietFrom, QuietTo: NamesQuietTo}
}

// namesWait says why the backfill may not send a batch now, "" when it may.
func (e *Engine) namesWait(ctx context.Context) string {
	if !e.Config().NamesOn() {
		return NamesWaitOff
	}
	now := e.now()
	if h := now.Local().Hour(); h < NamesQuietFrom || h >= NamesQuietTo {
		return NamesWaitNight
	}
	db := e.Store.DB()
	if last, err := store.LastSessionActivity(ctx, db); err != nil || last > now.Add(-IdleAfter).UnixMilli() {
		return NamesWaitBusy
	}
	live, liveReads, err := store.BrainLiveSpendMax(ctx, db, now.UnixMilli(), namesReserveDays)
	if err != nil {
		return NamesWaitLimit
	}
	reader, _ := e.using(ctx)
	if reader == "" || ReportsTokens(reader) {
		if e.spent(ctx)+live+NamesBatchTokens > e.dailyCap() {
			return NamesWaitLimit
		}
		return ""
	}
	if e.noUsageReads(ctx)+liveReads+1 > e.dailyReads() {
		return NamesWaitLimit
	}
	return ""
}

// names makes up to calls names calls, stopping when nothing is left, the
// backfill may not run (namesWait), the extraction is turned off, or a call
// fails. It returns how many calls it made.
func (e *Engine) names(ctx context.Context, calls int) (int, error) {
	made := 0
	for made < calls && ctx.Err() == nil && e.Enabled() {
		if e.namesWait(ctx) != "" {
			return made, nil
		}
		did, more, err := e.namesBatch(ctx)
		if did {
			made++
		}
		if err != nil || !more {
			return made, err
		}
	}
	return made, nil
}

// namesBatch sends the next NamesBatch memories and keeps the names that
// come back. did is true when the reader was called; more is false when
// nothing is left or a failure must be waited out. Failures are retried and
// given up on as the re-tag's are. A memory of a project the user excluded
// is never sent; the cursor moves past it.
func (e *Engine) namesBatch(ctx context.Context) (did, more bool, err error) {
	db := e.Store.DB()
	upto, err := store.BrainNamesUpto(ctx, db)
	if err != nil || upto == 0 {
		return false, false, err
	}
	cur, err := store.BrainNamesCursor(ctx, db)
	if err != nil {
		return false, false, err
	}
	all, err := store.BrainNamesBatch(ctx, db, cur, upto, NamesBatch)
	if err != nil || len(all) == 0 {
		return false, false, err
	}
	excluded := ExcludedProjects(e.Config().Exclude)
	var mems []store.BrainNode
	for _, m := range all {
		if !slices.Contains(excluded, m.Source.Project) {
			mems = append(mems, m)
		}
	}
	started := e.now().UnixMilli()
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainNamesSession, FromEventID: all[0].ID, ThroughEventID: all[len(all)-1].ID,
		StartedAt: started})
	if len(mems) == 0 {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, store.BrainSkipExcluded, started
		_, err := store.InsertBrainRun(ctx, db, run)
		return false, err == nil, err
	}
	n, last, err := store.BrainFailures(ctx, db, store.BrainNamesSession)
	if err != nil {
		return false, false, err
	}
	if n >= MaxFailures {
		run.Status, run.Error, run.FinishedAt = store.BrainRunSkipped, "gave up after repeated failures", started
		_, err := store.InsertBrainRun(ctx, db, run)
		return false, err == nil, err
	}
	if n > 0 && started < last+(retryAfter<<(n-1)).Milliseconds() {
		return false, false, nil
	}
	var text strings.Builder
	for _, m := range mems {
		text.WriteString(m.Title + "\n" + m.Summary + "\n")
	}
	cross, err := store.BrainCrossFor(ctx, db, text.String(), "")
	if err != nil {
		return false, false, err
	}
	known := cross.Entities
	if len(known) > namesKnown {
		known = known[:namesKnown]
	}
	res, callErr := e.call(ctx, Request{System: NamesSystem, Prompt: NamesPrompt(mems, known), Schema: NamesSchema}, &run)
	run.FinishedAt = e.now().UnixMilli()
	var ents []NamedEntity
	if callErr == nil {
		ents, callErr = ParseNames(res.JSON, mems)
	}
	if callErr != nil {
		if ctx.Err() != nil {
			return true, false, ctx.Err()
		}
		run.Status, run.Error = store.BrainRunFailed, clip(callErr.Error(), 500)
		if _, err := store.InsertBrainRun(ctx, db, run); err != nil {
			return true, false, err
		}
		e.setError(callErr.Error())
		e.log().Warn("second brain: a names batch failed", "component", "brain", "err", callErr)
		return true, false, nil
	}
	run.Status = store.BrainRunOK
	err = e.Store.WithTx(ctx, func(q store.Querier) error {
		id, err := store.InsertBrainRun(ctx, q, run)
		if err != nil {
			return err
		}
		found, err := keepNames(ctx, q, id, ents, mems, run.FinishedAt)
		if err != nil {
			return err
		}
		return store.SetBrainRunNodes(ctx, q, id, found)
	})
	if err != nil {
		// Spent, but not stored: recorded failed outside the transaction so
		// the tokens count and the batch waits out the retry (as ask does).
		if ctx.Err() == nil {
			run.Status, run.Error = store.BrainRunFailed, clip("storing the answer: "+err.Error(), 500)
			_, _ = store.InsertBrainRun(ctx, db, run)
		}
		return true, false, err
	}
	e.setError("")
	return true, true, nil
}

// keepNames stores a names answer: each entity found by its name or an
// alias or made (BrainEntityIndex.Keep, as a read's), and a mentions edge
// from every sent memory the answer listed for it or whose title, summary
// or keywords hold one of its names as a whole word. It returns how many
// distinct entities were kept. One the store refuses, on the stop-list or
// of an unknown type is left out.
func keepNames(ctx context.Context, q store.Querier, runID int64, ents []NamedEntity, mems []store.BrainNode, now int64) (int, error) {
	if len(ents) == 0 {
		return 0, nil
	}
	ix, err := store.LoadBrainEntityIndex(ctx, q)
	if err != nil {
		return 0, err
	}
	docs := make([]string, len(mems))
	for i, m := range mems {
		docs[i] = store.FoldSearch(m.Title + "\n" + m.Summary + "\n" + strings.Join(m.Keywords, ", "))
	}
	var kept []int64
	for _, en := range ents {
		en.Type = strings.ToLower(strings.TrimSpace(en.Type))
		if entityStopped(en.Name) {
			continue
		}
		id, _, err := ix.Keep(ctx, q, store.BrainNamedEntity{Name: en.Name, Type: en.Type, Aliases: en.Aliases, What: en.What}, runID, now)
		if errors.Is(err, store.ErrBrainInvalid) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
		names := ix.Names(id)
		for i, m := range mems {
			named := slices.Contains(en.Notes, m.ID)
			for _, n := range names {
				if named {
					break
				}
				named = store.BrainNamesText(docs[i], n)
			}
			if named {
				if err := store.LinkBrain(ctx, q, m.ID, id, store.EdgeMentions, 1, now); err != nil {
					return 0, err
				}
			}
		}
	}
	return len(kept), nil
}
