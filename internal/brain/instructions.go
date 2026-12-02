package brain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// A project's instructions drafted by the reader (ADR-122): Caprock's own
// instructions for a project (`defaults.system_prompt`) written or brought
// up to date from what the project's 2nd Brain holds — its current
// decisions and newest memories — next to the repository's own instruction
// files, so nothing they already say is repeated. The draft is written the
// way a rule's is (rule.go): by the reader in use with its model, within the
// same daily limit, recorded as a brain_runs row of its own
// (store.BrainInstructionsSession) and counted in the token line. Nothing is
// ever saved without the user's click: the draft is shown for review.

// InstructionsSystem is the draft's instructions.
const InstructionsSystem = `You keep the short list of instructions Caprock gives every coding-agent session it starts in one developer's project. You are given the current instructions (perhaps none), the repository's own instruction files (CLAUDE.md, AGENTS.md), which the agents already read by themselves, and the project's current decisions and newest memories from the developer's 2nd Brain, each with its #id.
Write the instructions as they should be now: at most 15 lines, each a bullet starting with "- ", imperative, specific to this project — a command to use, a rule the developer decided, a mistake not to repeat. Keep each current instruction that still holds, in its own words; drop or change one only when a newer decision says otherwise. Never repeat what the repository's own files already say, never add generic advice (write tests, keep the code clean, be careful), and never write anything the input does not support. Write in the language the current instructions are written in, else the decisions'. Never repeat a credential, a token, a card number or a bank detail.
In reasons, one short line for each line you added, changed or removed: what, and why, naming its source — a decision's or memory's #id, or the file. No reasons when nothing changes.
Answer only with the JSON asked for.`

// InstructionsSchema is the shape of the draft, for --json-schema.
const InstructionsSchema = `{"type":"object","properties":{"text":{"type":"string"},"reasons":{"type":"array","items":{"type":"string"}}},"required":["text","reasons"]}`

// InstructionsTimeout bounds a draft's call.
const InstructionsTimeout = 3 * time.Minute

// What one draft sends, and keeps, at most. The input is bounded so a draft
// costs about what a read does: the current text, the repository's files and
// the brain's lines each have a share, and the whole prompt is cut at
// InstructionsMaxInput runes.
const (
	// InstructionsDecisions is how many of the project's current decisions,
	// newest first, a draft is shown; InstructionsMemories how many of its
	// newest other memories (findings, ideas, questions).
	InstructionsDecisions = 25
	InstructionsMemories  = 15
	// InstructionsMaxInput caps the whole prompt, in runes.
	InstructionsMaxInput = 30_000
	// InstructionsMaxLines and InstructionsLineRunes cap the draft's text;
	// the instructions ask for 15 lines. InstructionsMaxReasons and
	// InstructionsReasonRunes cap its reasons.
	InstructionsMaxLines    = 20
	InstructionsLineRunes   = 300
	InstructionsMaxReasons  = 20
	InstructionsReasonRunes = 240

	instructionsCurrentRunes  = 6000
	instructionsFileRunes     = 6000
	instructionsFilesRunes    = 12_000
	instructionsDecisionRunes = 300
	instructionsMemoryRunes   = 200
)

// Why a project has no draft: the rule draft's reasons (RuleOff,
// RuleNoReader, RuleLimit, RuleFailed), said the same way.

// InstructionsFile is one of the repository's own instruction files.
type InstructionsFile struct {
	Name string
	Text string
}

// InstructionsInput is what a draft is written from.
type InstructionsInput struct {
	// Project is the project's name in 2nd Brain.
	Project   string
	Current   string
	Files     []InstructionsFile
	Decisions []store.BrainNode
	Memories  []store.BrainNode
}

