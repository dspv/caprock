package api

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
)

func teamServer(t *testing.T) (*httptest.Server, *team.Controller) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "c.db"), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dir := t.TempDir()
	c := &team.Controller{DataDir: dir, Store: st, Secret: secret.File{Path: filepath.Join(dir, team.SecretItem.File)}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)
	srv := httptest.NewServer(New(Deps{Version: "t", Token: "tok", Team: c}))
	t.Cleanup(srv.Close)
	return srv, c
}

func teamCall(t *testing.T, srv *httptest.Server, method, path, body, bearer string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

// On a computer that never joined, every Teams route is a 404 and reload
// starts nothing (ADR-120 §0).
func TestTeamRoutesAre404UntilJoined(t *testing.T) {
	srv, c := teamServer(t)
	for _, r := range [][2]string{{"GET", "/v1/team"}, {"PUT", "/v1/team"}, {"GET", "/v1/team/preview"}, {"POST", "/v1/team/leave"}, {"POST", "/v1/team/live-pass"}, {"GET", "/v1/team/memories"}, {"GET", "/v1/team/proposal?memory=1"}, {"POST", "/v1/team/proposals"}, {"POST", "/v1/team/proposal/compare"}, {"GET", "/v1/team/rule-drafts?dir=/"}, {"POST", "/v1/team/rule-drafts"}, {"GET", "/v1/team/given?session=s"}} {
		if code, _ := teamCall(t, srv, r[0], r[1], `{}`, ""); code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r[0], r[1], code)
		}
	}
	if code, _ := teamCall(t, srv, "POST", "/v1/team/reload", "", ""); code != http.StatusUnauthorized {
		t.Errorf("reload without the token = %d", code)
	}
	if code, body := teamCall(t, srv, "POST", "/v1/team/reload", "", "tok"); code != 200 || !strings.Contains(body, `"running":false`) || c.Running() {
		t.Errorf("reload on a solo computer: %d %s", code, body)
	}
}

func TestTeamRoutesAfterJoining(t *testing.T) {
	srv, c := teamServer(t)
	if err := team.Save(c.DataDir, team.State{Server: "https://teams.example.com", Team: "Platform", MachineID: "m", Report: true, Receive: true}); err != nil {
		t.Fatal(err)
	}
	if code, body := teamCall(t, srv, "POST", "/v1/team/reload", "", "tok"); code != 200 || !strings.Contains(body, `"running":true`) {
		t.Fatalf("reload: %d %s", code, body)
	}
	code, body := teamCall(t, srv, "GET", "/v1/team", "", "")
	if code != 200 || !strings.Contains(body, `"team":"Platform"`) || strings.Contains(body, "secret") {
		t.Errorf("view: %d %s", code, body)
	}
	if code, body := teamCall(t, srv, "PUT", "/v1/team", `{"hide_email":true}`, ""); code != 200 || !strings.Contains(body, `"hide_email":true`) {
		t.Errorf("patch: %d %s", code, body)
	}
	if code, body := teamCall(t, srv, "GET", "/v1/team/preview", "", ""); code != 200 || !strings.Contains(body, `"pages":[]`) {
		t.Errorf("preview: %d %s", code, body)
	}
}
