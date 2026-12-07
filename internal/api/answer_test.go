package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// answeringAgents is fakeAgents that also answers question dialogs,
// recording what it was asked to press.
type answeringAgents struct {
	*fakeAgents
	asked []string
	err   error
}

func (a *answeringAgents) AnswerQuestion(id string, input json.RawMessage, option int, text string) error {
	if a.err != nil {
		return a.err
	}
	d, _ := agents.ParseQuestion(input)
	a.asked = append(a.asked, id+"|"+d.Question+"|"+strconv.Itoa(option)+"|"+text)
	return nil
}

const dbAsk = `{"tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which database?","options":[` +
	`{"label":"SQLite","description":"One file"},{"label":"Postgres (Recommended)","description":"What prod runs"}]}]}}`

// questionFixture is a Claude Code session Caprock started, at a question
// dialog, and another started by hand at the same dialog.
func questionFixture(t *testing.T) (*jarvisFixture, *answeringAgents) {
	f := newJarvisFixture(t)
	aa := &answeringAgents{fakeAgents: &fakeAgents{avail: true, held: map[string]bool{"mine": true}}}
	f.deps.Agents = aa
	for _, id := range []string{"mine", "theirs"} {
		f.session(id, "caprock", "claude", time.Hour)
		f.add(id, time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "AskUserQuestion", Payload: json.RawMessage(dbAsk)})
	}
	if err := store.MarkOwned(context.Background(), f.st.DB(), "mine", "", "claude", 1); err != nil {
		t.Fatal(err)
	}
	return f, aa
}

func (f *jarvisFixture) answer(id, body string) (int, string) {
	f.t.Helper()
	if f.srv == nil {
		f.srv = New(f.deps)
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/agents/"+id+"/answer", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	f.srv.ServeHTTP(rr, req)
	return rr.Code, rr.Body.String()
}

func TestAnswerAQuestion(t *testing.T) {
	f, aa := questionFixture(t)
	if code, body := f.answer("mine", `{"option":1}`); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := f.answer("mine", `{"text":"MySQL"}`); code != 204 {
		t.Fatalf("text: %d", code)
	}
	if len(aa.asked) != 2 || aa.asked[0] != "mine|Which database?|1|" || aa.asked[1] != "mine|Which database?|0|MySQL" {
		t.Fatalf("asked %q", aa.asked)
	}
	// Rule 7: a session Caprock did not start is never typed into.
	if code, _ := f.answer("theirs", `{"option":0}`); code != 403 {
		t.Fatalf("theirs: %d", code)
	}
	if code, _ := f.answer("nobody", `{"option":0}`); code != 403 {
		t.Fatalf("unknown: %d", code)
	}
	for _, bad := range []string{`{}`, `{"text":""}`, `{"option":-1}`, `{"option":0,"text":"MySQL"}`, `nope`} {
		if code, _ := f.answer("mine", bad); code != 400 {
			t.Fatalf("%s: %d", bad, code)
		}
	}
	// The manager finds another dialog on the screen: 409.
	aa.err = agents.ErrQuestionGone
	if code, _ := f.answer("mine", `{"option":0}`); code != 409 {
		t.Fatalf("gone: %d", code)
	}
	aa.err = agents.ErrQuestionNotAnswerable
	if code, _ := f.answer("mine", `{"option":0}`); code != 422 {
		t.Fatalf("not answerable: %d", code)
	}
	aa.err = nil
	// The session moved on: its newest event is no longer the dialog.
	f.add("mine", 0, event.Event{Kind: event.KindToolPost, Tool: "AskUserQuestion"})
	if code, _ := f.answer("mine", `{"option":0}`); code != 409 {
		t.Fatalf("answered already: %d", code)
	}
	if len(aa.asked) != 2 {
		t.Fatalf("typed into a dialog that was gone: %q", aa.asked)
	}
}

// Several questions in one dialog, or a multi-select one: 422, nothing
// typed; the card keeps "answer it in the terminal" for those.
func TestSeveralQuestionsAreNotAnsweredByTap(t *testing.T) {
	for name, input := range map[string]string{
		"two questions": `{"questions":[{"question":"A?","options":[{"label":"x"},{"label":"y"}]},{"question":"B?","options":[{"label":"z"},{"label":"w"}]}]}`,
		"multi-select":  `{"questions":[{"question":"A?","multiSelect":true,"options":[{"label":"x"},{"label":"y"}]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newJarvisFixture(t)
			aa := &answeringAgents{fakeAgents: &fakeAgents{avail: true, held: map[string]bool{"mine": true}}}
			f.deps.Agents = aa
			f.session("mine", "caprock", "claude", time.Hour)
			if err := store.MarkOwned(context.Background(), f.st.DB(), "mine", "", "claude", 1); err != nil {
				t.Fatal(err)
			}
			f.add("mine", time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "AskUserQuestion", Payload: json.RawMessage(`{"tool_input":` + input + `}`)})
			if code, _ := f.answer("mine", `{"option":0}`); code != 422 {
				t.Fatalf("answered: %d", code)
			}
			if len(aa.asked) != 0 {
				t.Fatalf("typed: %q", aa.asked)
			}
		})
	}
}

// Codex or OpenCode: never answered from the card, even in a session
// Caprock started.
func TestAnotherAgentsQuestionIsNotAnswered(t *testing.T) {
	f := newJarvisFixture(t)
	aa := &answeringAgents{fakeAgents: &fakeAgents{avail: true, held: map[string]bool{"mine": true}}}
	f.deps.Agents = aa
	f.session("mine", "caprock", "codex", time.Hour)
	if err := store.MarkOwned(context.Background(), f.st.DB(), "mine", "", "codex", 1); err != nil {
		t.Fatal(err)
	}
	f.add("mine", time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "AskUserQuestion", Payload: json.RawMessage(dbAsk)})
	if code, _ := f.answer("mine", `{"option":0}`); code != 422 {
		t.Fatalf("answered codex: %d", code)
	}
	if len(aa.asked) != 0 {
		t.Fatalf("typed: %q", aa.asked)
	}
}
