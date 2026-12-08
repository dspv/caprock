package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/store"
)

func putTabs(t *testing.T, e *env, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, e.srv.URL+"/v1/tabs", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// PUT /v1/tabs hands the viewer's whole list on, trimmed and once each, and
// refuses a request with no viewer or too many sessions.
func TestPutTabsKeepsTheViewersList(t *testing.T) {
	e := newEnv(t)
	if code := putTabs(t, e, `{"viewer":"v1","sessions":["a"]}`); code != http.StatusNotImplemented {
		t.Fatalf("without a keeper: %d, want 501", code)
	}
	var gotViewer string
	var got []string
	e.api.d.OpenTabs = func(viewer string, ids []string) error { gotViewer, got = viewer, ids; return nil }
	if code := putTabs(t, e, `{"viewer":"v1","sessions":["a"," b ","a",""]}`); code != http.StatusNoContent {
		t.Fatalf("PUT: %d", code)
	}
	if gotViewer != "v1" || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("kept %q %v", gotViewer, got)
	}
	if code := putTabs(t, e, `{"viewer":"v1","sessions":[]}`); code != http.StatusNoContent || len(got) != 0 {
		t.Fatalf("an empty list: %d %v", code, got)
	}
	many := `{"viewer":"v1","sessions":["` + strings.Repeat(`x","`, maxTabSessions) + `y"]}`
	for _, bad := range []string{`{"sessions":["a"]}`, `{"viewer":"` + strings.Repeat("v", 65) + `"}`, many, `nope`} {
		if code := putTabs(t, e, bad); code != http.StatusBadRequest {
			t.Fatalf("%.40s answered %d, want 400", bad, code)
		}
	}
}

// GET /v1/tabs answers with the reported list as it came, and the sessions
// among it in the same order; a file's key, an unknown id and a shell are
// not rows. A paired phone, viewer or controller, may read it.
func TestGetTabsKeepsTheStripOrder(t *testing.T) {
	e := newEnv(t)
	if code := e.get(t, "/v1/tabs", nil); code != http.StatusNotImplemented {
		t.Fatalf("without a keeper: %d, want 501", code)
	}
	known := false
	reported := []string{"b", "file:/x.md", "sh-1", "gone", "a"}
	e.api.d.LatestTabs = func() ([]string, int64, bool) {
		if !known {
			return nil, 0, false
		}
		return reported, 1234, true
	}
	e.api.d.Shells = &fakeShells{}
	var ans TabsAnswer
	if code := e.get(t, "/v1/tabs", &ans); code != http.StatusOK || ans.Known || ans.Sessions == nil || ans.Items == nil || len(ans.Items) != 0 {
		t.Fatalf("nothing reported: %d %+v", code, ans)
	}
	ctx := context.Background()
	for i, id := range []string{"a", "b", "sh-1"} {
		if err := store.UpsertSession(ctx, e.st.DB(), id, store.SessionPatch{Agent: "claude", StartedAt: int64(1000 + i), LastEventAt: int64(5000 - i)}); err != nil {
			t.Fatal(err)
		}
	}
	known = true
	ans = TabsAnswer{}
	if code := e.get(t, "/v1/tabs", &ans); code != http.StatusOK || !ans.Known || ans.At != 1234 {
		t.Fatalf("GET: %d %+v", code, ans)
	}
	if !slices.Equal(ans.Sessions, reported) {
		t.Fatalf("sessions %v, want %v", ans.Sessions, reported)
	}
	var rows []string
	for _, s := range ans.Items {
		rows = append(rows, s.SessionID)
	}
	if !slices.Equal(rows, []string{"b", "a"}) {
		t.Fatalf("rows %v, want [b a]", rows)
	}

	s, _, viewer, controller := pairedPhones(t, e.api.d)
	for _, tok := range []string{viewer.Token, controller.Token} {
		r := phoneRequest("GET /v1/tabs", tok)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var got TabsAnswer
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Items) != 2 || got.Items[0].SessionID != "b" {
			t.Fatalf("a paired phone: %d %s", w.Code, w.Body)
		}
	}
	if got, _ := s.gate(phoneRequest("PUT /v1/tabs", viewer.Token)); got != http.StatusForbidden {
		t.Fatalf("a viewer phone may report tabs: %d", got)
	}
}

// memPendingTabs is the daemon's keeper of pending opens, in memory.
type memPendingTabs struct {
	mu   sync.Mutex
	list []PendingTab
}

func (m *memPendingTabs) AddPending(p PendingTab) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = append(m.list, p)
	return nil
}

func (m *memPendingTabs) Pending() []PendingTab {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.list)
}

func (m *memPendingTabs) ClaimPending(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := slices.IndexFunc(m.list, func(p PendingTab) bool { return p.SessionID == id })
	if at < 0 {
		return false
	}
	m.list = slices.Delete(m.list, at, at+1)
	return true
}

