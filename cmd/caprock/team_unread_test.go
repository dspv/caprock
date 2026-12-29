package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
	"github.com/spf13/cobra"
)

// makeDB leaves the database a daemon would, with no session in it.
func makeDB(t *testing.T, dir string) {
	t.Helper()
	st, err := store.Open(context.Background(), config.DBPath(dir), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}

// readingDaemon is a running daemon on dir that answers status for /v1/status.
func readingDaemon(t *testing.T, dir, status string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/v1/status", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, status) })
	mux.HandleFunc("/v1/team/reload", func(http.ResponseWriter, *http.Request) {})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	rt, err := config.NewRuntime(srv.Listener.Addr().(*net.TCPAddr).Port, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.WriteRuntime(dir, rt); err != nil {
		t.Fatal(err)
	}
}

// A computer whose sessions Caprock has not read has nothing to preview, and
// the first report would hold history nobody was shown: join does not ask,
// does not join and sends nothing.
func TestTeamJoinBeforeSessionsAreRead(t *testing.T) {
	quickJoin(t, 0)
	cases := map[string]func(t *testing.T, dir string){
		"no database": func(*testing.T, string) {},
		"first read not finished": func(t *testing.T, dir string) {
			makeDB(t, dir)
			readingDaemon(t, dir, `{"ingest":{"backfill_done":false}}`)
		},
		"daemon that does not answer for its status": func(t *testing.T, dir string) {
			makeDB(t, dir)
			readingDaemon(t, dir, `not json`)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := teamEnv(t)
			setup(t, dir)
			f := &fakeTeams{}
			out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good")
			if err == nil || !strings.Contains(err.Error(), "has not read this computer's sessions yet") || !strings.Contains(err.Error(), "caprock up") {
				t.Fatalf("err = %v\n%s", err, out)
			}
			for _, bad := range []string{"Nothing new to send", "Join and start reporting?", "The first report would send"} {
				if strings.Contains(out, bad) {
					t.Errorf("output has %q:\n%s", bad, out)
				}
			}
			if len(f.enrols) != 0 || team.Enrolled(dir) {
				t.Errorf("joined: enrols %d", len(f.enrols))
			}
		})
	}
}

// quickJoin makes join look again at once, and give up after limit.
func quickJoin(t *testing.T, limit time.Duration) {
	t.Helper()
	poll, lim, ask, start := joinPoll, joinLimit, joinAsk, joinStart
	t.Cleanup(func() { joinPoll, joinLimit, joinAsk, joinStart = poll, lim, ask, start })
	joinPoll, joinLimit = time.Millisecond, limit
	joinStart = func(*cobra.Command, string) error {
		t.Error("join started Caprock without being told to")
		return nil
	}
}

// statusDaemon is a running daemon on dir whose /v1/status gives each of
// answers in turn, and the last from then on. It reports how often it was asked.
func statusDaemon(t *testing.T, dir string, answers ...string) *atomic.Int64 {
	t.Helper()
	var asked atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, answers[min(int(asked.Add(1)), len(answers))-1])
	})
	mux.HandleFunc("/v1/team/reload", func(http.ResponseWriter, *http.Request) {})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	rt, err := config.NewRuntime(srv.Listener.Addr().(*net.TCPAddr).Port, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.WriteRuntime(dir, rt); err != nil {
		t.Fatal(err)
	}
	return &asked
}

const (
	stReading = `{"ingest":{"backfill_done":false},"reading_history":true}`
	stOthers  = `{"ingest":{"backfill_done":true},"reading_history":true}`
	stRead    = `{"ingest":{"backfill_done":true}}`
)

// Join waits while the sessions are read, another agent's after Claude
// Code's included, then shows the preview and asks. No answer is not a yes.
func TestTeamJoinWaitsForTheRead(t *testing.T) {
	quickJoin(t, time.Hour)
	dir := teamEnv(t)
	makeDB(t, dir)
	asked := statusDaemon(t, dir, stReading, stReading, stOthers, stOthers, stRead)
	f := &fakeTeams{}
	out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good")
	if err != nil {
		t.Fatalf("join: %v\n%s", err, out)
	}
	if n := asked.Load(); n < 5 {
		t.Errorf("went on after %d answers, before the read ended", n)
	}
	if strings.Count(out, "Reading this computer's sessions") != 1 {
		t.Errorf("one line of progress expected:\n%s", out)
	}
	at := 0
	for _, w := range []string{"Reading this computer's sessions", "The first report would send", "Join and start reporting?", "Not joined. Nothing was sent."} {
		i := strings.Index(out[at:], w)
		if i < 0 {
			t.Fatalf("%q missing or out of order:\n%s", w, out)
		}
		at += i
	}
	if len(f.enrols) != 0 || team.Enrolled(dir) {
		t.Error("joined with no yes")
	}
}

// With no daemon and nothing read, join asks before starting one, then waits.
func TestTeamJoinOffersToStartCaprock(t *testing.T) {
	for _, yes := range []bool{true, false} {
		t.Run(fmt.Sprint(yes), func(t *testing.T) {
			quickJoin(t, time.Hour)
			dir := teamEnv(t)
			asked, started := 0, 0
			joinAsk = func(_ *cobra.Command, q string) bool {
				asked++
				if !strings.Contains(q, "sends nothing to your team") {
					t.Errorf("question = %q", q)
				}
				return yes
			}
			joinStart = func(*cobra.Command, string) error {
				started++
				makeDB(t, dir)
				statusDaemon(t, dir, stReading, stRead)
				return nil
			}
			f := &fakeTeams{}
			out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good")
			if asked != 1 || (started == 1) != yes {
				t.Fatalf("asked %d, started %d", asked, started)
			}
			if yes && (err != nil || !strings.Contains(out, "Join and start reporting?")) {
				t.Errorf("err = %v\n%s", err, out)
			}
			if !yes && (err == nil || !strings.Contains(err.Error(), "not joined, nothing was sent")) {
				t.Errorf("err = %v\n%s", err, out)
			}
			if len(f.enrols) != 0 {
				t.Error("something was sent before a yes")
			}
		})
	}
}

