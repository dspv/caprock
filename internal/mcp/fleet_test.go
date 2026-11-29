package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/store"
)

// fakeDaemon answers each GET path with the given value as JSON, and 404
// otherwise; it fails the test on any other method.
func fakeDaemon(t *testing.T, routes map[string]any) map[string]Tool {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is ever sent", r.Method, r.URL.Path)
		}
		v, ok := routes[r.URL.Path]
		if !ok {
			http.Error(w, `{"error":"no such thing"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}))
	t.Cleanup(srv.Close)
	tl := &tools{c: &Client{Base: func() (string, error) { return srv.URL, nil }}, cwd: t.TempDir(), now: time.Now, parents: func() []int { return nil }}
	out := map[string]Tool{}
	for _, x := range tl.list() {
		out[x.Name] = x
	}
	return out
}

func TestWhoamiByParentPID(t *testing.T) {
	f := newFixture(t)
	// The nearest parent is a launcher Caprock never saw; the agent is above it.
	out, msg := callTool(t, f.toolsWith(f.repo, 999_999, fixturePID), "whoami", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	if out["session_id"] != "s-new" || out["matched_by"] != "parent_pid" || out["project"] != f.project || out["branch"] != "main" || out["agent"] != "claude" {
		t.Errorf("whoami %v", out)
	}
	if out["controllable"] != false || out["started_by_caprock"] != false {
		t.Errorf("a session Caprock did not start is not controllable: %v", out)
	}
	if !strings.Contains(out["caprock_offers"].(string), "fleet") {
		t.Errorf("offers: %v", out["caprock_offers"])
	}
	if _, ok := out["pid"]; ok {
		t.Error("whoami returns a pid")
	}
}

// An unknown parent falls back to the newest live session in the
// directory, and says it is a guess.
func TestWhoamiUnknownPIDFallsBackToDirectory(t *testing.T) {
	f := newFixture(t)
	out, msg := callTool(t, f.toolsWith(f.repo, 99_999), "whoami", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	if out["session_id"] != "s-new" || out["matched_by"] != "directory" || !strings.Contains(out["note"].(string), "2 live sessions") {
		t.Errorf("whoami %v", out)
	}
}

// No parent to read (the case on a system that will not say) and a
// directory with no session: unknown, not an error.
func TestWhoamiUnknown(t *testing.T) {
	f := newFixture(t)
	out, msg := callTool(t, f.toolsWith(t.TempDir()), "whoami", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	if out["session_id"] != "" || out["matched_by"] != "none" || out["note"] == nil || out["caprock_offers"] == nil {
		t.Errorf("whoami %v", out)
	}
}

func TestFleet(t *testing.T) {
	f := newFixture(t)
	out, msg := f.call(t, "fleet", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	h := out["headline"].(map[string]any)
	if h["live"].(float64) != 3 || h["stuck"].(float64) != 1 {
		t.Errorf("headline %v", h)
	}
	agents := out["agents"].([]any)
	first := agents[0].(map[string]any)
	if first["session_id"] != "s-new" || first["state"] != "stuck" || first["stuck"] != true || first["waits_for"] == nil {
		t.Errorf("first agent %v", first)
	}
	if _, ok := first["dir"]; ok {
		t.Error("short answer carries dir")
	}
	needs := out["needs_you"].([]any)
	if len(needs) != 1 || needs[0].(map[string]any)["kind"] != "loop" {
		t.Fatalf("needs %v", needs)
	}
	if _, ok := needs[0].(map[string]any)["detail"]; ok {
		t.Error("short answer carries a need's detail")
	}

	out, msg = f.call(t, "fleet", map[string]any{"detail": "long"})
	if msg != "" {
		t.Fatal(msg)
	}
	n := out["needs_you"].([]any)[0].(map[string]any)
	if !strings.Contains(n["detail"].(string), "[redacted: ") {
		t.Errorf("long need detail %v", n)
	}
	if a := out["agents"].([]any)[0].(map[string]any); a["dir"] == nil || a["cost_today_usd"] == nil || a["last_activity_at"] == nil {
		t.Errorf("long agent %v", a)
	}

	out, _ = f.call(t, "fleet", map[string]any{"project": "elsewhere"})
	if a := out["agents"].([]any); len(a) != 1 || a[0].(map[string]any)["session_id"] != "s-other" {
		t.Errorf("one project %v", a)
	}
	out, _ = f.call(t, "fleet", map[string]any{"project": "nope"})
	if len(out["agents"].([]any)) != 0 || !strings.Contains(out["note"].(string), "elsewhere") {
		t.Errorf("unknown project %v", out)
	}
	if _, msg := f.call(t, "fleet", map[string]any{"detail": "medium"}); !strings.Contains(msg, "short") {
		t.Errorf("bad detail: %q", msg)
	}
}

// A fleet larger than a page is cut to a count, each line clipped; one whose
// lines are long is cut further, between whole items, to fit the cap.
func TestFleetTrims(t *testing.T) {
	digest := func(title string) map[string]any {
		var agents, needs []map[string]any
		for i := range 150 {
			agents = append(agents, map[string]any{"session_id": fmt.Sprintf("s%d", i), "project": "p", "dir": "/tmp/" + title, "agent": "claude",
				"title": title, "state": "waiting", "now": title, "plan": map[string]any{"done": 1, "total": 3, "current": title}})
		}
		for i := range 80 {
			needs = append(needs, map[string]any{"kind": "question", "session_id": fmt.Sprintf("s%d", i), "project": "p", "title": title, "detail": strings.Repeat(title, 5)})
		}
		return map[string]any{"agents": agents, "needs_you": needs, "projects": []any{map[string]any{"name": "p", "live": 150}}}
	}
	ts := fakeDaemon(t, map[string]any{"/v1/jarvis": digest("Fix the login flow")})
	out, msg := callTool(t, ts, "fleet", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	if len(out["agents"].([]any)) != fleetAgentsShort || out["agents_not_shown"].(float64) != 150-fleetAgentsShort {
		t.Errorf("agents %d, not shown %v", len(out["agents"].([]any)), out["agents_not_shown"])
	}
	if len(out["needs_you"].([]any)) != fleetNeeds || out["needs_not_shown"].(float64) != 30 {
		t.Errorf("needs %d, not shown %v", len(out["needs_you"].([]any)), out["needs_not_shown"])
	}

	ts = fakeDaemon(t, map[string]any{"/v1/jarvis": digest(strings.Repeat("ω", 400))})
	for _, detail := range []string{"short", "long"} {
		out, msg := callTool(t, ts, "fleet", map[string]any{"detail": detail})
		if msg != "" {
			t.Fatalf("%s: %s", detail, msg)
		}
		shown := len(out["agents"].([]any))
		left, _ := out["agents_not_shown"].(float64)
		if shown == 0 || shown+int(left) != 150 {
			t.Errorf("%s: %d shown + %v not shown, want 150", detail, shown, left)
		}
		a := out["agents"].([]any)[0].(map[string]any)
		if utf8.RuneCountInString(a["title"].(string)) > fleetLineRunes+1 || utf8.RuneCountInString(a["waits_for"].(string)) > fleetLineRunes+1 {
			t.Errorf("%s: lines not clipped: %v", detail, a)
		}
	}
}

func TestProjectState(t *testing.T) {
	f := newFixture(t)
	if _, _, err := store.InsertBrainNode(context.Background(), f.st.DB(), store.BrainNode{Kind: store.BrainQuestion, Title: "Should tokens refresh on the phone too?",
		Source: store.BrainSource{Project: f.project}}, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	out, msg := f.call(t, "project_state", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	if out["project"] != f.project {
		t.Errorf("project %v", out["project"])
	}
	decs := out["decisions"].([]any)
	if len(decs) != 1 || decs[0].(map[string]any)["title"] != "Refresh SSO tokens early" {
		t.Errorf("decisions %v", decs)
	}
	qs := out["open_questions"].([]any)
	if len(qs) != 1 || !strings.Contains(qs[0].(map[string]any)["title"].(string), "phone") {
		t.Errorf("questions %v", qs)
	}
	p := out["newest_passage"].(map[string]any)
	if p["session_id"] != "s-new" || p["text"] != "Let me check that" {
		t.Errorf("passage %v", p)
	}
	live := out["live_sessions"].([]any)
	if len(live) != 2 {
		t.Errorf("live %v", live)
	}
	if ci := out["ci"].(map[string]any); ci["error"] == nil {
		t.Errorf("ci without a remote: %v", ci)
	}

	out, msg = f.call(t, "project_state", map[string]any{"project": "elsewhere"})
	if msg != "" {
		t.Fatal(msg)
	}
	if d := out["decisions"].([]any); len(d) != 1 || d[0].(map[string]any)["title"] != "Paginate with cursors" {
		t.Errorf("elsewhere decisions %v", d)
	}
	if l := out["live_sessions"].([]any); len(l) != 1 || l[0].(map[string]any)["session_id"] != "s-other" {
		t.Errorf("elsewhere live %v", l)
	}
	if p := out["newest_passage"].(map[string]any); !strings.Contains(p["text"].(string), "pagination") {
		t.Errorf("elsewhere passage %v", p)
	}
	if _, msg := f.call(t, "project_state", map[string]any{"project": "no-such-project"}); !strings.Contains(msg, "no project named") {
		t.Errorf("unknown project: %q", msg)
	}
}

func TestLimits(t *testing.T) {
	reset := time.Now().Add(90 * time.Minute).Unix()
	ts := fakeDaemon(t, map[string]any{"/v1/stats/limits": map[string]any{
		"rate_limits":       map[string]any{"five_hour": map[string]any{"used_percentage": 62.456, "resets_at": reset, "forecast": "~1h to limit at current pace", "limit_at": time.Now().Add(time.Hour).UnixMilli()}},
		"codex_rate_limits": map[string]any{"seven_day": map[string]any{"used_percentage": 10, "resets_at": time.Now().Add(-time.Hour).Unix(), "observed_at": time.Now().Add(-2 * time.Hour).UnixMilli()}},
	}})
	out, msg := callTool(t, ts, "limits", map[string]any{})
	if msg != "" {
		t.Fatal(msg)
	}
	w := out["claude"].(map[string]any)["five_hour"].(map[string]any)
	if w["used_percent"].(float64) != 62.46 || w["resets_in_min"].(float64) < 88 || w["forecast"] == nil || w["limit_at"] == nil {
		t.Errorf("claude five hour %v", w)
	}
	cw := out["codex"].(map[string]any)["seven_day"].(map[string]any)
	if cw["observed_at"] == nil || cw["note"] == nil || cw["resets_in_min"] != nil {
		t.Errorf("codex seven day (reset passed) %v", cw)
	}

	f := newFixture(t)
	out, msg = f.call(t, "limits", map[string]any{})
	if msg != "" || out["claude"] != nil || !strings.Contains(out["note"].(string), "no plan window") {
		t.Errorf("no windows: %v %s", out, msg)
	}
}

func TestSessionPlan(t *testing.T) {
	var items []map[string]any
	for i := range 60 {
		st := "pending"
		switch {
		case i < 3:
			st = "completed"
		case i == 3:
			st = "cancelled"
		case i == 5:
			st = "in_progress"
		}
		items = append(items, map[string]any{"id": fmt.Sprint(i), "text": fmt.Sprintf("step %d", i), "status": st})
	}
	ts := fakeDaemon(t, map[string]any{"/v1/sessions/s1/todos": map[string]any{"items": items, "updated_at": time.Now().UnixMilli()}})
	out, msg := callTool(t, ts, "session_plan", map[string]any{"session_id": "s1"})
	if msg != "" {
		t.Fatal(msg)
	}
	if out["done"].(float64) != 3 || out["total"].(float64) != 59 || out["current"] != "step 5" {
		t.Errorf("plan %v %v %v", out["done"], out["total"], out["current"])
	}
	if len(out["items"].([]any)) != planItems || out["items_not_shown"].(float64) != 10 {
		t.Errorf("items %d, not shown %v", len(out["items"].([]any)), out["items_not_shown"])
	}
	if _, msg := callTool(t, ts, "session_plan", map[string]any{"session_id": "../x"}); msg == "" {
		t.Error("a path in session_id was sent")
	}

	f := newFixture(t)
	out, msg = f.call(t, "session_plan", map[string]any{"session_id": "s-new"})
	if msg != "" || len(out["items"].([]any)) != 0 || out["note"] == nil {
		t.Errorf("no list: %v %s", out, msg)
	}
}
