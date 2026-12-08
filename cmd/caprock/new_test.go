package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// newDaemonStub answers the four routes `caprock new` calls, and records what
// it was sent.
type newDaemonStub struct {
	mu       sync.Mutex
	spawned  []map[string]any
	renamed  []string
	echoName bool // a daemon that takes name on POST /v1/agents
	echoOpen bool // a daemon that takes open_tab on POST /v1/agents
	spawn    func(w http.ResponseWriter) bool
	pair     string // GET /v1/pair/state's body
	subs     string // GET /v1/subscriptions' body; "" answers 501
}

const stubHostID = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_abcde"

func remoteOnState() string {
	return `{"enabled":false,"url":"","remote":{"enabled":true,"status":"online","app":"https://m.caprock.dev","host_id":"` + stubHostID + `","name":"studio"}}`
}

func (f *newDaemonStub) server(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/agents", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "json only", http.StatusForbidden)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.spawned = append(f.spawned, req)
		f.mu.Unlock()
		if f.spawn != nil && f.spawn(w) {
			return
		}
		out := map[string]any{"session_id": "sess-1", "cwd": req["cwd"].(string)}
		if n, _ := req["name"].(string); n != "" && f.echoName {
			out["name"] = n
		}
		if req["open_tab"] == true && f.echoOpen {
			out["open_tab"] = true
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("PUT /v1/sessions/{id}/name", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.renamed = append(f.renamed, r.PathValue("id")+"="+b.Name)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]string{"session_id": r.PathValue("id"), "name": b.Name})
	})
	mux.HandleFunc("GET /v1/pair/state", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, f.pair)
	})
	mux.HandleFunc("GET /v1/subscriptions", func(w http.ResponseWriter, _ *http.Request) {
		if f.subs == "" {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		_, _ = io.WriteString(w, f.subs)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func exitCode(err error) int {
	var ce codedError
	if errors.As(err, &ce) {
		return ce.code
	}
	if err != nil {
		return -1
	}
	return 0
}

func TestNewStartsNamedSessionAndPrintsPhoneLink(t *testing.T) {
	f := &newDaemonStub{echoName: true, pair: remoteOnState()}
	base := f.server(t)
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	o := newOptions{Cwd: dir, Name: "Fix checkout", Prompt: "fix it", Agent: "claude", Mode: "acceptEdits", JSON: true}
	if err := runNew(base, o, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	var res newResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	want := "https://m.caprock.dev/#/session/sess-1?machine=" + stubHostID + "&name=studio"
	if res.SessionID != "sess-1" || res.Name != "Fix checkout" || res.Cwd != dir || res.Link != want || res.LinkNote != "" {
		t.Errorf("result = %+v; want link %s", res, want)
	}
	if res.LocalLink != base+"/#/session/sess-1" {
		t.Errorf("local link = %q", res.LocalLink)
	}
	got := f.spawned[0]
	if got["name"] != "Fix checkout" || got["prompt"] != "fix it" || got["permission_mode"] != "acceptEdits" || got["agent"] != "claude" || got["cwd"] != dir {
		t.Errorf("spawn body = %v", got)
	}
	if _, ok := got["subscription"]; ok {
		t.Errorf("no --subscription must send none: %v", got)
	}
	if len(f.renamed) != 0 {
		t.Errorf("a daemon that took the name was asked to rename: %v", f.renamed)
	}
}

// --open sends open_tab and reports it, in JSON and in the plain output; a
// daemon that ignores the field is said so on stderr, and nothing is sent
// without the flag.
func TestNewOpenAsksForATab(t *testing.T) {
	f := &newDaemonStub{echoName: true, echoOpen: true, pair: remoteOnState()}
	base := f.server(t)
	var out bytes.Buffer
	if err := runNew(base, newOptions{Cwd: t.TempDir(), Agent: "claude", Open: true, JSON: true}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if f.spawned[0]["open_tab"] != true {
		t.Fatalf("spawn body = %v", f.spawned[0])
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["open_tab"] != true {
		t.Fatalf("--json lacks open_tab: %v %s", err, out.String())
	}
	out.Reset()
	if err := runNew(base, newOptions{Cwd: t.TempDir(), Agent: "claude", Open: true}, &out, io.Discard); err != nil || !strings.Contains(out.String(), "tab      opens in the Caprock app") {
		t.Fatalf("plain output: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := runNew(base, newOptions{Cwd: t.TempDir(), Agent: "claude", JSON: true}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, sent := f.spawned[2]["open_tab"]; sent || strings.Contains(out.String(), "open_tab") {
		t.Fatalf("without --open: %v %s", f.spawned[2], out.String())
	}

	old := &newDaemonStub{pair: remoteOnState()}
	var errOut bytes.Buffer
	out.Reset()
	if err := runNew(old.server(t), newOptions{Cwd: t.TempDir(), Agent: "claude", Open: true, JSON: true}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "open_tab") || !strings.Contains(errOut.String(), "cannot open it as a tab") {
		t.Fatalf("an older daemon: %s / %s", out.String(), errOut.String())
	}
}

func TestNewRenamesOnADaemonThatIgnoresName(t *testing.T) {
	f := &newDaemonStub{pair: remoteOnState()}
	var out bytes.Buffer
	if err := runNew(f.server(t), newOptions{Cwd: t.TempDir(), Name: "Review", Agent: "claude"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(f.renamed) != 1 || f.renamed[0] != "sess-1=Review" {
		t.Fatalf("renamed = %v, want sess-1=Review", f.renamed)
	}
	for _, line := range []string{"started  sess-1", "name     Review", "phone    https://m.caprock.dev/#/session/sess-1?machine="} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("output lacks %q:\n%s", line, out.String())
		}
	}
}

func TestNewPhoneLinkWithoutAccessFromAnywhere(t *testing.T) {
	for _, tc := range []struct {
		name, pair, link, note string
	}{
		{"lan", `{"enabled":true,"url":"http://192.168.1.20:22776","remote":{"enabled":false,"app":"https://m.caprock.dev","host_id":"` + stubHostID + `"}}`,
			"http://192.168.1.20:22776/#/session/sess-1", "this computer's network"},
		{"off", `{"enabled":false,"url":"","remote":{"enabled":false,"app":"https://m.caprock.dev","host_id":"` + stubHostID + `"}}`,
			"", "access from anywhere is off"},
		{"unreadable", `not json`, "", "could not read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &newDaemonStub{echoName: true, pair: tc.pair}
			var out bytes.Buffer
			if err := runNew(f.server(t), newOptions{Cwd: t.TempDir(), Agent: "claude", JSON: true}, &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			var res newResult
			_ = json.Unmarshal(out.Bytes(), &res)
			if res.Link != tc.link || !strings.Contains(res.LinkNote, tc.note) {
				t.Errorf("link %q note %q; want %q and a note with %q", res.Link, res.LinkNote, tc.link, tc.note)
			}
			if res.Link == "" && !strings.Contains(res.LinkNote, "caprock remote on") {
				t.Errorf("no link must say how to get one: %q", res.LinkNote)
			}
		})
	}
}

func TestNewRefusals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spawn func(w http.ResponseWriter) bool
		code  int
		msg   string
	}{
		{"bypass consent", func(w http.ResponseWriter) bool {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"Bypass needs a one-time consent first","code":"bypass_consent"}`)
			return true
		}, newExitBypass, "one-time consent"},
		{"json error", func(w http.ResponseWriter) bool {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"caprock cannot start \"x\" sessions"}`)
			return true
		}, newExitFailed, "cannot start"},
		{"plain error", func(w http.ResponseWriter) bool {
			http.Error(w, "bad request", http.StatusBadRequest)
			return true
		}, newExitFailed, "bad request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &newDaemonStub{spawn: tc.spawn, pair: remoteOnState()}
			err := runNew(f.server(t), newOptions{Cwd: t.TempDir(), Agent: "claude", Mode: "bypassPermissions"}, io.Discard, io.Discard)
			if exitCode(err) != tc.code || !strings.Contains(err.Error(), tc.msg) {
				t.Errorf("err = %v (exit %d), want exit %d with %q", err, exitCode(err), tc.code, tc.msg)
			}
		})
	}
}

func TestNewSubscriptionByIDOrLabel(t *testing.T) {
	subs := `{"agents":[{"agent":"claude","subscriptions":[{"id":"default","label":"Personal"},{"id":"s-work","label":"Work"},{"id":"s-a","label":"Twin"},{"id":"s-b","label":"twin"}]},{"agent":"codex","subscriptions":[{"id":"c-1","label":"Lab"}]}]}`
	for _, tc := range []struct {
		want, sent string
		code       int
	}{
		{"s-work", "s-work", 0},
		{"work", "s-work", 0},
		{"default", "default", 0},
		{"Lab", "", newExitUsage}, // another agent's label
		{"nope", "", newExitUsage},
		{"twin", "", newExitUsage}, // two match
	} {
		f := &newDaemonStub{echoName: true, pair: remoteOnState(), subs: subs}
		err := runNew(f.server(t), newOptions{Cwd: t.TempDir(), Agent: "claude", Subscription: tc.want}, io.Discard, io.Discard)
		if exitCode(err) != tc.code {
			t.Errorf("--subscription %q: err %v, want exit %d", tc.want, err, tc.code)
			continue
		}
		if tc.code == 0 && f.spawned[0]["subscription"] != tc.sent {
			t.Errorf("--subscription %q sent %v, want %q", tc.want, f.spawned[0]["subscription"], tc.sent)
		}
		if tc.code != 0 && len(f.spawned) != 0 {
			t.Errorf("--subscription %q: started anyway", tc.want)
		}
	}
	// A daemon that cannot list them judges the id itself.
	f := &newDaemonStub{echoName: true, pair: remoteOnState()}
	if err := runNew(f.server(t), newOptions{Cwd: t.TempDir(), Agent: "claude", Subscription: "s-x"}, io.Discard, io.Discard); err != nil || f.spawned[0]["subscription"] != "s-x" {
		t.Errorf("unlisted: err %v, sent %v", err, f.spawned)
	}
}

func TestNewResolveChecksTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "task.md")
	if err := os.WriteFile(file, []byte("  from a file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		o          newOptions
		promptFile string
		stdin      string
		promptSet  bool
		code       int
		prompt     string
	}{
		{"no cwd", newOptions{}, "", "", false, newExitUsage, ""},
		{"missing folder", newOptions{Cwd: filepath.Join(dir, "gone")}, "", "", false, newExitUsage, ""},
		{"a file, not a folder", newOptions{Cwd: file}, "", "", false, newExitUsage, ""},
		{"prompt and file", newOptions{Cwd: dir, Prompt: "x"}, file, "", true, newExitUsage, ""},
		{"prompt file", newOptions{Cwd: dir}, file, "", false, 0, "from a file"},
		{"stdin", newOptions{Cwd: dir}, "-", "piped prompt\n", false, 0, "piped prompt"},
		{"missing prompt file", newOptions{Cwd: dir}, filepath.Join(dir, "none.md"), "", false, newExitUsage, ""},
		{"bad mode", newOptions{Cwd: dir, Agent: "claude", Mode: "yolo"}, "", "", false, newExitUsage, ""},
		{"another agent's mode is its own", newOptions{Cwd: dir, Agent: "codex", Mode: "whatever"}, "", "", false, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.o
			err := o.resolve(tc.promptFile, strings.NewReader(tc.stdin), tc.promptSet)
			if exitCode(err) != tc.code {
				t.Fatalf("err %v, want exit %d", err, tc.code)
			}
			if tc.code == 0 && (o.Prompt != tc.prompt || !filepath.IsAbs(o.Cwd)) {
				t.Errorf("prompt %q cwd %q; want %q and an absolute folder", o.Prompt, o.Cwd, tc.prompt)
			}
		})
	}
}

func TestNewWithoutDaemonExitsThree(t *testing.T) {
	t.Setenv("CAPROCK_DATA_DIR", t.TempDir())
	c := newCmd()
	c.SetArgs([]string{"--cwd", t.TempDir()})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	err := c.Execute()
	if exitCode(err) != newExitNoDaemon || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("err %v (exit %d), want exit %d", err, exitCode(err), newExitNoDaemon)
	}
}