// A daemon that could not be started, stops, or whose reader failed ends the
// wait with today's words, however long the limit.
func TestTeamJoinStopsWaiting(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"not started": func(*testing.T, string) {
			joinAsk = func(*cobra.Command, string) bool { return true }
			joinStart = func(*cobra.Command, string) error { return errors.New("port taken") }
		},
		"stopped halfway": func(t *testing.T, dir string) {
			joinAsk = func(*cobra.Command, string) bool { return true }
			// It left a database and is gone.
			joinStart = func(*cobra.Command, string) error { makeDB(t, dir); return nil }
		},
		"reader failed": func(t *testing.T, dir string) {
			makeDB(t, dir)
			statusDaemon(t, dir, `{"ingest":{"backfill_done":false},"ingest_error":"permission denied"}`)
		},
		"never says": func(t *testing.T, dir string) {
			makeDB(t, dir)
			statusDaemon(t, dir, `not json`)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			quickJoin(t, time.Hour)
			dir := teamEnv(t)
			setup(t, dir)
			f := &fakeTeams{}
			out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good")
			if err == nil || !strings.Contains(err.Error(), "not joined, nothing was sent") || strings.Contains(out, "The first report would send") {
				t.Fatalf("err = %v\n%s", err, out)
			}
			if len(f.enrols) != 0 || team.Enrolled(dir) {
				t.Error("joined")
			}
		})
	}
}

// --yes asked for no preview, so a script that joins a fleet of new
// computers keeps working; it is told what could not be shown.
func TestTeamJoinYesBeforeSessionsAreRead(t *testing.T) {
	dir := teamEnv(t)
	f := &fakeTeams{}
	out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good", "--yes")
	if err != nil {
		t.Fatalf("join: %v\n%s", err, out)
	}
	if !strings.Contains(out, "has not read this computer's sessions yet") || strings.Contains(out, "Nothing new to send") {
		t.Errorf("out = %q", out)
	}
	if len(f.enrols) != 1 || !team.Enrolled(dir) {
		t.Errorf("not joined: enrols %d", len(f.enrols))
	}
}

func TestTeamJoinNoReportBeforeSessionsAreRead(t *testing.T) {
	dir := teamEnv(t)
	f := &fakeTeams{}
	out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good", "--no-report", "--yes")
	if err != nil || !team.Enrolled(dir) {
		t.Fatalf("join: %v\n%s", err, out)
	}
	if strings.Contains(out, "has not read") {
		t.Errorf("out = %q", out)
	}
}

// A computer that has been read and holds nothing to report says so, with a
// daemon that finished its first read and with none running.
func TestTeamJoinReadAndEmpty(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"no daemon":           func(*testing.T, string) {},
		"first read finished": func(t *testing.T, dir string) { readingDaemon(t, dir, `{"ingest":{"backfill_done":true}}`) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := teamEnv(t)
			makeDB(t, dir)
			setup(t, dir)
			f := &fakeTeams{}
			out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good", "--yes")
			if err != nil || !strings.Contains(out, "Nothing new to send.") || strings.Contains(out, "has not read") {
				t.Fatalf("join: %v\n%s", err, out)
			}
		})
	}
}

// preview runs `caprock team preview` with the two streams apart: scripts read
// the JSON, people read the words.
func preview(t *testing.T) (stdout, stderr string) {
	t.Helper()
	root := newRoot()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs([]string{"team", "preview"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String()
}

// A joined computer whose sessions are not read says that in the preview,
// never that there is nothing to send; a read one is as before.
func TestTeamPreviewBeforeSessionsAreRead(t *testing.T) {
	cases := map[string]struct {
		setup func(t *testing.T, dir string)
		read  bool
	}{
		"no database": {setup: func(*testing.T, string) {}},
		"first read not finished": {setup: func(t *testing.T, dir string) {
			makeDB(t, dir)
			readingDaemon(t, dir, `{"ingest":{"backfill_done":false}}`)
		}},
		"daemon that does not answer for its status": {setup: func(t *testing.T, dir string) {
			makeDB(t, dir)
			readingDaemon(t, dir, `not json`)
		}},
		"read and empty": {read: true, setup: func(t *testing.T, dir string) { makeDB(t, dir) }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := teamEnv(t)
			f := &fakeTeams{}
			if out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good", "--yes"); err != nil {
				t.Fatalf("join: %v\n%s", err, out)
			}
			tc.setup(t, dir)
			stdout, stderr := preview(t)
			if stdout != "[]\n" {
				t.Errorf("stdout = %q", stdout)
			}
			said := strings.Contains(stderr, unread) && strings.Contains(stderr, "caprock up")
			nothing := strings.Contains(stderr, "Nothing new to send.")
			if said == tc.read || nothing != tc.read {
				t.Errorf("stderr = %q", stderr)
			}
		})
	}
}
