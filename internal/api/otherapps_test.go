package api

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/dspv/caprock/internal/otherapps"
)

func TestOtherAppsEndpoint(t *testing.T) {
	e := newEnv(t)
	if code := e.get(t, "/v1/other-apps", nil); code != http.StatusNotImplemented {
		t.Fatalf("without a scanner: %d", code)
	}
	if _, err := e.st.DB().Exec(`INSERT INTO sessions(session_id, agent, status, cwd, last_event_at) VALUES ('from-orca', 'claude', 'ended', '/no/such/folder', 1)`); err != nil {
		t.Fatal(err)
	}
	e.api.d.OtherApps = func(context.Context) (otherapps.Report, error) {
		return otherapps.Report{Sessions: 1, Recent: []otherapps.Session{
			{SessionID: "from-orca", Agent: "claude", Source: otherapps.Orca, SourceName: "Orca"},
			{SessionID: "not-in-the-store", Agent: "claude", Source: otherapps.ClaudeCode},
		}}, nil
	}
	var v OtherAppsView
	if code := e.get(t, "/v1/other-apps", &v); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if v.Sessions != 1 || len(v.Recent) != 2 || v.Sources == nil {
		t.Fatalf("view = %+v", v)
	}
	// The same resume answer as the session's own page: here, its folder is gone.
	if r := v.Recent[0].Resume; r == nil || r.OK || r.Reason == "" {
		t.Fatalf("resume = %+v", r)
	}
	if v.Recent[1].Resume != nil {
		t.Fatalf("a session the store does not hold has no resume: %+v", v.Recent[1].Resume)
	}
	if v.Open == nil || v.History == nil {
		t.Fatalf("open and history are lists, never null: %+v", v)
	}
}

// A Codex session the other app has not ended is never a bare refusal: the
// row says where it is open, why there is no copy, and what to do.
func TestNotEndedInAppSaysWhyAndWhatToDo(t *testing.T) {
	info := &ResumeInfo{Reason: stillRunningReason("Codex"), Command: "codex resume x"}
	notEndedInApp(info, "Codex app")
	want := "Not ended in the Codex app yet. Caprock does not open a live Codex session as a copy (it would count its whole cost twice), so continue it here once it has ended there."
	if info.OK || info.Reason != want || info.Command == "" {
		t.Fatalf("info = %+v", info)
	}
	other := &ResumeInfo{Reason: "The folder it ran in no longer exists: /x"}
	notEndedInApp(other, "Codex app")
	if other.Reason != "The folder it ran in no longer exists: /x" {
		t.Fatalf("other reasons are left as they are: %q", other.Reason)
	}
	notEndedInApp(nil, "Orca")
}

func TestCodexHistoryEndpoint(t *testing.T) {
	e := newEnv(t)
	if code := e.get(t, "/v1/other-apps/codex-history/th-1", nil); code != http.StatusNotImplemented {
		t.Fatalf("without a reader: %d", code)
	}
	e.api.d.CodexHistory = func(_ context.Context, id string) ([]otherapps.HistoryItem, bool, error) {
		if id != "th-1" {
			return nil, false, nil
		}
		return []otherapps.HistoryItem{{Role: "user", Text: "Tidy the heron module", At: 1}}, true, nil
	}
	var v CodexHistoryView
	if code := e.get(t, "/v1/other-apps/codex-history/th-1", &v); code != http.StatusOK || len(v.Items) != 1 || v.ID != "th-1" {
		t.Fatalf("status %d, %+v", code, v)
	}
	if code := e.get(t, "/v1/other-apps/codex-history/th-2", nil); code != http.StatusNotFound {
		t.Fatalf("unknown thread: %d", code)
	}
}

func TestOtherAppsSwitchesInSettings(t *testing.T) {
	e := newEnv(t)
	if code := e.putSettings(t, map[string]any{"other_apps_off": []string{"orca", "t3code", "orca"}}); code != http.StatusOK {
		t.Fatalf("save: %d", code)
	}
	if got := e.settings.Get().OtherAppsOff; !slices.Equal(got, []string{"orca", "t3code"}) {
		t.Fatalf("saved %v", got)
	}
	// The agents' own history has no switch here.
	if code := e.putSettings(t, map[string]any{"other_apps_off": []string{"claude-code"}}); code != http.StatusBadRequest {
		t.Fatalf("claude-code: %d", code)
	}
	if code := e.putSettings(t, map[string]any{"neighbours": true}); code != http.StatusOK {
		t.Fatalf("unrelated save: %d", code)
	}
	if got := e.settings.Get().OtherAppsOff; !slices.Equal(got, []string{"orca", "t3code"}) {
		t.Fatalf("an unrelated save changed it: %v", got)
	}
}
