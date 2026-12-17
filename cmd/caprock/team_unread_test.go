package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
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
