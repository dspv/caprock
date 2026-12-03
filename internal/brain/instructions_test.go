package brain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// instrWorld is one listed project, a folder with a CLAUDE.md, its 2nd
// Brain and the drafts kept for it, on the env's clock.
type instrWorld struct {
	e       *env
	in      *Instructions
	p       InstructionsProject
	name    string
	answer  string
	fail    error
	asked   []Request
	changed int
}

func newInstrWorld(t *testing.T) *instrWorld {
	t.Helper()
	w := &instrWorld{answer: `{"text":"- Use make test, never go test alone.\n- Answer in English.","reasons":["Added make test — decision #1"]}`}
	w.e = newEnv(t, func(r Request) (Result, error) {
		w.asked = append(w.asked, r)
		return Result{JSON: []byte(w.answer), TokensIn: 900, TokensOut: 60, CostUSD: 0.002, UsageReported: true}, w.fail
	})
	root := filepath.Join(t.TempDir(), "acme-api")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	w.p = InstructionsProject{ID: 7, Root: root, Current: "- Answer in English."}
	w.name = store.ProjectFromCwd(root)
	if w.name == "" {
		t.Fatalf("no brain project for %s", root)
	}
	w.in = &Instructions{
		Engine: w.e.eng, Store: w.e.st, Now: func() time.Time { return w.e.now },
		Project: func(id int64) (InstructionsProject, bool) { return w.p, id == w.p.ID },
		Files: func(string) []InstructionsFile {
			return []InstructionsFile{{Name: "CLAUDE.md", Text: "Run make check before a push."}}
		},
		Changed: func(int64) { w.changed++ },
	}
	return w
}

