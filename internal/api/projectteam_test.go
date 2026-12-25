package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/store"
)

// teamAgents is fakeAgents whose every start is a new session id.
type teamAgents struct {
	fakeAgents
	n int
}

func (f *teamAgents) Spawn(ctx context.Context, req any) (string, string, error) {
	if _, _, err := f.fakeAgents.Spawn(ctx, req); err != nil {
		return "", "", err
	}
	f.n++
	cwd, _ := req.(map[string]any)["cwd"].(string)
	return fmt.Sprintf("team-%d", f.n), cwd, nil
}

func projectTeamServer(t *testing.T) (*Server, *store.Store, *teamAgents, projects.View, string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := projects.New(st, bus.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	cctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	if err := svc.Start(cctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	dir := t.TempDir()
	v, _, err := svc.Add(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	fa := &teamAgents{fakeAgents: fakeAgents{avail: true}}
	s, _, _, _ := pairedPhones(t, Deps{Store: st, Projects: svc, Agents: fa})
	return s, st, fa, v, "/v1/projects/" + strconv.FormatInt(v.ID, 10) + "/team"
}

// The team is the machine's to set and read; it is checked before it is
// kept, and an empty list removes it.
func TestProjectTeamRoutes(t *testing.T) {
	s, _, _, _, path := projectTeamServer(t)
	var got teamView
	w := call(t, s, machine, "", "GET", path, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Team) != 0 || got.Live == nil {
		t.Fatalf("GET empty: %d %s", w.Code, w.Body.String())
	}
	w = call(t, s, machine, "", "PUT", path, `{"team":[{"agent":"codex","role":"data scraping, content"},{"agent":"claude","role":"landing pages and deploy"}]}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Team) != 2 || !got.Team[0].Lead || got.Team[1].Lead {
		t.Fatalf("PUT: %d %s", w.Code, w.Body.String())
	}
	for _, bad := range []string{`{}`, `{"team":[{"agent":"copilot"}]}`, `{"team":[{"agent":"codex"},{"agent":"codex"}]}`} {
		if w := call(t, s, machine, "", "PUT", path, bad); w.Code != 400 {
			t.Errorf("PUT %s: %d, want 400", bad, w.Code)
		}
	}
	if w := call(t, s, machine, "", "GET", "/v1/projects/999/team", ""); w.Code != 404 {
		t.Errorf("unknown project: %d", w.Code)
	}
	w = call(t, s, machine, "", "PUT", path, `{"team":[]}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Team) != 0 {
		t.Fatalf("PUT empty: %d %s", w.Code, w.Body.String())
	}
}

// A task starts the lead in the project's folder with the task first and the
// team after it, named for its part; the lead may then start each teammate
// once, in its own folder and mode. A teammate may not start another, an
// agent off the team is refused, and so is a session in no project.
func TestTeamTaskAndStart(t *testing.T) {
	ctx := context.Background()
	s, st, fa, v, path := projectTeamServer(t)
	if w := call(t, s, machine, "", "POST", path+"/task", `{"task":"Ship the page."}`); w.Code != 409 {
		t.Fatalf("a task with no team: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "PUT", path, `{"team":[{"agent":"codex","role":"content"},{"agent":"claude","role":"landing pages","lead":true}]}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w := call(t, s, machine, "", "POST", path+"/task", `{"task":"Ship the page."}`)
	var started struct {
		SessionID string `json:"session_id"`
		Name      string `json:"name"`
		Kind      string `json:"kind"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &started) != nil || started.Kind != "lead" || started.Name != "Claude Code (lead) · landing pages" {
		t.Fatalf("task: %d %s", w.Code, w.Body.String())
	}
	req := fa.spawns[len(fa.spawns)-1]
	if req["agent"] != "claude" || req["cwd"] != v.Root || !strings.HasPrefix(req["prompt"].(string), "Ship the page.\n\n---\n") {
		t.Fatalf("lead start: %v", req)
	}
	// The lead runs (as a session would after its start) in the project.
	if err := store.UpsertSession(ctx, st.DB(), started.SessionID, store.SessionPatch{Cwd: v.Root, Agent: "claude"}); err != nil {
		t.Fatal(err)
	}

	start := func(from, agent string) (int, string) {
		w := call(t, s, machine, "", "POST", "/v1/team/start", fmt.Sprintf(`{"from":%q,"agent":%q,"task":"Write the copy."}`, from, agent))
		return w.Code, w.Body.String()
	}
	if code, body := start(started.SessionID, "codex"); code != 200 || !strings.Contains(body, `"kind":"teammate"`) {
		t.Fatalf("start codex: %d %s", code, body)
	}
	mate := fa.spawns[len(fa.spawns)-1]
	if mate["agent"] != "codex" || mate["cwd"] != v.Root || mate["name"] != "Codex · content" ||
		!strings.Contains(mate["prompt"].(string), `tell_session (to: "`+started.SessionID+`")`) {
		t.Fatalf("teammate start: %v", mate)
	}
	for _, tc := range []struct{ from, agent, want string }{
		{started.SessionID, "codex", "you started Codex already"},
		{started.SessionID, "claude", "your own part"},
		{started.SessionID, "gemini", "not on this project's team"},
		{"nobody", "codex", "no live session"},
	} {
		if code, body := start(tc.from, tc.agent); code != 409 || !strings.Contains(body, tc.want) {
			t.Errorf("%s → %s: %d %s, want 409 %q", tc.from, tc.agent, code, body, tc.want)
		}
	}
	// The teammate itself cannot start another.
	if err := store.UpsertSession(ctx, st.DB(), "team-2", store.SessionPatch{Cwd: v.Root, Agent: "codex"}); err != nil {
		t.Fatal(err)
	}
	if code, body := start("team-2", "claude"); code != 409 || !strings.Contains(body, "a teammate cannot start another") {
		t.Errorf("teammate starting: %d %s", code, body)
	}
	// A session outside every project has no team.
	if err := store.UpsertSession(ctx, st.DB(), "elsewhere", store.SessionPatch{Cwd: t.TempDir(), Agent: "claude"}); err != nil {
		t.Fatal(err)
	}
	if code, body := start("elsewhere", "codex"); code != 409 || !strings.Contains(body, "no project") {
		t.Errorf("outside a project: %d %s", code, body)
	}
	var got teamView
	if w := call(t, s, machine, "", "GET", path, ""); json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Live) != 2 {
		t.Fatalf("live: %s", w.Body.String())
	}
}
