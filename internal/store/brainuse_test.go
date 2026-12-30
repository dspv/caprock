package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
)

// useFixture is a session with memories brought into it.
type useFixture struct {
	s   *Store
	t   *testing.T
	seq int
	mem []BrainNode
}

const useT0 = int64(1_764_000_000_000)

func newUseFixture(t *testing.T) *useFixture {
	t.Helper()
	f := &useFixture{s: openTest(t), t: t}
	for _, m := range []BrainNode{
		{Kind: BrainDecision, Title: "Keep the LuxRea onboarding voice sample under thirty seconds",
			Summary: "Longer samples time out on the phone.", Keywords: BrainKeywords{"LuxRea", "voice sample", "onboarding timeout"},
			Source: BrainSource{Project: "app-onboard-1"}},
		{Kind: BrainFinding, Title: "LuxRea pricing is per seat", Summary: "Seats are billed monthly through Paddle.",
			Keywords: BrainKeywords{"LuxRea", "pricing", "paddle billing"}, Source: BrainSource{Project: "app-onboard-1"}},
	} {
		f.mem = append(f.mem, mustBrain(t, f.s, m))
	}
	return f
}

func (f *useFixture) session(id, agent string) {
	f.t.Helper()
	if err := UpsertSession(context.Background(), f.s.db, id, SessionPatch{Project: "caprock", Agent: agent, StartedAt: useT0, LastEventAt: useT0, FromHook: true}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *useFixture) event(sid string, src event.Source, kind event.Kind, at int64, tool, payload string) {
	f.t.Helper()
	f.seq++
	ev := &event.Event{SessionID: sid, Source: src, Kind: kind, Tool: tool, Ts: time.UnixMilli(at), Key: fmt.Sprintf("k%d", f.seq), Payload: json.RawMessage(payload)}
	if _, err := InsertEvent(context.Background(), f.s.db, ev); err != nil {
		f.t.Fatal(err)
	}
}

// turn writes one prompt (hook and transcript), the agent's answer, and the
// Stop; it returns the Stop's time.
func (f *useFixture) turn(sid string, at int64, prompt, answer string) int64 {
	f.event(sid, event.SourceHook, event.KindTurnUser, at, "", fmt.Sprintf(`{"prompt":%q}`, prompt))
	f.event(sid, event.SourceTranscript, event.KindTurnAssistant, at+20_000, "", fmt.Sprintf(`{"text":%q}`, answer))
	f.event(sid, event.SourceHook, event.KindAgentStop, at+30_000, "", `{}`)
	return at + 30_000
}

func (f *useFixture) inject(kind string, at int64, ids []int64, terms ...string) {
	f.t.Helper()
	const sid = "s1"
	if terms == nil {
		terms = []string{}
	}
	if err := InsertBrainInjection(context.Background(), f.s.db, BrainInjection{SessionID: sid, Ts: at, Kind: kind, NodeIDs: ids, Terms: terms}); err != nil {
		f.t.Fatal(err)
	}
}

type useRow struct {
	used   *int
	signal string
	ids    []int64
}

func (f *useFixture) verdicts() []useRow {
	f.t.Helper()
	rows, err := f.s.db.Query(`SELECT used, used_signal, used_ids FROM brain_injections ORDER BY id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []useRow
	for rows.Next() {
		var r useRow
		var ids string
		if err := rows.Scan(&r.used, &r.signal, &ids); err != nil {
			f.t.Fatal(err)
		}
		_ = json.Unmarshal([]byte(ids), &r.ids)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestAGetMemoryCallForAnInjectedIDIsUse(t *testing.T) {
	f := newUseFixture(t)
	f.session("s1", "claude")
	at := useT0 + 60_000
	f.event("s1", event.SourceHook, event.KindTurnUser, at, "", `{"prompt":"what do we know about LuxRea?"}`)
	f.inject(BrainInjectionPrompt, at+50, []int64{f.mem[0].ID, f.mem[1].ID}, "luxrea")
	f.event("s1", event.SourceHook, event.KindToolPre, at+5_000, "mcp__caprock__get_memory", fmt.Sprintf(`{"tool_input":{"id":%d}}`, f.mem[1].ID))
	f.event("s1", event.SourceTranscript, event.KindTurnAssistant, at+20_000, "", `{"text":"Here is what I found."}`)
	f.event("s1", event.SourceHook, event.KindAgentStop, at+30_000, "", `{}`)
	n, err := JudgeBrainInjections(context.Background(), f.s.db, at+30_000+brainUseSettle+1, 10)
	if err != nil || n != 1 {
		t.Fatalf("judged %d, %v", n, err)
	}
	v := f.verdicts()[0]
	if v.used == nil || *v.used != 1 || v.signal != BrainUsedGet || !slices.Equal(v.ids, []int64{f.mem[1].ID}) {
		t.Fatalf("verdict %+v", v)
	}
}

// The name the user typed is in every answer about it: never proof.
func TestAnAnswerRepeatingOnlyTheTypedNameIsNotUse(t *testing.T) {
	f := newUseFixture(t)
	f.session("s1", "claude")
	at := useT0 + 60_000
	f.inject(BrainInjectionPrompt, at+50, []int64{f.mem[0].ID, f.mem[1].ID}, "luxrea")
	end := f.turn("s1", at, "tell me about LuxRea pricing", "LuxRea pricing: I have not looked at it yet.")
	if _, err := JudgeBrainInjections(context.Background(), f.s.db, end+brainUseSettle+1, 10); err != nil {
		t.Fatal(err)
	}
	if v := f.verdicts()[0]; v.used == nil || *v.used != 0 || v.signal != "" || len(v.ids) != 0 {
		t.Fatalf("verdict %+v", v)
	}
}

func TestAnAnswerQuotingAMemoryIsUse(t *testing.T) {
	f := newUseFixture(t)
	f.session("s1", "claude")
	at := useT0 + 60_000
	f.inject(BrainInjectionPrompt, at+50, []int64{f.mem[0].ID, f.mem[1].ID}, "luxrea")
	end := f.turn("s1", at, "how long can the LuxRea sample be?", "2nd Brain says to keep the onboarding voice sample under thirty seconds.")
	if _, err := JudgeBrainInjections(context.Background(), f.s.db, end+brainUseSettle+1, 10); err != nil {
		t.Fatal(err)
	}
	if v := f.verdicts()[0]; v.used == nil || *v.used != 1 || v.signal != BrainUsedQuoted || !slices.Equal(v.ids, []int64{f.mem[0].ID}) {
		t.Fatalf("verdict %+v", v)
	}
}

func TestATurnStillRunningIsNotJudged(t *testing.T) {
	f := newUseFixture(t)
	f.session("s1", "claude")
	at := useT0 + 60_000
	f.event("s1", event.SourceHook, event.KindTurnUser, at, "", `{"prompt":"LuxRea?"}`)
	f.inject(BrainInjectionPrompt, at+50, []int64{f.mem[0].ID}, "luxrea")
	ctx := context.Background()
	if n, err := JudgeBrainInjections(ctx, f.s.db, at+10*60_000, 10); err != nil || n != 0 {
		t.Fatalf("judged %d, %v", n, err)
	}
	if v := f.verdicts()[0]; v.used != nil {
		t.Fatalf("judged too early: %+v", v)
	}
	// A turn that never ends is judged on what there is, in the end.
	if n, err := JudgeBrainInjections(ctx, f.s.db, at+brainUseMaxWait+60_000, 10); err != nil || n != 1 {
		t.Fatalf("judged %d, %v", n, err)
	}
	if v := f.verdicts()[0]; v.used == nil || *v.used != 0 {
		t.Fatalf("verdict %+v", v)
	}
}

// A handoff's turn is the session's first: past the first prompt, to the
// first Stop. A search for one of its memories' keywords is use.
func TestAHandoffIsJudgedOnTheFirstTurn(t *testing.T) {
	f := newUseFixture(t)
	f.session("s1", "claude")
	f.inject(BrainInjectionHandoff, useT0, []int64{f.mem[0].ID, f.mem[1].ID})
	at := useT0 + 60_000
	f.event("s1", event.SourceHook, event.KindTurnUser, at, "", `{"prompt":"where were we?"}`)
	f.event("s1", event.SourceHook, event.KindToolPre, at+3_000, "mcp__caprock__search_memories", `{"tool_input":{"query":"paddle billing"}}`)
	f.event("s1", event.SourceTranscript, event.KindTurnAssistant, at+20_000, "", `{"text":"We were on billing."}`)
	end := at + 30_000
	f.event("s1", event.SourceHook, event.KindAgentStop, end, "", `{}`)
	if _, err := JudgeBrainInjections(context.Background(), f.s.db, end+brainUseSettle+1, 10); err != nil {
		t.Fatal(err)
	}
	if v := f.verdicts()[0]; v.used == nil || *v.used != 1 || v.signal != BrainUsedSearch || !slices.Equal(v.ids, []int64{f.mem[1].ID}) {
		t.Fatalf("verdict %+v", v)
	}
	p, h, _, err := BrainUseSince(context.Background(), f.s.db, 0)
	if err != nil || p.Injections != 0 || h.Injections != 1 || h.Judged != 1 || h.Used != 1 || h.Memories != 2 || h.MemoriesUsed != 1 {
		t.Fatalf("counts prompt %+v handoff %+v %v", p, h, err)
	}
	// The handoff's row is no prompt's: it neither counts as one nor
	// blocks a memory from a later prompt.
	if n, _, _ := BrainRecalledSince(context.Background(), f.s.db, 0); n != 0 {
		t.Errorf("prompts %d", n)
	}
	if past, _ := BrainInjectionsOf(context.Background(), f.s.db, "s1"); len(past) != 0 {
		t.Errorf("prompt injections %d", len(past))
	}
}

func TestSessionsCallingCaprockToolsAreCountedPerAgent(t *testing.T) {
	f := newUseFixture(t)
	f.session("c1", "claude")
	f.session("c2", "")
	f.session("x1", "codex")
	f.session("x2", "codex")
	f.event("c1", event.SourceHook, event.KindToolPre, useT0+1, "mcp__caprock__search_memories", `{}`)
	f.event("c1", event.SourceHook, event.KindToolPre, useT0+2, "mcp__caprock__cost", `{}`)
	f.event("c2", event.SourceHook, event.KindToolPre, useT0+3, "mcp__caprock__get_memory", `{}`)
	f.event("x1", event.SourceCodex, event.KindToolPre, useT0+4, "caprock__recent_sessions", `{}`)
	f.event("x2", event.SourceCodex, event.KindToolPre, useT0+5, "exec", `{}`)
	f.event("x2", event.SourceCodex, event.KindToolPre, useT0-10, "caprock__cost", `{}`)
	got, err := BrainMCPSessionsSince(context.Background(), f.s.db, useT0)
	if err != nil {
		t.Fatal(err)
	}
	want := []BrainMCPAgent{{Agent: "claude", Sessions: 2}, {Agent: "codex", Sessions: 1}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestJudgeBrainUseIsConservative(t *testing.T) {
	nodes := map[int64]BrainNode{
		7: {ID: 7, Title: "Keep SQLite in WAL mode for the cache", Keywords: BrainKeywords{"sqlite", "wal mode", "cache"}},
		9: {ID: 9, Title: "Ship the Zenboard beta to Mikita", Keywords: BrainKeywords{"Zenboard", "beta testers", "Mikita"}},
	}
	ids := []int64{7, 9}
	for _, c := range []struct {
		name   string
		turn   BrainUseTurn
		signal string
		used   []int64
	}{
		{"nothing", BrainUseTurn{User: "fix the tests", Answer: "Done, the tests pass."}, "", nil},
		{"cites its id", BrainUseTurn{User: "x", Answer: "As memory #9 says, wait."}, BrainUsedQuoted, []int64{9}},
		{"an id the user typed", BrainUseTurn{User: "open #9", Answer: "#9 is about the beta."}, "", nil},
		{"get_memory for another id", BrainUseTurn{Calls: []BrainUseCall{{Tool: "mcp__caprock__get_memory", Input: `{"id":3}`}}}, "", nil},
		{"get_memory, Codex spelling", BrainUseTurn{Calls: []BrainUseCall{{Tool: "caprock.get_memory", Input: `"{\"id\": \"7\"}"`}}}, BrainUsedGet, []int64{7}},
		{"search by name", BrainUseTurn{Calls: []BrainUseCall{{Tool: "mcp__caprock__search_memories", Input: `{"query":"Zenboard beta"}`}}}, BrainUsedSearch, []int64{9}},
		{"two distinctive words", BrainUseTurn{User: "what about Zenboard?", Answer: "Send the beta testers build to Mikita."}, BrainUsedQuoted, []int64{9}},
		{"common words only", BrainUseTurn{User: "the cache?", Answer: "Keep the cache, mode on."}, "", nil},
	} {
		signal, used := JudgeBrainUse(ids, []string{"zenboard"}, nodes, c.turn)
		if signal != c.signal || !slices.Equal(used, c.used) {
			t.Errorf("%s: %q %v, want %q %v", c.name, signal, used, c.signal, c.used)
		}
	}
}

func TestNamesBackfillReachAndProgress(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if upto, err := BrainNamesUpto(ctx, s.db); err != nil || upto != 0 {
		t.Fatalf("a fresh database has nothing to backfill: %d, %v", upto, err)
	}
	var ids []int64
	for i := range 5 {
		ids = append(ids, mustBrain(t, s, BrainNode{Kind: BrainFinding, Title: fmt.Sprintf("Finding %d about Zenboard", i)}).ID)
	}
	if _, err := s.db.Exec(`UPDATE meta SET v = ? WHERE k = ?`, fmt.Sprint(ids[3]), metaBrainNamesUpto); err != nil {
		t.Fatal(err)
	}
	upto, _ := BrainNamesUpto(ctx, s.db)
	// One already has a mentions edge: a read with entities got there.
	ent, err := EnsureBrainEntity(ctx, s.db, BrainTopic, "Zenboard", BrainSource{}, false, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := LinkBrain(ctx, s.db, ids[1], ent, EdgeMentions, 1, 1); err != nil {
		t.Fatal(err)
	}
	batch, err := BrainNamesBatch(ctx, s.db, 0, upto, 10)
	if err != nil || len(batch) != 3 || batch[0].ID != ids[0] || batch[1].ID != ids[2] {
		t.Fatalf("batch %d %v", len(batch), err)
	}
	p, err := BrainNamesProgressOf(ctx, s.db, upto)
	if err != nil || p.Total != 4 || p.Done != 1 {
		t.Fatalf("progress %+v %v", p, err)
	}
	if _, err := InsertBrainRun(ctx, s.db, BrainRun{SessionID: BrainNamesSession, FromEventID: ids[0], ThroughEventID: ids[2], Status: BrainRunOK, Nodes: 2, StartedAt: 1, FinishedAt: 1}); err != nil {
		t.Fatal(err)
	}
	p, _ = BrainNamesProgressOf(ctx, s.db, upto)
	if p.Done != 3 || p.Found != 2 {
		t.Fatalf("progress %+v", p)
	}
}

func TestLiveSpendMaxLeavesBatchesOut(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	day := int64(24 * 60 * 60 * 1000)
	now := useT0
	for _, r := range []BrainRun{
		{SessionID: "a", TokensIn: 30_000, FinishedAt: now - 1000},
		{SessionID: "b", TokensIn: 50_000, FinishedAt: now - 2*day - 1000},
		{SessionID: "b2", TokensIn: 20_000, FinishedAt: now - 2*day - 2000},
		{SessionID: BrainRetagSession, TokensIn: 900_000, FinishedAt: now - 1000},
		{SessionID: BrainNamesSession, TokensIn: 900_000, FinishedAt: now - 1000},
		{SessionID: "old", TokensIn: 999_000, FinishedAt: now - 8*day},
	} {
		r.Status, r.StartedAt = BrainRunOK, r.FinishedAt
		if _, err := InsertBrainRun(ctx, s.db, r); err != nil {
			t.Fatal(err)
		}
	}
	tokens, _, err := BrainLiveSpendMax(ctx, s.db, now, 7)
	if err != nil || tokens != 70_000 {
		t.Fatalf("tokens %d, %v", tokens, err)
	}
}