// InstructionsDraft is a draft of a project's instructions, or none and why.
type InstructionsDraft struct {
	Text string `json:"text"`
	// Reasons say, a line each, what changed and why, naming the source.
	Reasons []string `json:"reasons"`
	// Drafted is true when a reader wrote it; false, Text is empty and Why
	// says why: off, no_reader, limit or failed.
	Drafted bool   `json:"drafted"`
	Why     string `json:"why,omitempty"`
	// Base is the instructions the draft was written against.
	Base string `json:"base"`
	// Auto is set on a draft suggested in the background (ADR-122).
	Auto      bool  `json:"auto,omitempty"`
	DraftedAt int64 `json:"drafted_at,omitempty"`
	// Reader and Model are what wrote it. The tokens and the cost are what
	// the reader reported; Usage is false when it reported none and
	// CostReported when it reported no cost — nothing is estimated.
	Reader       string  `json:"reader,omitempty"`
	Model        string  `json:"model,omitempty"`
	TokensIn     int64   `json:"tokens_in,omitempty"`
	TokensOut    int64   `json:"tokens_out,omitempty"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
	Usage        bool    `json:"usage,omitempty"`
	CostReported bool    `json:"cost_reported,omitempty"`
	// What it was given: how many decisions and memories, which files.
	Decisions int      `json:"decisions"`
	Memories  int      `json:"memories"`
	Files     []string `json:"files,omitempty"`
}

func instructionsNodeLine(n store.BrainNode, kind bool, runes int) string {
	line := fmt.Sprintf("- #%d ", n.ID)
	if kind {
		line += n.Kind + ": "
	}
	line += strings.Join(strings.Fields(n.Title), " ")
	if s := strings.Join(strings.Fields(n.Summary), " "); s != "" && s != n.Title {
		line += " — " + clip(s, runes)
	}
	return line
}

// InstructionsPrompt is what a draft sends: the project, its current
// instructions, the repository's files, then the brain's current decisions
// and newest memories, newest first — at most InstructionsMaxInput runes.
func InstructionsPrompt(in InstructionsInput) string {
	var b strings.Builder
	if in.Project != "" {
		fmt.Fprintf(&b, "Project: %s\n\n", in.Project)
	}
	cur := strings.TrimSpace(in.Current)
	if cur == "" {
		cur = "(none yet)"
	}
	fmt.Fprintf(&b, "Current instructions (Caprock's):\n%s\n\n", clip(cur, instructionsCurrentRunes))
	if len(in.Files) == 0 {
		b.WriteString("The repository's own instruction files: none.\n\n")
	} else {
		b.WriteString("The repository's own instruction files (the agents already read them; do not repeat them):\n")
		left := instructionsFilesRunes
		for _, f := range in.Files {
			if left <= 0 {
				fmt.Fprintf(&b, "--- %s --- (left out: the input is full)\n", f.Name)
				continue
			}
			t := clip(strings.TrimSpace(f.Text), min(instructionsFileRunes, left))
			left -= utf8.RuneCountInString(t)
			fmt.Fprintf(&b, "--- %s ---\n%s\n", f.Name, t)
		}
		b.WriteString("\n")
	}
	if len(in.Decisions) == 0 {
		b.WriteString("Current decisions in 2nd Brain: none.\n")
	} else {
		b.WriteString("Current decisions in 2nd Brain, newest first:\n")
		for _, d := range in.Decisions {
			b.WriteString(instructionsNodeLine(d, false, instructionsDecisionRunes) + "\n")
		}
	}
	if len(in.Memories) > 0 {
		b.WriteString("\nNewest other memories of the project, newest first:\n")
		for _, m := range in.Memories {
			b.WriteString(instructionsNodeLine(m, true, instructionsMemoryRunes) + "\n")
		}
	}
	return clip(b.String(), InstructionsMaxInput)
}

// ParseInstructions reads a draft's answer: the text, redacted, its lines
// trimmed, blank runs folded and clipped to InstructionsMaxLines of at most
// InstructionsLineRunes, and the reasons, redacted, flattened and clipped. An
// answer with no text is an error.
func ParseInstructions(raw json.RawMessage) (text string, reasons []string, err error) {
	var a struct {
		Text    string   `json:"text"`
		Reasons []string `json:"reasons"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", nil, fmt.Errorf("the reader did not answer in the expected shape: %s", clip(string(raw), 200))
	}
	var lines []string
	blank := false
	for _, l := range strings.Split(strings.ReplaceAll(redact.String(a.Text), "\r\n", "\n"), "\n") {
		l = strings.TrimRight(strings.ReplaceAll(l, "\x00", ""), " \t")
		if strings.TrimSpace(l) == "" {
			blank = len(lines) > 0
			continue
		}
		if len(lines) == InstructionsMaxLines {
			break
		}
		if blank {
			lines = append(lines, "")
			blank = false
		}
		lines = append(lines, store.ClipRunes(l, InstructionsLineRunes))
	}
	text = strings.Join(lines, "\n")
	if text == "" {
		return "", nil, fmt.Errorf("the reader wrote no instructions")
	}
	reasons = []string{}
	for _, r := range a.Reasons {
		r = store.ClipRunes(strings.Join(strings.Fields(redact.String(r)), " "), InstructionsReasonRunes)
		if r == "" {
			continue
		}
		if len(reasons) == InstructionsMaxReasons {
			break
		}
		reasons = append(reasons, r)
	}
	return text, reasons, nil
}

// DraftInstructions asks the reader in use for a project's instructions,
// within the daily limit. It never fails: without a draft it says why. The
// call is a brain_runs row of its own (store.BrainInstructionsSession), its
// through_event_id the newest decision it was shown.
func (e *Engine) DraftInstructions(ctx context.Context, in InstructionsInput) InstructionsDraft {
	d := InstructionsDraft{Base: in.Current, Reasons: []string{}, Decisions: len(in.Decisions), Memories: len(in.Memories)}
	for _, f := range in.Files {
		d.Files = append(d.Files, f.Name)
	}
	if !e.Enabled() {
		d.Why = RuleOff
		return d
	}
	if e.capReached(ctx) != "" {
		d.Why = RuleLimit
		return d
	}
	if _, r := e.using(ctx); r == nil {
		d.Why = RuleNoReader
		return d
	}
	ctx, cancel := context.WithTimeout(ctx, InstructionsTimeout)
	defer cancel()
	var newest int64
	for _, n := range in.Decisions {
		newest = max(newest, n.ID)
	}
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainInstructionsSession, ThroughEventID: newest, StartedAt: e.now().UnixMilli()})
	res, err := e.call(ctx, Request{System: InstructionsSystem, Prompt: InstructionsPrompt(in), Schema: InstructionsSchema}, &run)
	var text string
	var reasons []string
	if err == nil {
		text, reasons, err = ParseInstructions(res.JSON)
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
		e.log().Warn("second brain: could not record an instructions draft", "component", "brain", "err", werr)
	}
	if err != nil {
		e.log().Warn("second brain: an instructions draft failed", "component", "brain", "err", err)
		d.Why = RuleFailed
		return d
	}
	d.Text, d.Reasons, d.Drafted, d.DraftedAt = text, reasons, true, run.FinishedAt
	d.Reader, d.Model = run.Reader, run.Model
	if !run.NoUsage {
		d.Usage = true
		d.TokensIn, d.TokensOut = run.TokensIn, run.TokensOut
		if ReportsCost(run.Reader) || (run.Reader == "" && run.CostUSD > 0) {
			d.CostReported, d.CostUSD = true, run.CostUSD
		}
	}
	return d
}
