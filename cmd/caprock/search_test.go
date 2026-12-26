package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSearchGroupsBySession(t *testing.T) {
	at := func(h int) int64 { return time.Date(2026, 12, 24, h, 5, 0, 0, time.Local).UnixMilli() }
	body := fmt.Sprintf(`[
		{"session_id":"a","ts":%d,"agent":"claude","project":"shop","title":"Fix sign-in","line":"The SSO redirect loops.","matched_in":"reply","resume":"cd \"/w/shop\" && claude --resume a"},
		{"session_id":"b","ts":%d,"agent":"codex","project":"notes","line":"A cookie is missing.","matched_in":"question","no_resume":"Still running."},
		{"session_id":"a","ts":%d,"agent":"claude","project":"shop","title":"Fix sign-in","line":"SSO is next.","matched_in":"reply","resume":"cd \"/w/shop\" && claude --resume a"}]`, at(14), at(12), at(9))
	var asked string
	fakeDaemon(t, map[string]http.HandlerFunc{"/v1/search": answers(body, &asked)})
	out, err := runCLI(t, "search", "SSO", "redirect", "--agent", "claude", "--project", "shop", "--since", "7d", "--limit", "3")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "agent=claude&limit=3&project=shop&q=SSO+redirect&since=7d" {
		t.Errorf("asked %q", asked)
	}
	want := `claude · shop · Fix sign-in
  2026-12-24 14:05  The SSO redirect loops.
  2026-12-24 09:05  SSO is next.
  session  a
  resume   cd "/w/shop" && claude --resume a

codex · notes
  2026-12-24 12:05  (answers your question) A cookie is missing.
  session  b
  resume   not possible: Still running.

The newest 3. --limit shows more; --project, --agent and --since narrow it.
`
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}

	out, err = runCLI(t, "search", "SSO", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []searchJSON
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Resume != `cd "/w/shop" && claude --resume a` || rows[1].MatchedIn != "question" || rows[0].Time != time.UnixMilli(at(14)).Format(time.RFC3339) {
		t.Errorf("--json: %+v", rows)
	}
	if !strings.Contains(out, "&&") {
		t.Errorf("--json escapes the command it is copied from:\n%s", out)
	}
}

func TestSearchFindsNothing(t *testing.T) {
	fakeDaemon(t, map[string]http.HandlerFunc{"/v1/search": answers(`[]`, nil)})
	if out, err := runCLI(t, "search", "zzz"); err != nil || out != "Nothing found for \"zzz\".\n" {
		t.Errorf("%v: %q", err, out)
	}
	if out, err := runCLI(t, "search", "zzz", "--json"); err != nil || strings.TrimSpace(out) != "[]" {
		t.Errorf("--json: %v: %q", err, out)
	}
	if _, err := runCLI(t, "search", " "); err == nil {
		t.Error("searched for nothing")
	}
}