// POST /v1/agents with open_tab keeps a pending open for the new session,
// tells this computer's windows with a local-only tab_open frame, and says
// so in its answer; the field never reaches the agent. GET /v1/tabs/pending
// lists it until one window claims it, drops a session that ended, and is
// the machine's alone.
func TestSpawnOpenTabLeavesAPendingOpen(t *testing.T) {
	e := newEnv(t)
	fa := &fakeAgents{avail: true, held: map[string]bool{"new-session": true}}
	e.api.d.Agents = fa
	do := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, _ := do("GET", "/v1/tabs/pending", ""); code != http.StatusNotImplemented {
		t.Fatalf("without a keeper: %d, want 501", code)
	}
	// A daemon that keeps none starts the session and does not claim it opened a tab.
	if code, out := do("POST", "/v1/agents", `{"cwd":"/tmp/x","open_tab":true}`); code != 200 || out["open_tab"] != nil {
		t.Fatalf("without a keeper: %d %v", code, out)
	}
	keep := &memPendingTabs{}
	e.api.d.PendingTabs = keep
	if code, _ := do("POST", "/v1/agents", `{"cwd":"/tmp/x","open_tab":"yes"}`); code != http.StatusBadRequest {
		t.Fatalf("open_tab must be a boolean: %d", code)
	}
	sub := e.bus.Subscribe(16)
	defer sub.Unsubscribe()
	code, out := do("POST", "/v1/agents", `{"cwd":"/tmp/x","name":"Nightly","open_tab":true}`)
	if code != 200 || out["open_tab"] != true || out["session_id"] != "new-session" || out["name"] != "Nightly" {
		t.Fatalf("spawn: %d %v", code, out)
	}
	if _, handed := fa.spawns[len(fa.spawns)-1]["open_tab"]; handed {
		t.Fatalf("open_tab reached the agent: %v", fa.spawns[len(fa.spawns)-1])
	}
	select {
	case f := <-sub.C:
		p, ok := f.Data.(PendingTab)
		if f.Type != bus.FrameTabOpen || !f.LocalOnly || !ok || p.SessionID != "new-session" || p.Name != "Nightly" || p.Cwd != "/tmp/x" {
			t.Fatalf("frame %+v", f)
		}
	default:
		t.Fatal("no tab_open frame")
	}
	// Without open_tab nothing is kept.
	if code, out := do("POST", "/v1/agents", `{"cwd":"/tmp/x","open_tab":false}`); code != 200 || out["open_tab"] != nil || len(keep.Pending()) != 1 {
		t.Fatalf("open_tab false: %d %v %v", code, out, keep.Pending())
	}

	var ans PendingTabsAnswer
	if code := e.get(t, "/v1/tabs/pending", &ans); code != 200 || len(ans.Pending) != 1 || ans.Pending[0].SessionID != "new-session" {
		t.Fatalf("pending: %d %+v", code, ans)
	}
	if code, out := do("POST", "/v1/tabs/pending/new-session/claim", ""); code != 200 || out["claimed"] != true {
		t.Fatalf("first claim: %d %v", code, out)
	}
	if code, out := do("POST", "/v1/tabs/pending/new-session/claim", ""); code != 200 || out["claimed"] != false {
		t.Fatalf("second claim: %d %v", code, out)
	}

	// A session that ended, in the store or with its process gone, is dropped.
	ctx := context.Background()
	if err := store.UpsertSession(ctx, e.st.DB(), "ended", store.SessionPatch{Agent: "claude", StartedAt: 1, LastEventAt: 2, Status: store.StatusEnded}); err != nil {
		t.Fatal(err)
	}
	fa.held["ended"] = true
	for _, id := range []string{"ended", "gone", "new-session"} {
		_ = keep.AddPending(PendingTab{SessionID: id})
	}
	ans = PendingTabsAnswer{}
	if code := e.get(t, "/v1/tabs/pending", &ans); code != 200 || len(ans.Pending) != 1 || ans.Pending[0].SessionID != "new-session" {
		t.Fatalf("ended ones listed: %d %+v", code, ans)
	}
	if ids := keep.Pending(); len(ids) != 1 {
		t.Fatalf("ended ones kept: %+v", ids)
	}

	// A phone neither lists nor claims them.
	s, _, viewer, controller := pairedPhones(t, e.api.d)
	for _, tok := range []string{viewer.Token, controller.Token} {
		for _, route := range []string{"GET /v1/tabs/pending", "POST /v1/tabs/pending/{id}/claim"} {
			if got, _ := s.gate(phoneRequest(route, tok)); got != http.StatusForbidden {
				t.Fatalf("a phone reached %s: %d", route, got)
			}
		}
	}
}

func TestEndIdleSettingValidates(t *testing.T) {
	e := newEnv(t)
	for _, ok := range []string{"2h", "12h", "24h", "never"} {
		if code := e.putSettings(t, map[string]any{"end_idle_after": ok}); code != http.StatusOK {
			t.Fatalf("%q: %d", ok, code)
		}
	}
	var st Settings
	if code := e.get(t, "/v1/settings", &st); code != http.StatusOK || st.EndIdleAfter != "never" {
		t.Fatalf("GET: %d %q", code, st.EndIdleAfter)
	}
	for _, bad := range []string{"1h", "", "off"} {
		if code := e.putSettings(t, map[string]any{"end_idle_after": bad}); code != http.StatusBadRequest {
			t.Fatalf("%q answered %d, want 400", bad, code)
		}
	}
}
