package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/jarvis"
	"github.com/dspv/caprock/internal/store"
)

func (f *jarvisFixture) do(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	if f.srv == nil {
		f.srv = New(f.deps)
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if method != "GET" {
		req.Header.Set("Content-Type", "application/json")
	}
	f.srv.ServeHTTP(rr, req)
	return rr
}

func (f *jarvisFixture) thread() JarvisThreadView {
	f.t.Helper()
	rr := f.do("GET", "/v1/jarvis/thread", "")
	if rr.Code != 200 {
		f.t.Fatalf("GET /v1/jarvis/thread: %d %s", rr.Code, rr.Body.String())
	}
	var v JarvisThreadView
	if err := json.Unmarshal(rr.Body.Bytes(), &v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

func messagesOf(v JarvisThreadView, kind string) []jarvis.Message {
	var out []jarvis.Message
	for _, m := range v.Messages {
		if m.Kind == kind {
			out = append(out, m)
		}
	}
	return out
}

// A session Caprock started waits on a permission dialog: the thread opens
// with the day's brief and one needs-you message with Allow, Deny and Not
// now; reading again posts nothing new; Not now snoozes it in place and a
// live frame says so.
func TestJarvisThreadNeedAndNotNow(t *testing.T) {
	f := newJarvisFixture(t)
	b := bus.New()
	f.deps.Bus = b
	f.deps.Agents = &fakeAgents{avail: true, held: map[string]bool{"perm": true}}
	f.session("perm", "web", "claude", time.Hour)
	if err := store.MarkOwned(context.Background(), f.st.DB(), "perm", "", "claude", 1); err != nil {
		t.Fatal(err)
	}
	f.add("perm", 2*time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "Bash",
		Payload: json.RawMessage(`{"tool_name":"Bash","tool_input":{"command":"git push origin feat/x","description":"Push the branch"}}`)})

	sub := b.Subscribe(64)
	v := f.thread()
	if v.Voice.Lang != jarvis.LangEN || v.Strings["placeholder"] == "" {
		t.Fatalf("voice %+v strings %+v", v.Voice, v.Strings)
	}
	if n := len(messagesOf(v, jarvis.KindBrief)); n != 1 {
		t.Fatalf("briefs: %d", n)
	}
	needs := messagesOf(v, jarvis.KindNeed)
	if len(needs) != 1 {
		t.Fatalf("needs: %+v", v.Messages)
	}
	m := needs[0]
	if m.Status != store.JarvisOpen || m.Text != "web wants to run a command." || m.Detail != "git push origin feat/x" || !m.DetailCode {
		t.Fatalf("need = %+v", m)
	}
	ids := []string{}
	for _, a := range m.Actions {
		ids = append(ids, a.ID)
	}
	if strings.Join(ids, ",") != "allow,deny,not_now" {
		t.Fatalf("actions = %v", ids)
	}
	if len(m.Sources) != 1 || m.Sources[0].SessionID != "perm" {
		t.Fatalf("sources = %+v", m.Sources)
	}

	// Read again a moment later: nothing new.
	f.now = f.now.Add(5 * time.Second)
	if again := f.thread(); len(again.Messages) != len(v.Messages) {
		t.Fatalf("a second read posted: %d → %d", len(v.Messages), len(again.Messages))
	}

	jframes := 0
	for done := false; !done; {
		select {
		case fr := <-sub.C:
			if fr.Type == bus.FrameJarvis {
				jframes++
			}
		default:
			done = true
		}
	}
	if jframes != 1 {
		t.Fatalf("jarvis frames after the first sync: %d", jframes)
	}

	rr := f.do("POST", "/v1/jarvis/thread/"+itoa64(m.ID)+"/notnow", "")
	if rr.Code != 200 {
		t.Fatalf("notnow: %d %s", rr.Code, rr.Body.String())
	}
	f.now = f.now.Add(5 * time.Second)
	snoozed := messagesOf(f.thread(), jarvis.KindNeed)
	if len(snoozed) != 1 || snoozed[0].Status != store.JarvisSnoozed || len(snoozed[0].Actions) != 0 || !strings.HasPrefix(snoozed[0].Note, "Not now.") {
		t.Fatalf("snoozed = %+v", snoozed)
	}
	// Not now on the brief is refused.
	brief := messagesOf(v, jarvis.KindBrief)[0]
	if rr := f.do("POST", "/v1/jarvis/thread/"+itoa64(brief.ID)+"/notnow", ""); rr.Code != 409 {
		t.Fatalf("notnow on the brief: %d", rr.Code)
	}
	if rr := f.do("POST", "/v1/jarvis/thread/999/notnow", ""); rr.Code != 404 {
		t.Fatalf("notnow on nothing: %d", rr.Code)
	}
	// What was pressed is kept for the note.
	if rr := f.do("POST", "/v1/jarvis/thread/"+itoa64(m.ID)+"/acted", `{"action":"allow"}`); rr.Code != 200 {
		t.Fatalf("acted: %d %s", rr.Code, rr.Body.String())
	}
	if rr := f.do("POST", "/v1/jarvis/thread/"+itoa64(m.ID)+"/acted", `{"action":"rm -rf"}`); rr.Code != 400 {
		t.Fatalf("acted with an unknown action: %d", rr.Code)
	}
}

// The person writes: an @project routed by the screen gets a reply naming
// where it went; plain text gets the honest answer that Jarvis cannot read
// it yet.
func TestJarvisSay(t *testing.T) {
	f := newJarvisFixture(t)
	rr := f.do("POST", "/v1/jarvis/say", `{"text":"@web fix the login test","outcome":"queued","project":"web","session_id":"s1"}`)
	if rr.Code != 200 {
		t.Fatalf("say: %d %s", rr.Code, rr.Body.String())
	}
	rr = f.do("POST", "/v1/jarvis/say", `{"text":"how is it going?"}`)
	if rr.Code != 200 {
		t.Fatalf("say: %d %s", rr.Code, rr.Body.String())
	}
	v := f.thread()
	said, replies := messagesOf(v, jarvis.KindSaid), messagesOf(v, jarvis.KindReply)
	if len(said) != 2 || said[0].Role != store.JarvisRoleUser || said[0].Text != "@web fix the login test" {
		t.Fatalf("said = %+v", said)
	}
	if len(replies) != 2 || replies[0].Text != "Sent to web. It goes in when the agent is ready." || replies[0].Actions[0].SessionID != "s1" {
		t.Fatalf("reply = %+v", replies[0])
	}
	if !strings.Contains(replies[1].Text, "@project") {
		t.Fatalf("plain text reply = %q", replies[1].Text)
	}
	for _, bad := range []string{`{"text":""}`, `{"text":"x","outcome":"launched"}`, `not json`} {
		if rr := f.do("POST", "/v1/jarvis/say", bad); rr.Code != 400 {
			t.Fatalf("%s: %d", bad, rr.Code)
		}
	}
}

// The voice: inferred from the person's own prompts (here Russian, with
// masculine first-person forms), overridden in Settings, back to inferred.
func TestJarvisVoice(t *testing.T) {
	f := newJarvisFixture(t)
	f.session("ru", "web", "claude", time.Hour)
	// "I did the commit", "I already asked", "I am ready", "fix the tests",
	// as escapes (no Cyrillic in the repo).
	for i, p := range []string{
		"\u044f \u0441\u0434\u0435\u043b\u0430\u043b \u043a\u043e\u043c\u043c\u0438\u0442",
		"\u044f \u0443\u0436\u0435 \u043f\u0440\u043e\u0441\u0438\u043b",
		"\u044f \u0433\u043e\u0442\u043e\u0432",
		"\u043f\u043e\u0447\u0438\u043d\u0438 \u0442\u0435\u0441\u0442\u044b",
	} {
		raw, _ := json.Marshal(map[string]string{"prompt": p})
		f.add("ru", time.Duration(10-i)*time.Minute, event.Event{Kind: event.KindTurnUser, Payload: raw})
	}
	// An injected prompt (a neighbour's note) does not count.
	f.add("ru", time.Minute, event.Event{Kind: event.KindTurnUser, Payload: json.RawMessage(`{"prompt":"Note from a neighbour: please rebase","via":"neighbour"}`)})

	var got JarvisVoiceView
	rr := f.do("GET", "/v1/jarvis/voice", "")
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &got) != nil {
		t.Fatalf("voice: %d %s", rr.Code, rr.Body.String())
	}
	if got.Set || got.Voice.Lang != jarvis.LangRU || got.Voice.Gender != jarvis.GenderMasculine || got.Inferred.Prompts != 4 {
		t.Fatalf("inferred = %+v", got)
	}
	v := f.thread()
	if v.Voice.Lang != jarvis.LangRU || v.Strings["send"] == "Send" {
		t.Fatalf("thread not in Russian: %+v", v.Strings)
	}

	if rr := f.do("PUT", "/v1/jarvis/voice", `{"lang":"en","formal":false,"gender":"f"}`); rr.Code != 200 {
		t.Fatalf("put: %d %s", rr.Code, rr.Body.String())
	}
	if v := f.thread(); v.Voice.Lang != jarvis.LangEN || v.Voice.Gender != jarvis.GenderFeminine || v.Strings["send"] != "Send" {
		t.Fatalf("chosen voice: %+v", v.Voice)
	}
	if rr := f.do("PUT", "/v1/jarvis/voice", `{"lang":"de","gender":"n"}`); rr.Code != 400 {
		t.Fatalf("unknown language: %d", rr.Code)
	}
	if rr := f.do("PUT", "/v1/jarvis/voice", `{"inferred":true}`); rr.Code != 200 {
		t.Fatalf("back to inferred: %d", rr.Code)
	}
	if v := f.thread(); v.Voice.Lang != jarvis.LangRU {
		t.Fatalf("not inferred again: %+v", v.Voice)
	}
}

// The digest carries what the conversation words its messages from: a
// question dialog's options with the recommended one marked and its index, a
// permission's verb and target, and an agent's last line.
func TestJarvisDigestConversationFacts(t *testing.T) {
	f := newJarvisFixture(t)
	f.session("q", "api", "claude", time.Hour)
	f.add("q", 2*time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "AskUserQuestion",
		Payload: json.RawMessage(`{"tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which database?","multiSelect":false,"options":[
		{"label":"SQLite","description":"One file"},{"label":"Postgres (Recommended)","description":"What prod runs"}]}]}}`)})
	f.session("w", "web", "claude", time.Hour)
	f.add("w", 3*time.Minute, event.Event{Kind: event.KindPermissionPrompt, Tool: "Write",
		Payload: json.RawMessage(`{"tool_name":"Write","tool_input":{"file_path":"/work/web/src/notes.md"}}`)})
	f.session("idle", "web", "claude", time.Hour)
	f.add("idle", 5*time.Minute, event.Event{Kind: event.KindTurnUser})
	f.add("idle", 4*time.Minute, event.Event{Kind: event.KindAgentStop, Payload: json.RawMessage(`{"last_assistant_message":"Done.\n\n**All 12 tests pass.**"}`)})

	d := f.get()
	var q, w *JarvisNeed
	for i := range d.NeedsYou {
		switch d.NeedsYou[i].SessionID {
		case "q":
			q = &d.NeedsYou[i]
		case "w":
			w = &d.NeedsYou[i]
		}
	}
	if q == nil || q.Reason != "dialog" || len(q.Options) != 2 || q.Options[1].Label != "Postgres" || !q.Options[1].Recommended || q.Options[1].Index != 1 || !q.Other {
		t.Fatalf("question = %+v", q)
	}
	if w == nil || w.Verb != "write" || w.Target != "notes.md" || w.Tool != "Write" {
		t.Fatalf("permission = %+v", w)
	}
	for _, a := range d.Agents {
		if a.SessionID == "idle" && a.LastLine != "All 12 tests pass." {
			t.Fatalf("last line = %q", a.LastLine)
		}
	}
}

func itoa64(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
