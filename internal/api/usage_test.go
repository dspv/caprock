package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// refusal is the error a request answers with, and its code.
func (e *env) refusal(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(e.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

// The figures start where the range says, and by the same day count as the
// dashboard's ranges: "7d" is today and the six days before it.
func TestUsageStartsWhereItWasAsked(t *testing.T) {
	e := newEnv(t)
	for _, day := range []int{0, 6, 7, 40} {
		ev := &event.Event{SessionID: "s1", Source: event.SourceTranscript, Kind: event.KindTurnAssistant, Model: "claude-opus-5",
			Key: "m" + time.Duration(day).String(), Ts: e.now.AddDate(0, 0, -day), Tokens: &event.TokenDelta{In: 1}, Payload: json.RawMessage(`{}`)}
		if _, err := e.rec.Record(context.Background(), ev, rollup.SessionInfo{Cwd: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
	}
	for since, want := range map[string]int64{"": 3, "7d": 2, "8d": 3, "today": 1, "1h": 1, "all": 4, "2026-08-11": 3, "2026-08-12": 2} {
		var u UsageResponse
		if code := e.get(t, "/v1/usage?by=day&since="+since, &u); code != http.StatusOK {
			t.Fatalf("since %q: status %d", since, code)
		}
		if u.Total.TokensIn != want || int64(len(u.Rows)) != want {
			t.Errorf("since %q: %d tokens on %d days, want %d", since, u.Total.TokensIn, len(u.Rows), want)
		}
		if wantRec := e.now.AddDate(0, 0, -40).UnixMilli(); u.RecordsFromMs != wantRec || u.Pricing == "" {
			t.Errorf("since %q: records from %d, pricing %q", since, u.RecordsFromMs, u.Pricing)
		}
	}
}

// A range or a grouping it cannot read is refused, never answered with
// another one: the wrong figures would look like the right ones.
func TestUsageAndSearchRefuseWhatTheyCannotRead(t *testing.T) {
	e := newEnv(t)
	for path, want := range map[string]string{
		"/v1/usage?since=yesterday":    "2026-12-01",
		"/v1/usage?since=-3h":          "7d",
		"/v1/usage?since=0d":           "7d",
		"/v1/usage?since=2030-01-01":   "future",
		"/v1/usage?by=week":            "project, session, agent, model, day, pr",
		"/v1/search?q=%20":             "words",
		"/v1/search?q=a&agent=nobody":  "unknown agent",
		"/v1/search?q=a&since=forever": "2026-12-01",
		"/v1/search?q=a&limit=0":       "1 to 200",
		"/v1/search?q=a&limit=201":     "1 to 200",
	} {
		if code, body := e.refusal(t, path); code != http.StatusBadRequest || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s; want 400 naming %q", path, code, body, want)
		}
	}
}

func TestSearchSaysWhoSaidItAndHowToGetBack(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dir := t.TempDir()
	kept := filepath.Join(t.TempDir(), "kept.jsonl")
	if err := os.WriteFile(kept, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.note(t, "kept", "Intro.\nThe SSO redirect loops.\nMore.", e.now)
	e.note(t, "deleted", "sso again", e.now.Add(-time.Hour))
	e.note(t, "deleted", "SSO first", e.now.Add(-48*time.Hour))
	e.note(t, "cx", "sso in codex", e.now.Add(-2*time.Hour))
	for id, p := range map[string]store.SessionPatch{
		"kept":    {Cwd: dir, TranscriptPath: kept},
		"deleted": {Cwd: dir, TranscriptPath: filepath.Join(dir, "deleted.jsonl")},
		"cx":      {Agent: "codex"},
	} {
		p.LastEventAt = e.now.UnixMilli()
		if err := store.UpsertSession(ctx, e.st.DB(), id, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.SetName(ctx, e.st.DB(), "kept", "Sign-in"); err != nil {
		t.Fatal(err)
	}

	var hits []SearchHit
	if code := e.get(t, "/v1/search?q=sso", &hits); code != http.StatusOK || len(hits) != 4 {
		t.Fatalf("status %d, %d hits: %+v", code, len(hits), hits)
	}
	by := map[string]SearchHit{}
	for _, h := range hits {
		by[h.SessionID] = h
	}
	if h := by["kept"]; h.Agent != "claude" || h.Title != "Sign-in" || h.Line != "The SSO redirect loops." || h.MatchedIn != "reply" ||
		!strings.HasSuffix(h.Resume, "claude --resume kept") || h.NoResume != "" {
		t.Errorf("a session that can be resumed: %+v", h)
	}
	if h := by["deleted"]; h.Resume != "" || !strings.Contains(h.NoResume, "deleted its transcript") {
		t.Errorf("a session whose transcript is gone: %+v", h)
	}
	if h := by["cx"]; h.Agent != "codex" {
		t.Errorf("a Codex session: %+v", h)
	}

	for query, want := range map[string]int{
		"agent=codex": 1, "agent=claude": 3, "since=1d": 3, "since=2026-08-17": 3, "limit=2": 2,
		"project=PROJ-cx": 1, "project=none": 0,
	} {
		var got []SearchHit
		if code := e.get(t, "/v1/search?q=sso&"+query, &got); code != http.StatusOK || len(got) != want {
			t.Errorf("%s: status %d, %d hits, want %d", query, code, len(got), want)
		}
	}
}
