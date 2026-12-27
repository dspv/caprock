package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/config"
)

// answers serves one body, and keeps the query it was asked with.
func answers(body string, asked *string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if asked != nil {
			*asked = r.URL.Query().Encode()
		}
		_, _ = w.Write([]byte(body))
	}
}

func msOf(t *testing.T, day string) int64 {
	t.Helper()
	d, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return d.Add(12 * time.Hour).UnixMilli()
}

func usageBody(t *testing.T, by, from, records, rows, total string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"by": by, "from_ms": msOf(t, from), "records_from_ms": msOf(t, records),
		"pricing_version": "p1", "rows": json.RawMessage(rows), "total": json.RawMessage(total)})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCostTable(t *testing.T) {
	var asked string
	fakeDaemon(t, map[string]http.HandlerFunc{"/v1/usage": answers(usageBody(t, "project", "2026-11-27", "2026-07-19", `[
		{"project":"shop","tokens_in":1200,"tokens_out":34567,"cache_write":8,"cache_read":1234567,"cost_usd":1234.5,"sessions":2},
		{"project":"notes","tokens_in":5,"tokens_out":5,"cache_write":0,"cache_read":0,"cost_usd":0.25,"sessions":1,"own_figure":true,"unpriced_tokens":4},
		{"project":"old","tokens_in":7,"tokens_out":3,"cache_write":0,"cache_read":0,"cost_usd":0,"sessions":1,"unpriced_tokens":10}]`,
		`{"tokens_in":1212,"tokens_out":34575,"cache_write":8,"cache_read":1234567,"cost_usd":1234.75,"sessions":4,"own_figure":true,"unpriced_tokens":14}`), &asked)})
	out, err := runCLI(t, "cost")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "by=project&since=30d" {
		t.Errorf("asked %q", asked)
	}
	want := `PROJECT  INPUT  OUTPUT  CACHE WRITE  CACHE READ         COST
shop     1,200  34,567            8   1,234,567    $1,234.50
notes        5       5            0           0      $0.25*+
old          7       3            0           0    no price+
Total    1,212  34,575            8   1,234,567  $1,234.75*+

An estimate at API list prices, not a bill. Counted from 2026-11-27; Caprock's records start 2026-07-19.
* Includes the agent's own cost figure (OpenCode, Hermes, Cursor), not worked out by Caprock.
+ 14 tokens have no known price and are not in the cost.
`
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestCostPassesItsFlagsOn(t *testing.T) {
	var asked string
	fakeDaemon(t, map[string]http.HandlerFunc{"/v1/usage": answers(usageBody(t, "session", "2026-12-01", "2026-12-05",
		`[{"project":"shop","session_id":"abc","title":"Fix\u001b[31m\nit","agent":"codex","tokens_in":1,"cost_usd":1}]`, `{"tokens_in":1,"cost_usd":1}`), &asked)})
	out, err := runCLI(t, "cost", "--by", "session", "--since", "2026-12-01", "--project", "shop")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "by=session&project=shop&since=2026-12-01" {
		t.Errorf("asked %q", asked)
	}
	for _, want := range []string{"Fix [31m it  codex  shop", "abc", "Counted from 2026-12-05, where Caprock's records start."} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Total") || strings.Contains(out, "\x1b") {
		t.Errorf("one row needs no total, and a title no terminal codes:\n%s", out)
	}
}

// The table shows the dearest sessions and one line for the rest, so it still
// adds up; --json has every one.
func TestCostShortensALongListOfSessions(t *testing.T) {
	rows := make([]string, costSessionRows+3)
	for i := range rows {
		rows[i] = `{"session_id":"s","agent":"claude","tokens_in":2,"cost_usd":1}`
	}
	fakeDaemon(t, map[string]http.HandlerFunc{"/v1/usage": answers(usageBody(t, "session", "2026-12-01", "2026-12-01",
		"["+strings.Join(rows, ",")+"]", `{"tokens_in":86,"cost_usd":43}`), nil)})
	out, err := runCLI(t, "cost", "--by", "session")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "3 more (--json has them)") || !strings.Contains(out, "$3.00") || strings.Count(out, "$1.00") != costSessionRows {
		t.Errorf("not shortened to %d and a sum:\n%s", costSessionRows, out)
	}
	out, err = runCLI(t, "cost", "--by", "session", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rep costReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != len(rows) || rep.From != "2026-12-01" || rep.RecordsFrom != "2026-12-01" || rep.Note != costNote || rep.PricingVersion != "p1" {
		t.Errorf("--json: %d rows, %+v", len(rep.Rows), rep)
	}
}

