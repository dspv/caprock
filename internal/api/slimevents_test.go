package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/event"
)

func hookPost(t *testing.T, e *env, body string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/hook", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatalf("hook: %d", resp.StatusCode)
	}
}

// slim=1 sends a tool.post without its body, keeping what the inspector
// reads of it: an error's head, interrupted, the other fields. Without it,
// the body is there.
func TestSessionEventsSlim(t *testing.T) {
	e := newEnv(t)
	big := strings.Repeat("output line\n", 2000)
	hookPost(t, e, `{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"make"},"tool_use_id":"t1","cwd":"/p"}`)
	hookPost(t, e, `{"session_id":"s1","hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"make"},"tool_response":{"stdout":`+jsonString(big)+`,"interrupted":true},"tool_use_id":"t1","cwd":"/p"}`)
	read := func(q string) ([]event.Event, int) {
		t.Helper()
		resp, err := http.Get(e.srv.URL + "/v1/sessions/s1/events?newest=1&main=1&kind=tool.pre,tool.post&limit=400" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var evs []event.Event
		if err := json.Unmarshal(b, &evs); err != nil {
			t.Fatalf("%s: %v", b, err)
		}
		return evs, len(b)
	}
	full, fullBytes := read("")
	slim, slimBytes := read("&slim=1")
	if len(full) != 2 || len(slim) != 2 {
		t.Fatalf("events: %d full, %d slim", len(full), len(slim))
	}
	if slimBytes*4 > fullBytes {
		t.Fatalf("slim is %d bytes against %d", slimBytes, fullBytes)
	}
	for i := range slim {
		if slim[i].Kind == event.KindToolPre {
			if string(slim[i].Payload) != string(full[i].Payload) {
				t.Fatalf("a tool.pre changed: %s", slim[i].Payload)
			}
			continue
		}
		var p map[string]any
		_ = json.Unmarshal(slim[i].Payload, &p)
		if _, ok := p["tool_response"]; ok {
			t.Fatalf("a slim tool.post kept its body: %v", p)
		}
		if _, ok := p["tool_input"]; ok {
			t.Fatalf("a slim tool.post kept its input: %v", p)
		}
		if p["interrupted"] != true || p["tool_name"] != "Bash" {
			t.Fatalf("a slim tool.post lost what is read of it: %v", p)
		}
	}
}

// An erroring result keeps the head of its text, where its exit code is.
func TestSlimToolPostKeepsAnErrorsHead(t *testing.T) {
	long := "Exit code 2\n" + strings.Repeat("é", 500)
	for _, resp := range []string{
		jsonString(long),
		`[{"type":"text","text":` + jsonString(long) + `}]`,
		`{"content":` + jsonString(long) + `}`,
	} {
		e := event.Event{Kind: event.KindToolPost, Payload: json.RawMessage(`{"is_error":true,"tool_response":` + resp + `,"exit_code":2}`)}
		var p map[string]any
		if err := json.Unmarshal(slimToolPost(e).Payload, &p); err != nil {
			t.Fatal(err)
		}
		head, _ := p["tool_response"].(string)
		if !strings.HasPrefix(head, "Exit code 2") || len([]rune(head)) != slimResultHead || p["exit_code"] != float64(2) {
			t.Fatalf("%s: %v", resp, p)
		}
	}
	other := event.Event{Kind: event.KindTurnAssistant, Payload: json.RawMessage(`{"tool_response":"x"}`)}
	if string(slimToolPost(other).Payload) != `{"tool_response":"x"}` {
		t.Fatal("another kind was changed")
	}
}

// slim=pulse and slim=feed send what those panels keep, and since= only the
// events from a time on.
func TestSessionEventsForThePanels(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("ω", 5000)
	hookPost(t, e, `{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"Write","tool_input":{"file_path":"/p/a","content":`+jsonString(long)+`},"tool_use_id":"t1","cwd":"/p"}`)
	hookPost(t, e, `{"session_id":"s1","hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"/p/a","content":`+jsonString(long)+`},"tool_response":{"stdout":`+jsonString(long)+`,"interrupted":false,"n":12345678901234567},"tool_use_id":"t1","cwd":"/p"}`)
	read := func(q string) map[event.Kind]event.Event {
		t.Helper()
		resp, err := http.Get(e.srv.URL + "/v1/sessions/s1/events?newest=1&kind=tool.pre,tool.post&limit=400" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var evs []event.Event
		if err := json.NewDecoder(resp.Body).Decode(&evs); err != nil {
			t.Fatal(err)
		}
		m := map[event.Kind]event.Event{}
		for _, ev := range evs {
			m[ev.Kind] = ev
		}
		return m
	}
	full := read("")

	pulse := read("&slim=pulse")
	if got, want := string(pulse[event.KindToolPre].Payload), `{"tool_input":{"content":`+jsonString(long[:2*pulseBody])+`,"file_path":"/p/a"}}`; got != want {
		t.Fatalf("pulse tool.pre: %s", got)
	}
	post := pulse[event.KindToolPost]
	if string(post.Payload) != "null" || post.Tool != "Write" || !post.Ts.Equal(full[event.KindToolPost].Ts) || post.ID != full[event.KindToolPost].ID {
		t.Fatalf("pulse tool.post: %+v", post)
	}

	var p struct {
		Input    map[string]string `json:"tool_input"`
		Response struct {
			Stdout      string      `json:"stdout"`
			Interrupted *bool       `json:"interrupted"`
			N           json.Number `json:"n"`
		} `json:"tool_response"`
	}
	if err := json.Unmarshal(read("&slim=feed")[event.KindToolPost].Payload, &p); err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(p.Response.Stdout)); n != feedResultHead {
		t.Fatalf("feed keeps %d of a response", n)
	}
	if n := len([]rune(p.Input["content"])); n != feedTextHead {
		t.Fatalf("feed keeps %d of an input", n)
	}
	if p.Response.Interrupted == nil || p.Response.N != "12345678901234567" || p.Input["file_path"] != "/p/a" {
		t.Fatalf("feed lost a field: %+v", p)
	}

	at := full[event.KindToolPre].Ts.UnixMilli()
	if got := read("&since=" + strconv.FormatInt(at, 10)); len(got) != 2 {
		t.Fatalf("since their time: %d events", len(got))
	}
	if got := read("&since=" + strconv.FormatInt(at+3_600_000, 10)); len(got) != 0 {
		t.Fatalf("since an hour later: %d events", len(got))
	}
}
