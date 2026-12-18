package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

func omiEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	dir := t.TempDir()
	e.api.d.Omi = &omi.Service{Store: e.st, Secret: secret.File{Path: filepath.Join(dir, omi.SecretItem.File)}, DataDir: dir}
	return e
}

func TestOmiStatusStartAndCallback(t *testing.T) {
	e := omiEnv(t)
	code, out := brainDo(t, e, "GET", "/v1/omi", nil)
	if code != 200 || out["connected"] != false || out["client_id"] != omi.ClientID || out["host"] != "api.omi.me" {
		t.Fatalf("status %d %v", code, out)
	}
	// Started from anywhere but loopback, the browser could not come back.
	if code, _ := brainDo(t, e, "POST", "/v1/omi/oauth/start", map[string]any{}); code != 403 {
		t.Fatalf("start off loopback: %d", code)
	}
	req := httptest.NewRequest("POST", "/v1/omi/oauth/start", strings.NewReader(`{}`))
	req.Host = "127.0.0.1:22776"
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	var started struct{ AuthURL, Flow string }
	_ = json.Unmarshal(w.Body.Bytes(), &struct {
		A *string `json:"auth_url"`
		F *string `json:"flow"`
	}{&started.AuthURL, &started.Flow})
	u, err := url.Parse(started.AuthURL)
	if err != nil || u.Host != "api.omi.me" || u.Query().Get("redirect_uri") != "http://127.0.0.1:22776/v1/omi/oauth/callback" || started.Flow == "" {
		t.Fatalf("auth url %q flow %q", started.AuthURL, started.Flow)
	}
	// Omi's page sends the browser back cross-site: admitted on loopback,
	// and an unknown state is refused by the handler, not the guard.
	cb := httptest.NewRequest("GET", "/v1/omi/oauth/callback?state=nope&code=x", nil)
	cb.Host = "127.0.0.1:22776"
	cb.RemoteAddr = "127.0.0.1:5555"
	cb.Header.Set("Sec-Fetch-Site", "cross-site")
	w = httptest.NewRecorder()
	e.api.ServeHTTP(w, cb)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "expired or was already used") {
		t.Fatalf("callback: %d %s", w.Code, w.Body)
	}
	// Any other route stays behind the cross-site guard.
	other := httptest.NewRequest("GET", "/v1/omi", nil)
	other.Host = "127.0.0.1:22776"
	other.RemoteAddr = "127.0.0.1:5555"
	other.Header.Set("Sec-Fetch-Site", "cross-site")
	w = httptest.NewRecorder()
	e.api.ServeHTTP(w, other)
	if w.Code != 403 {
		t.Fatalf("cross-site status read: %d", w.Code)
	}
	if code, out := brainDo(t, e, "PUT", "/v1/omi/key", map[string]string{"key": "nope"}); code != 400 {
		t.Fatalf("bad key: %d %v", code, out)
	}
	if code, _ := brainDo(t, e, "POST", "/v1/omi/read", nil); code != 409 {
		t.Fatalf("read while not connected: %d", code)
	}
	if code, out := brainDo(t, e, "DELETE", "/v1/omi?memories=1", nil); code != 200 || out["removed"] != float64(0) {
		t.Fatalf("disconnect: %d %v", code, out)
	}
}

func TestOmiIsMachineOnly(t *testing.T) {
	for _, role := range []string{"viewer", "controller"} {
		t.Run(role, func(t *testing.T) {
			e := newPairEnv(t)
			code, _ := e.codeAs(t, `{"role":"`+role+`"}`)
			dev := e.redeem(t, code)
			for _, req := range [][2]string{{"GET", "/v1/omi"}, {"POST", "/v1/omi/oauth/start"}, {"GET", "/v1/omi/oauth/flow?id=x"},
				{"PUT", "/v1/omi/key"}, {"POST", "/v1/omi/read"}, {"DELETE", "/v1/omi"},
				{"POST", "/v1/omi/more"}, {"GET", "/v1/omi/conversations/1"}, {"GET", "/v1/omi/tasks"}, {"POST", "/v1/omi/tasks/1/issue"}} {
				if w := e.asDevice(req[0], req[1], dev.Token); w.Code != 403 {
					t.Fatalf("%s %s: %d", req[0], req[1], w.Code)
				}
			}
		})
	}
}

func TestOmiMoreAndConversationRoutes(t *testing.T) {
	e := omiEnv(t)
	if code, out := brainDo(t, e, "POST", "/v1/omi/more", map[string]any{"on": true}); code != 409 {
		t.Fatalf("switched on while not connected: %d %v", code, out)
	}
	ctx := context.Background()
	saved, err := store.SaveOmiConversations(ctx, e.st.DB(), []store.OmiConversation{{ID: "c1", Title: "Roof repair quote", Overview: "The roofer can start in January."}}, 1)
	if err != nil || saved.Added != 1 {
		t.Fatalf("%+v %v", saved, err)
	}
	path := "/v1/omi/conversations/" + strconv.FormatInt(saved.Nodes[0], 10)
	if code, out := brainDo(t, e, "GET", path, nil); code != 200 || out["overview"] != "The roofer can start in January." || out["transcript"] != "" {
		t.Fatalf("conversation: %d %v", code, out)
	}
	// Not connected, the summary is still there and the transcript says why not.
	if code, out := brainDo(t, e, "GET", path+"?transcript=1", nil); code != 200 || out["transcript_error"] == nil {
		t.Fatalf("transcript: %d %v", code, out)
	}
	if code, _ := brainDo(t, e, "GET", "/v1/omi/conversations/999", nil); code != 404 {
		t.Fatalf("no such conversation: %d", code)
	}
}

// One to-do makes one issue, however often the button is pressed.
func TestOmiTaskMakesOneIssue(t *testing.T) {
	made := 0
	s, _, _, _, id, _ := githubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/repos/ada/repo/issues" {
			made++
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":9,"html_url":"https://github.com/ada/repo/issues/9"}`))
			return
		}
		fakeRoutes(w, r)
	})
	call(t, s, machine, "", "POST", "/v1/github/connect", `{"source":"token","token":"ghp_good"}`)
	if _, err := store.SaveOmiTasks(context.Background(), s.d.Store.DB(), []store.OmiTask{{OmiID: "t1", Description: "Call the roofer back"}}, 0); err != nil {
		t.Fatal(err)
	}
	list := call(t, s, machine, "", "GET", "/v1/omi/tasks", "")
	var got struct {
		Tasks []store.OmiTask `json:"tasks"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &got); err != nil || len(got.Tasks) != 1 {
		t.Fatalf("tasks %s %v", list.Body, err)
	}
	path := "/v1/omi/tasks/" + strconv.FormatInt(got.Tasks[0].ID, 10) + "/issue"
	body := `{"project_id":` + id + `,"title":"Call the roofer back"}`
	for range 2 {
		if w := call(t, s, machine, "", "POST", path, body); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"url":"https://github.com/ada/repo/issues/9"`) {
			t.Fatalf("issue: %d %s", w.Code, w.Body)
		}
	}
	if made != 1 {
		t.Fatalf("%d issues", made)
	}
	if w := call(t, s, machine, "", "POST", "/v1/omi/tasks/999/issue", body); w.Code != http.StatusNotFound || made != 1 {
		t.Fatalf("no such to-do: %d", w.Code)
	}
}