func TestCostWithNothingToShow(t *testing.T) {
	none := func(records int64) http.HandlerFunc {
		b, _ := json.Marshal(map[string]any{"by": "project", "records_from_ms": records, "rows": []int{}, "total": map[string]int{}})
		return answers(string(b), nil)
	}
	for _, tc := range []struct {
		name    string
		records int64
		args    []string
		want    string
	}{
		{"a new install", 0, []string{"cost"}, "Nothing recorded yet"},
		{"an empty range", msOf(t, "2026-07-19"), []string{"cost"}, "records start 2026-07-19"},
		{"an unknown project", msOf(t, "2026-07-19"), []string{"cost", "--project", "nope"}, `Nothing recorded for "nope"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeDaemon(t, map[string]http.HandlerFunc{"/v1/usage": none(tc.records)})
			out, err := runCLI(t, tc.args...)
			if err != nil || !strings.Contains(out, tc.want) {
				t.Errorf("%v, no %q in:\n%s", err, tc.want, out)
			}
		})
	}
}

// Both commands say what to do when there is nobody to ask, when the daemon
// is from before them, and when it refuses; and that figures are not whole.
func TestCostAndSearchSayWhatIsWrong(t *testing.T) {
	refuse := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		}
	}
	for _, args := range [][]string{{"cost"}, {"search", "x"}} {
		path := map[string]string{"cost": "/v1/usage", "search": "/v1/search"}[args[0]]
		t.Run(args[0]+" with no daemon", func(t *testing.T) {
			if args[0] == "cost" {
				t.Skip("answers by itself: TestCostWithNoDaemon")
			}
			t.Setenv(config.EnvDataDir, t.TempDir())
			if _, err := runCLI(t, args...); err == nil || !strings.Contains(err.Error(), "caprock up") {
				t.Errorf("does not say how to start it: %v", err)
			}
		})
		t.Run(args[0]+" with an older daemon", func(t *testing.T) {
			fakeDaemon(t, map[string]http.HandlerFunc{path: refuse(http.StatusNotFound, `{"error":"no such endpoint: `+path+`"}`)})
			if _, err := runCLI(t, args...); err == nil || !strings.Contains(err.Error(), "restart it") {
				t.Errorf("does not say to restart it: %v", err)
			}
		})
		t.Run(args[0]+" refused", func(t *testing.T) {
			fakeDaemon(t, map[string]http.HandlerFunc{path: refuse(http.StatusBadRequest, `{"error":"since \"x\": want 7d"}`)})
			if _, err := runCLI(t, args...); err == nil || err.Error() != `since "x": want 7d` {
				t.Errorf("not the daemon's own words: %v", err)
			}
		})
		t.Run(args[0]+" on the first read", func(t *testing.T) {
			body := `[]`
			if args[0] == "cost" {
				body = `{"rows":[],"total":{}}`
			}
			fakeDaemon(t, map[string]http.HandlerFunc{path: answers(body, nil), "/v1/status": answers(`{"ingest":{"backfill_done":false}}`, nil)})
			if out, err := runCLI(t, args...); err != nil || !strings.HasPrefix(out, stillReading) {
				t.Errorf("%v, does not say it is still reading:\n%s", err, out)
			}
		})
	}
}

func prBody(t *testing.T, rows, total, none string, connected, reading bool) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"by": "pr", "from_ms": msOf(t, "2026-11-27"), "records_from_ms": msOf(t, "2026-07-19"), "pricing_version": "p1",
		"rows": json.RawMessage(rows), "total": json.RawMessage(total), "no_pr": json.RawMessage(none), "github_connected": connected, "reading": reading})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCostByPR(t *testing.T) {
	rows := fmt.Sprintf(`[
		{"repo":"ada/shop","number":12,"url":"https://github.com/ada/shop/pull/12","title":"Faster\u001b[31m\ncheckout","state":"merged","at":%d,"agents":["claude"],"cost_usd":1234.5,"sessions":2,"cloud_agent":"claude"},
		{"repo":"team/api","number":7,"url":"https://gitlab.example/team/api/-/merge_requests/7","at":%d,"agents":["opencode"],"cost_usd":2,"sessions":1,"own_figure":true},
		{"repo":"ada/shop","number":13,"url":"https://github.com/ada/shop/pull/13","title":"Next","state":"open","at":1,"agents":["codex"],"cost_usd":0.25,"sessions":1}]`,
		msOf(t, "2026-12-20"), msOf(t, "2026-12-21"))
	var asked string
	fakeDaemon(t, map[string]http.HandlerFunc{"/v1/usage": answers(prBody(t, rows, `{"cost_usd":20,"unpriced_tokens":1400}`, `{"cost_usd":3.5}`, true, false), &asked)})
	out, err := runCLI(t, "cost", "--by", "pr", "--project", "shop")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "by=pr&project=shop&since=30d" {
		t.Errorf("asked %q", asked)
	}
	want := `PULL REQUEST     TITLE                    STATE                   COST
ada/shop#12      Faster [31m checkout     merged 2026-12-20  $1,234.50
team/api!7                                not known             $2.00*
ada/shop#13      Next                     open                   $0.25
No pull request  sessions linked to none                         $3.50

Pull requests merged, closed or active since 2026-11-27, each with all the agent work recorded for it, from before that day too.
Since 2026-11-27 agents cost $20.00 in all: $16.50 in sessions linked to a pull request, $3.50 in the rest.
An estimate at API list prices, not a bill.
* Includes the agent's own cost figure (OpenCode, Hermes, Cursor), not worked out by Caprock.
+ 1,400 tokens in the range have no known price and are in no cost here.
A cloud agent opened ada/shop#12: what it spent there is not included.
`
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	if out, err = runCLI(t, "cost", "--by", "pr", "--json"); err != nil {
		t.Fatal(err)
	}
	var rep prCostReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 3 || rep.NoPR.CostUSD != 3.5 || rep.Total.CostUSD != 20 || rep.From != "2026-11-27" || rep.Note != prCostNote || !rep.GitHubConnected {
		t.Errorf("--json: %+v", rep)
	}
}

func TestCostByPRWithLittleToShow(t *testing.T) {
	long := "[" + strings.TrimSuffix(strings.Repeat(`{"repo":"a/b","number":1,"url":"u","state":"open","cost_usd":1},`, costSessionRows+3), ",") + "]"
	refuse := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"by \"pr\": want project, session, agent, model, day"}`))
	}
	for name, tc := range map[string]struct {
		answer http.HandlerFunc
		want   []string
	}{
		"no pull request":  {answers(prBody(t, `[]`, `{"cost_usd":4}`, `{"cost_usd":4}`, false, false), nil), []string{"No pull request with agent work", "$4.00 in the rest", "GitHub is not connected"}},
		"nothing at all":   {answers(prBody(t, `[]`, `{}`, `{}`, true, false), nil), []string{"Nothing recorded since then"}},
		"a long list":      {answers(prBody(t, long, `{"cost_usd":50}`, `{}`, true, true), nil), []string{"3 more", "$3.00", "still reading these repositories"}},
		"an older Caprock": {refuse, []string{"restart it"}},
	} {
		t.Run(name, func(t *testing.T) {
			fakeDaemon(t, map[string]http.HandlerFunc{"/v1/usage": tc.answer})
			out, err := runCLI(t, "cost", "--by", "pr")
			if err != nil {
				out += err.Error()
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("no %q in:\n%s", w, out)
				}
			}
		})
	}
}
