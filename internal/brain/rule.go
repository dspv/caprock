package brain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// A new rule for a conflict (ADR-063, amended 2026-12-01, third): next to
// Keep A, Keep B and Dismiss, the conflict offers Write a new rule — one
// decision that settles the clash and replaces both. Its draft is written
// the way a read is, by the reader in use with its model, within the same
// daily limit, recorded as a brain_runs row of its own
// (store.BrainRuleSession) and counted in the token line. Without a reader,
// past the limit, with the extraction off or when the call fails, there is
// no draft and never a wait: the screen opens an empty editor with both
// decisions quoted. Saving is store.RuleBrainConflict.

// RuleSystem is the draft's instructions.
const RuleSystem = `You settle a clash between two decisions of one developer's project. You are given both — the older and the newer — with their titles and summaries, and one line saying what clashes. Write one new decision that replaces both: a rule an agent can follow without asking, keeping what each got right and saying plainly which way the clash goes, and when, if it depends. When nothing tells which way it goes, follow the newer. Write in the language the decisions are written in.
The title is the rule itself in one line of at most 80 characters. The summary is at most three short sentences, at most 400 characters, with the reason. Never repeat a credential, a card number or a bank detail.
Answer only with the JSON asked for.`

// RuleSchema is the shape of the draft, for --json-schema.
const RuleSchema = `{"type":"object","properties":{"title":{"type":"string"},"summary":{"type":"string"}},"required":["title","summary"]}`

// Why a conflict has no draft.
const (
	// RuleOff: the extraction is off, so nothing is sent to a reader.
	RuleOff = "off"
	// RuleNoReader: no agent to write it with.
	RuleNoReader = "no_reader"
	// RuleLimit: the daily limit is reached.
	RuleLimit = "limit"
	// RuleFailed: the call failed or answered nothing usable.
	RuleFailed = "failed"
)

// RuleTimeout bounds a draft's call: the editor is open meanwhile.
const RuleTimeout = 2 * time.Minute

// ruleSummaryRunes clips each decision's summary in the prompt.
const ruleSummaryRunes = 600

// RuleDraft is what the editor opens with.
type RuleDraft struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// Drafted is true when a reader wrote it; false, Title and Summary are
	// empty and Why says why.
	Drafted bool   `json:"drafted"`
	Why     string `json:"why,omitempty"`
}

func ruleLine(label string, n store.BrainNode) string {
	line := fmt.Sprintf("%s (#%d): %s", label, n.ID, strings.Join(strings.Fields(n.Title), " "))
	if s := strings.Join(strings.Fields(n.Summary), " "); s != "" {
		line += " — " + clip(s, ruleSummaryRunes)
	}
	return line
}

// RulePrompt is what a draft sends: the project, both decisions, older
// first, and what clashes.
func RulePrompt(c store.BrainConflict) string {
	p := newerOf(c.A, c.B)
	var b strings.Builder
	if pr := p.Newer.Source.Project; pr != "" {
		fmt.Fprintf(&b, "Project: %s\n", pr)
	}
	fmt.Fprintf(&b, "%s\n%s\n", ruleLine("Older", p.Older), ruleLine("Newer", p.Newer))
	if r := strings.Join(strings.Fields(c.Reason), " "); r != "" {
		fmt.Fprintf(&b, "What clashes: %s\n", r)
	}
	return b.String()
}

// ParseRule reads a draft's answer: a title and a summary, redacted,
// flattened and clipped to a memory's limits. An answer without a title is
// an error.
func ParseRule(raw json.RawMessage) (title, summary string, err error) {
	var a struct {
		Title   string `json:"title"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", "", fmt.Errorf("the reader did not answer in the expected shape: %s", clip(string(raw), 200))
	}
	title = store.ClipRunes(strings.Join(strings.Fields(redact.String(a.Title)), " "), store.BrainRuleTitleRunes)
	summary = store.ClipRunes(strings.Join(strings.Fields(redact.String(a.Summary)), " "), store.BrainRuleSummaryRunes)
	if title == "" {
		return "", "", fmt.Errorf("the reader wrote no title")
	}
	return title, summary, nil
}

// DraftRule asks the reader in use for a rule that replaces both decisions
// of a conflict, within the daily limit. It never fails: without a draft it
// says why, and the editor opens empty.
func (e *Engine) DraftRule(ctx context.Context, c store.BrainConflict) RuleDraft {
	if !e.Enabled() {
		return RuleDraft{Why: RuleOff}
	}
	if e.capReached(ctx) != "" {
		return RuleDraft{Why: RuleLimit}
	}
	if _, r := e.using(ctx); r == nil {
		return RuleDraft{Why: RuleNoReader}
	}
	ctx, cancel := context.WithTimeout(ctx, RuleTimeout)
	defer cancel()
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainRuleSession, FromEventID: min(c.A.ID, c.B.ID),
		ThroughEventID: max(c.A.ID, c.B.ID), StartedAt: e.now().UnixMilli()})
	res, err := e.call(ctx, Request{System: RuleSystem, Prompt: RulePrompt(c), Schema: RuleSchema}, &run)
	var title, summary string
	if err == nil {
		title, summary, err = ParseRule(res.JSON)
	}
	run.FinishedAt = e.now().UnixMilli()
	run.Status = store.BrainRunOK
	if err != nil {
		run.Status, run.Error = store.BrainRunFailed, clip(err.Error(), 500)
	}
	// Recorded even when the request that asked has gone: the tokens were
	// spent.
	wctx, wcancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer wcancel()
	if _, werr := store.InsertBrainRun(wctx, e.Store.DB(), run); werr != nil {
		e.log().Warn("second brain: could not record a rule's draft", "component", "brain", "err", werr)
	}
	if err != nil {
		e.log().Warn("second brain: a rule's draft failed", "component", "brain", "err", err)
		return RuleDraft{Why: RuleFailed}
	}
	return RuleDraft{Title: title, Summary: summary, Drafted: true}
}