// decision keeps a current decision of the project, a second later.
func (w *instrWorld) decision(t *testing.T, title string) store.BrainNode {
	t.Helper()
	w.e.now = w.e.now.Add(time.Second)
	n, _, err := store.InsertBrainNode(context.Background(), w.e.st.DB(), store.BrainNode{Kind: store.BrainDecision, Title: title,
		Summary: title + ".", Source: store.BrainSource{Project: w.name}}, w.e.now.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func instrRuns(t *testing.T, e *env) (n int, tokens int64) {
	t.Helper()
	if err := e.st.DB().QueryRow(`SELECT COUNT(*), COALESCE(SUM(tokens_in + tokens_out), 0) FROM brain_runs WHERE session_id = ?`,
		store.BrainInstructionsSession).Scan(&n, &tokens); err != nil {
		t.Fatal(err)
	}
	return n, tokens
}

// A draft asked for is written by the reader in use from the current text,
// the repository's own files and the project's current decisions and other
// memories; it comes back with its reasons and what the reader reported,
// waits for review as the project's pending draft, and its call is a
// brain_runs row of its own counted toward the daily limit.
func TestInstructionsAreDraftedByTheReader(t *testing.T) {
	ctx := context.Background()
	w := newInstrWorld(t)
	dec := w.decision(t, "Use make test, never go test alone")
	w.e.now = w.e.now.Add(time.Second)
	if _, _, err := store.InsertBrainNode(ctx, w.e.st.DB(), store.BrainNode{Kind: store.BrainFinding, Title: "The e2e suite needs one worker",
		Source: store.BrainSource{Project: w.name}}, w.e.now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	d, err := w.in.Draft(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Drafted || d.Why != "" || !strings.HasPrefix(d.Text, "- Use make test") || len(d.Reasons) != 1 || d.Auto {
		t.Fatalf("draft %+v", d)
	}
	if d.Base != "- Answer in English." || d.Decisions != 1 || d.Memories != 1 || len(d.Files) != 1 {
		t.Errorf("what it was given: %+v", d)
	}
	if !d.Usage || d.TokensIn != 900 || d.TokensOut != 60 || !d.CostReported || d.CostUSD != 0.002 || d.Reader != ReaderClaude {
		t.Errorf("usage: %+v", d)
	}
	if len(w.asked) != 1 {
		t.Fatalf("%d calls", len(w.asked))
	}
	got := w.asked[0]
	if got.System != InstructionsSystem || got.Schema != InstructionsSchema {
		t.Errorf("not the instructions' system prompt")
	}
	for _, want := range []string{"Project: " + w.name, "- Answer in English.", "--- CLAUDE.md ---\nRun make check before a push.",
		"#" + strconv.FormatInt(dec.ID, 10) + " Use make test, never go test alone", "finding: The e2e suite needs one worker"} {
		if !strings.Contains(got.Prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, got.Prompt)
		}
	}
	if n, tokens := instrRuns(t, w.e); n != 1 || tokens != 960 {
		t.Errorf("recorded %d runs, %d tokens", n, tokens)
	}
	if w.e.eng.spent(ctx) != 960 {
		t.Errorf("the draft is not counted toward the limit: %d", w.e.eng.spent(ctx))
	}
	p, running, err := w.in.Pending(ctx, 7)
	if err != nil || running || p == nil || p.Text != d.Text {
		t.Fatalf("pending %+v running %v err %v", p, running, err)
	}
	if s := w.in.State(7); s != "ready" {
		t.Errorf("state %q", s)
	}
	if w.changed < 2 {
		t.Errorf("the view was not told: %d", w.changed)
	}
	if _, err := w.in.Draft(ctx, 99); !errors.Is(err, ErrNoProject) {
		t.Errorf("unknown project: %v", err)
	}
}

// Without a reader, past the limit, with reading off or when the call fails,
// there is no draft, it says why, and nothing waits for review.
func TestWithoutADraftNothingWaits(t *testing.T) {
	ctx := context.Background()
	w := newInstrWorld(t)
	w.decision(t, "Use make test")
	w.fail = errors.New("not logged in")
	if d, err := w.in.Draft(ctx, 7); err != nil || d.Drafted || d.Why != RuleFailed {
		t.Errorf("failed call: %+v %v", d, err)
	}
	w.fail, w.answer = nil, `{"text":"   ","reasons":[]}`
	if d, _ := w.in.Draft(ctx, 7); d.Drafted || d.Why != RuleFailed {
		t.Errorf("no text: %+v", d)
	}
	w.e.eng.ClaudeFound = func() bool { return false }
	if d, _ := w.in.Draft(ctx, 7); d.Drafted || d.Why != RuleNoReader {
		t.Errorf("no reader: %+v", d)
	}
	w.e.eng.ClaudeFound = nil
	off := false
	w.e.cfg.Auto = &off
	if d, _ := w.in.Draft(ctx, 7); d.Drafted || d.Why != RuleOff {
		t.Errorf("off: %+v", d)
	}
	if p, _, _ := w.in.Pending(ctx, 7); p != nil {
		t.Errorf("a draft waits: %+v", p)
	}
	if s := w.in.State(7); s != "" {
		t.Errorf("state %q", s)
	}
}

// The answer is held to its shape: text required, lines trimmed, blank runs
// folded, at most InstructionsMaxLines of InstructionsLineRunes; reasons
// flattened, blanks dropped, at most InstructionsMaxReasons.
func TestParseInstructions(t *testing.T) {
	if _, _, err := ParseInstructions([]byte(`not json`)); err == nil {
		t.Error("not JSON was taken")
	}
	if _, _, err := ParseInstructions([]byte(`{"text":"\n \n","reasons":["x"]}`)); err == nil {
		t.Error("no text was taken")
	}
	text, reasons, err := ParseInstructions([]byte(`{"text":"\n\n- One.  \n\n\n- Two.\n","reasons":["  Added\n two ", "", "Kept one"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if text != "- One.\n\n- Two." {
		t.Errorf("text %q", text)
	}
	if len(reasons) != 2 || reasons[0] != "Added two" {
		t.Errorf("reasons %q", reasons)
	}
	long := strings.Repeat("- line\\n", 40) + "- " + strings.Repeat("é", 400)
	text, _, err = ParseInstructions([]byte(`{"text":"` + long + `","reasons":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(strings.Split(text, "\n")); n != InstructionsMaxLines {
		t.Errorf("%d lines kept", n)
	}
	_, reasons, _ = ParseInstructions([]byte(`{"text":"- a","reasons":[` + strings.TrimSuffix(strings.Repeat(`"r",`, 30), ",") + `]}`))
	if len(reasons) != InstructionsMaxReasons {
		t.Errorf("%d reasons kept", len(reasons))
	}
	_, reasons, _ = ParseInstructions([]byte(`{"text":"- a"}`))
	if reasons == nil {
		t.Error("reasons is null, want []")
	}
}

// The prompt is bounded: a huge repository file is cut, and the whole stays
// within InstructionsMaxInput.
func TestInstructionsPromptIsBounded(t *testing.T) {
	in := InstructionsInput{Project: "acme", Current: strings.Repeat("x", 50_000),
		Files: []InstructionsFile{{Name: "CLAUDE.md", Text: strings.Repeat("y", 50_000)}, {Name: "AGENTS.md", Text: strings.Repeat("z", 50_000)}}}
	for i := 0; i < 200; i++ {
		in.Decisions = append(in.Decisions, store.BrainNode{ID: int64(i + 1), Kind: store.BrainDecision, Title: "t", Summary: strings.Repeat("s", 1000)})
	}
	p := InstructionsPrompt(in)
	if n := len([]rune(p)); n > InstructionsMaxInput+1 {
		t.Errorf("prompt is %d runes", n)
	}
	if !strings.Contains(InstructionsPrompt(InstructionsInput{}), "(none yet)") {
		t.Error("no instructions is not said")
	}
}

// A suggestion runs after a decision is kept only when the project's switch
// is on, no suggestion ran within SuggestEvery, and the project gained a
// decision since its instructions were last drafted, saved or a suggestion
// dismissed; one that changes nothing leaves nothing to review.
func TestSuggestionsAreGated(t *testing.T) {
	ctx := context.Background()
	w := newInstrWorld(t)
	w.decision(t, "Use make test")

	if ran, why := w.in.Suggest(ctx, 7); ran || why != "off" {
		t.Fatalf("switch off: %v %q", ran, why)
	}
	w.p.Suggest = true
	if ran, why := w.in.Suggest(ctx, 7); !ran || why != "" {
		t.Fatalf("first suggestion: %v %q", ran, why)
	}
	p, _, _ := w.in.Pending(ctx, 7)
	if p == nil || !p.Auto {
		t.Fatalf("pending %+v", p)
	}

	// A new decision within the day waits for the day to pass.
	w.decision(t, "Commit with Conventional Commits")
	w.e.now = w.e.now.Add(23 * time.Hour)
	if ran, why := w.in.Suggest(ctx, 7); ran || why != "suggested within a day" {
		t.Errorf("within a day: %v %q", ran, why)
	}
	w.e.now = w.e.now.Add(2 * time.Hour)
	if ran, why := w.in.Suggest(ctx, 7); !ran || why != "" {
		t.Errorf("after a day with a new decision: %v %q", ran, why)
	}

	// Dismissed, it comes back only with a newer decision.
	if err := w.in.Dismiss(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := w.in.Pending(ctx, 7); p != nil {
		t.Errorf("still pending after dismiss: %+v", p)
	}
	w.e.now = w.e.now.Add(25 * time.Hour)
	if ran, why := w.in.Suggest(ctx, 7); ran || why != "no new decisions" {
		t.Errorf("no new decision: %v %q", ran, why)
	}
	calls := len(w.asked)

	// Saved by hand: the decisions so far are seen, the pending one is gone.
	w.decision(t, "Never edit CHANGELOG.md")
	w.in.Saved(ctx, 7)
	if ran, why := w.in.Suggest(ctx, 7); ran || why != "no new decisions" {
		t.Errorf("after a save: %v %q", ran, why)
	}
	if len(w.asked) != calls {
		t.Errorf("a gated suggestion called the reader")
	}

	// A suggestion identical to the current text leaves nothing to review.
	w.decision(t, "Answer in English")
	w.answer = `{"text":"- Answer in English.","reasons":[]}`
	if ran, why := w.in.Suggest(ctx, 7); !ran || why != "" {
		t.Errorf("same text: %v %q", ran, why)
	}
	if p, _, _ := w.in.Pending(ctx, 7); p != nil {
		t.Errorf("an unchanged suggestion waits: %+v", p)
	}
}

// A read that kept a decision tells DecisionKept the session's folder; one
// that kept only findings does not.
func TestAReadThatKeepsADecisionAsksForASuggestion(t *testing.T) {
	ctx := context.Background()
	kind := "finding"
	e := newEnv(t, func(Request) (Result, error) {
		return Result{Memories: []Memory{{Kind: kind, Title: "Errors are kept as a " + kind, Summary: "Decided.", Topics: []string{"api"}}},
			UsageReported: true}, nil
	})
	var told []string
	e.eng.DecisionKept = func(cwd string) { told = append(told, cwd) }
	for i, k := range []string{"finding", "decision"} {
		kind = k
		id := "s" + strconv.Itoa(i)
		e.session(t, id, "acme-api", 20*time.Minute, [2]string{"How do errors work?", long})
		if err := store.UpsertSession(ctx, e.st.DB(), id, store.SessionPatch{Cwd: "/work/acme-api", LastEventAt: e.now.Add(-20 * time.Minute).UnixMilli()}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.eng.Wake(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(told) != 1 || told[0] != "/work/acme-api" {
		var n int
		_ = e.st.DB().QueryRow(`SELECT COUNT(*) FROM brain_nodes WHERE kind = 'decision'`).Scan(&n)
		t.Errorf("told %q (%d reads, %d decisions kept)", told, len(e.reqs), n)
	}
}

// A draft of a project whose draft is already being written is refused,
// and Dismiss stops the one running.
func TestOneDraftAtATime(t *testing.T) {
	ctx := context.Background()
	w := newInstrWorld(t)
	started := make(chan struct{})
	w.e.eng.Runner = RunnerFunc(func(ctx context.Context, _ Request) (Result, error) {
		close(started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	})
	done := make(chan error, 1)
	go func() {
		_, err := w.in.Draft(ctx, 7)
		done <- err
	}()
	<-started
	if s := w.in.State(7); s != "drafting" {
		t.Errorf("state %q", s)
	}
	if _, err := w.in.Draft(ctx, 7); !errors.Is(err, ErrDraftRunning) {
		t.Errorf("a second draft: %v", err)
	}
	if err := w.in.Dismiss(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("cancelled draft: %v", err)
	}
	if p, running, _ := w.in.Pending(ctx, 7); p != nil || running {
		t.Errorf("after cancel: %+v %v", p, running)
	}
}
