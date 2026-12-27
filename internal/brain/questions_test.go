package brain

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

type questionWorld struct {
	*conflictWorld
}

// memory keeps one of a kind on the world's topic, said and kept now.
func (w questionWorld) memory(t *testing.T, kind, title string, keywords ...string) store.BrainNode {
	t.Helper()
	ctx := context.Background()
	w.e.now = w.e.now.Add(time.Second)
	at := w.e.now.UnixMilli()
	n, _, err := store.InsertBrainNode(ctx, w.e.st.DB(), store.BrainNode{Kind: kind, Title: title, Keywords: keywords,
		Source: store.BrainSource{Project: "acme-api", Ts: at}}, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkBrain(ctx, w.e.st.DB(), n.ID, w.topic, store.EdgePartOf, 1, 1); err != nil {
		t.Fatal(err)
	}
	return n
}

func (w questionWorld) supersededBy(t *testing.T, id int64) int64 {
	t.Helper()
	n, err := store.GetBrainNode(context.Background(), w.e.st.DB(), id)
	if err != nil {
		t.Fatal(err)
	}
	return n.SupersededBy
}

func (w questionWorld) wake(t *testing.T) {
	t.Helper()
	if _, err := w.e.eng.Wake(context.Background()); err != nil {
		t.Fatal(err)
	}
}

var questionRe = regexp.MustCompile(`Pair (\d+) [^\n]*\nQuestion: #(\d+) [^\n]*\nLater \w+: #(\d+)`)

// answeredBy answers a check of questions: a pair is answered when the later
// memory is the one named for its question.
func answeredBy(by map[int64]int64) func(Request) (Result, error) {
	return func(r Request) (Result, error) {
		var out []map[string]any
		for _, m := range questionRe.FindAllStringSubmatch(r.Prompt, -1) {
			i, _ := strconv.Atoi(m[1])
			q, _ := strconv.ParseInt(m[2], 10, 64)
			l, _ := strconv.ParseInt(m[3], 10, 64)
			class := QuestionOpen
			if by[q] == l {
				class = QuestionAnswered
			}
			out = append(out, map[string]any{"pair": i, "class": class})
		}
		b, _ := json.Marshal(map[string]any{"pairs": out})
		return Result{JSON: b, TokensIn: 700, TokensOut: 40, UsageReported: true}, nil
	}
}

// A question is asked about once it is three days old, with what was kept
// after it on its topic and keywords; what settles it supersedes it. One
// left open is not asked about again.
func TestAnOldQuestionIsClosedByWhatSettledIt(t *testing.T) {
	w := questionWorld{newConflictWorld(t)}
	before := w.memory(t, store.BrainFinding, "The error envelope came from the old API", "error envelope", "json")
	q := w.memory(t, store.BrainQuestion, "Which error envelope do we use?", "error envelope", "json", "format")
	open := w.memory(t, store.BrainQuestion, "Who reviews the retry policy?", "retry policy", "review", "owner")
	answer := w.memory(t, store.BrainDecision, "Use the RFC 9457 error envelope", "error envelope", "json", "rfc 9457")
	near := w.memory(t, store.BrainFinding, "The retry policy is in three files", "retry policy", "review", "files")
	w.memory(t, store.BrainFinding, "The office plant needs water", "plant", "water")
	w.startHere(t)

	w.wake(t)
	if len(w.e.questionChecks) != 0 {
		t.Fatal("a question kept a moment ago was checked")
	}
	young := w.e.now.Add(QuestionAge)
	w.e.now = young
	late := w.memory(t, store.BrainQuestion, "Is the envelope versioned?", "error envelope", "version", "json")
	w.e.now = w.e.now.Add(time.Minute)
	w.e.questions = answeredBy(map[int64]int64{q.ID: answer.ID})
	w.wake(t)
	if len(w.e.questionChecks) != 1 {
		t.Fatalf("%d checks, want 1", len(w.e.questionChecks))
	}
	sent := w.e.questionChecks[0].Prompt
	for id, want := range map[int64]bool{q.ID: true, answer.ID: true, open.ID: true, near.ID: true, before.ID: false, late.ID: false} {
		if got := strings.Contains(sent, "#"+strconv.FormatInt(id, 10)+" "); got != want {
			t.Errorf("#%d sent %v, want %v:\n%s", id, got, want, sent)
		}
	}
	if strings.Contains(sent, "plant") {
		t.Errorf("a memory about something else was sent:\n%s", sent)
	}
	if by := w.supersededBy(t, q.ID); by != answer.ID {
		t.Errorf("the question is answered by %d, want %d", by, answer.ID)
	}
	if by := w.supersededBy(t, open.ID); by != 0 {
		t.Errorf("the open question was closed by %d", by)
	}
	if spent := w.e.eng.spent(context.Background()); spent != 740 {
		t.Errorf("spent %d, want the check's 740 tokens counted", spent)
	}

	// Undone by hand, it stays open: neither is asked about again.
	if err := store.UnlinkBrainKind(context.Background(), w.e.st.DB(), answer.ID, q.ID, store.EdgeSupersedes); err != nil {
		t.Fatal(err)
	}
	w.e.now = w.e.now.Add(2 * UseCheckEvery)
	w.wake(t)
	if len(w.e.questionChecks) != 1 || w.supersededBy(t, q.ID) != 0 {
		t.Errorf("an answer undone by hand was asked about again: %d checks", len(w.e.questionChecks))
	}
}

// The check runs from what the daily limit leaves, at most once every
// UseCheckEvery, never over an excluded project, and goes on past a batch
// that keeps failing.
func TestTheQuestionsCheckKeepsToItsTerms(t *testing.T) {
	setup := func(t *testing.T) (questionWorld, store.BrainNode) {
		w := questionWorld{newConflictWorld(t)}
		q := w.memory(t, store.BrainQuestion, "Which error envelope do we use?", "error envelope", "json")
		w.memory(t, store.BrainDecision, "Use the RFC 9457 error envelope", "error envelope", "json")
		w.startHere(t)
		w.e.now = w.e.now.Add(QuestionAge + time.Hour)
		w.e.questions = answeredBy(nil)
		return w, q
	}
	t.Run("limit", func(t *testing.T) {
		w, _ := setup(t)
		at := w.e.now.UnixMilli()
		if _, err := store.InsertBrainRun(context.Background(), w.e.st.DB(), store.BrainRun{SessionID: "s", Status: store.BrainRunOK,
			TokensIn: int64(UseShare*float64(w.e.eng.dailyCap())) + 1, StartedAt: at, FinishedAt: at}); err != nil {
			t.Fatal(err)
		}
		w.wake(t)
		if len(w.e.questionChecks) != 0 {
			t.Error("checked with the daily limit nearly spent")
		}
	})
	t.Run("failures", func(t *testing.T) {
		w, q := setup(t)
		w.e.questions = func(Request) (Result, error) { return Result{JSON: json.RawMessage(`"no"`)}, nil }
		for range MaxFailures {
			w.wake(t)
			w.wake(t) // too soon: no call
			w.e.now = w.e.now.Add(UseCheckEvery)
		}
		if len(w.e.questionChecks) != MaxFailures {
			t.Fatalf("%d checks, want %d", len(w.e.questionChecks), MaxFailures)
		}
		w.wake(t)
		cur, err := store.BrainQuestionCursor(context.Background(), w.e.st.DB())
		if err != nil || cur != q.ID || len(w.e.questionChecks) != MaxFailures {
			t.Errorf("cursor %d after giving up (%v), want %d", cur, err, q.ID)
		}
	})
}

// A read is shown the open questions its session is about, and an answer it
// names closes one; an idea, a question it was not shown and a decision of
// its do not.
func TestAReadClosesTheQuestionItsSessionSettled(t *testing.T) {
	ctx := context.Background()
	w := questionWorld{newConflictWorld(t)}
	q := w.memory(t, store.BrainQuestion, "Which error envelope do we use?", "error envelope", "rfc 9457")
	other := w.memory(t, store.BrainQuestion, "Who waters the office plant?", "plant", "watering")
	db := w.e.st.DB()
	shown, err := store.BrainOpenQuestionsIn(ctx, db, "acme-api", "We settled the envelope: RFC 9457 for every error.", w.e.now.UnixMilli(), KnownQuestions)
	if err != nil || len(shown) != 1 || shown[0].ID != q.ID {
		t.Fatalf("shown %+v, %v; want the envelope question alone", shown, err)
	}
	if early, _ := store.BrainOpenQuestionsIn(ctx, db, "acme-api", "the envelope: RFC 9457", q.Source.Ts-1, KnownQuestions); len(early) != 0 {
		t.Error("a session from before the question was asked is shown it")
	}
	passages := []store.BrainPassage{{EventID: 1, Ts: w.e.now.UnixMilli(), Text: "Problem details it is."}}
	in := BuildInputKnown("acme-api", nil, Known{Questions: shown}, passages)
	if !strings.Contains(in.Prompt, "Open questions in this project") || !strings.Contains(in.Prompt, store.BrainDecisionLine(q)) {
		t.Fatalf("the prompt does not list it:\n%s", in.Prompt)
	}
	c := store.BrainCandidate{SessionID: "s", Project: "acme-api"}
	keepOne := func(kind, title string, ids ...int64) store.BrainNode {
		t.Helper()
		added, _, err := keep(ctx, db, 1, c, in, []Memory{{Kind: kind, Title: title, Answers: ids}}, nil, w.e.now.UnixMilli())
		if err != nil || len(added) != 1 {
			t.Fatalf("kept %+v, %v", added, err)
		}
		return added[0]
	}
	keepOne(store.BrainIdea, "Maybe wrap errors one day", q.ID)
	if by := w.supersededBy(t, q.ID); by != 0 {
		t.Errorf("an idea closed it (%d)", by)
	}
	n := keepOne(store.BrainDecision, "Errors are problem details, RFC 9457", q.ID, other.ID)
	if by := w.supersededBy(t, q.ID); by != n.ID {
		t.Errorf("answered by %d, want %d", by, n.ID)
	}
	if by := w.supersededBy(t, other.ID); by != 0 {
		t.Errorf("a question the read was not shown was closed by %d", by)
	}
	// It is out of what the next read is shown.
	if again, _ := store.BrainOpenQuestionsIn(ctx, db, "acme-api", "the envelope: RFC 9457", w.e.now.UnixMilli(), KnownQuestions); slices.ContainsFunc(again, func(m store.BrainNode) bool { return m.ID == q.ID }) {
		t.Error("an answered question is listed as open")
	}
}
