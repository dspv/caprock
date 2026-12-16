package api

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/omi"
	"github.com/dspv/caprock/internal/secret"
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
				{"PUT", "/v1/omi/key"}, {"POST", "/v1/omi/read"}, {"DELETE", "/v1/omi"}} {
				if w := e.asDevice(req[0], req[1], dev.Token); w.Code != 403 {
					t.Fatalf("%s %s: %d", req[0], req[1], w.Code)
				}
			}
		})
	}
}
