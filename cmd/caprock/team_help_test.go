package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// otherServer answers hello with what a test wants.
func otherServer(t *testing.T, hello http.HandlerFunc) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(teamapi.PathHello, hello)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

// A join that fails on the way to the server ends with one more line: where to
// read what a join needs and whom to write to. The line comes after the error
// and its hint, and repeats neither the server nor the token.
func TestTeamJoinFailedSaysWhomToWriteTo(t *testing.T) {
	cases := map[string]struct {
		args func(t *testing.T) []string
		want string
	}{
		"plain http": {want: "use https for teams.example.com", args: func(*testing.T) []string {
			return []string{"http://teams.example.com/#good"}
		}},
		"not reached": {want: "could not reach", args: func(t *testing.T) []string {
			srv := httptest.NewServer(http.NotFoundHandler())
			srv.Close()
			return []string{srv.URL + "/#good"}
		}},
		"certificate not trusted": {want: "--ca-file <its PEM file>", args: func(t *testing.T) []string {
			srv := httptest.NewTLSServer(http.NotFoundHandler())
			t.Cleanup(srv.Close)
			return []string{srv.URL + "/#good"}
		}},
		"no such page": {want: "teams server answered 404", args: func(t *testing.T) []string {
			return []string{otherServer(t, http.NotFound) + "/#good"}
		}},
		"not a Teams server": {want: "is not a Caprock Teams server", args: func(t *testing.T) []string {
			return []string{otherServer(t, func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(teamapi.Hello{Product: "something-else"})
			}) + "/#good"}
		}},
		"refused to enrol": {want: "refused to enrol this computer", args: func(t *testing.T) []string {
			f := &fakeTeams{}
			return []string{f.server(t).URL + "/#wrong", "--yes"}
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := teamEnv(t)
			out, err := runCLI(t, append([]string{"team", "join"}, tc.args(t)...)...)
			if err == nil {
				t.Fatalf("joined:\n%s", out)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.want) || !strings.HasSuffix(msg, "\n"+joinHelp) || strings.Count(msg, joinHelp) != 1 {
				t.Errorf("err = %q", msg)
			}
			if strings.Contains(out, joinHelp) {
				t.Errorf("the line is in the output, not only in the error:\n%s", out)
			}
			if team.Enrolled(dir) {
				t.Error("joined")
			}
		})
	}
}

func TestTeamJoinHelpLine(t *testing.T) {
	for _, want := range []string{"https://caprock.dev/teams/join/?", "hi@caprock.dev", `"Caprock join question"`, "team's token"} {
		if !strings.Contains(joinHelp, want) {
			t.Errorf("the line lacks %q: %s", want, joinHelp)
		}
	}
	if strings.Contains(joinHelp, "\n") {
		t.Errorf("more than one line: %q", joinHelp)
	}
}

// What says itself what to do gets no such line.
func TestTeamJoinNoHelpLine(t *testing.T) {
	f := &fakeTeams{}
	cases := map[string]struct {
		setup func(t *testing.T, dir string)
		args  []string // after the join link
		link  string   // after the server's address
		stdin string
		fails bool
	}{
		"answered no":                {setup: makeDB, link: "/#good", stdin: "n\n"},
		"joined already":             {setup: joinOnce(f), link: "/#good", fails: true},
		"no token":                   {link: "/", stdin: "\n", fails: true},
		"unknown flag":               {link: "/#good", args: []string{"--nope"}, fails: true},
		"wrong person code":          {link: "/#good", args: []string{"--same-as", "x"}, fails: true},
		"wrong part in the link":     {link: "/#good&what=1", fails: true},
		"no such CA file":            {link: "/#good", args: []string{"--ca-file", "missing.pem"}, fails: true},
		"sessions not read yet":      {link: "/#good", fails: true},
		"address without the scheme": {link: "", fails: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := teamEnv(t)
			addr := f.server(t).URL + tc.link
			if name == "address without the scheme" {
				addr = "teams.example.com"
			}
			if tc.setup != nil {
				tc.setup(t, dir)
			}
			args := tc.args
			if len(args) == 2 && args[0] == "--ca-file" {
				args = []string{"--ca-file", filepath.Join(dir, args[1])}
				if _, err := os.Stat(args[1]); err == nil {
					t.Fatal("the CA file is there")
				}
			}
			root := newRoot()
			var out strings.Builder
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetIn(strings.NewReader(tc.stdin))
			root.SetArgs(append([]string{"team", "join", addr}, args...))
			err := root.Execute()
			if (err != nil) != tc.fails {
				t.Fatalf("err = %v\n%s", err, out.String())
			}
			all := out.String()
			if err != nil {
				all += err.Error()
			}
			if strings.Contains(all, "hi@caprock.dev") {
				t.Errorf("got the line:\n%s", all)
			}
		})
	}
}

func joinOnce(f *fakeTeams) func(t *testing.T, dir string) {
	return func(t *testing.T, _ string) {
		t.Helper()
		if out, err := runCLI(t, "team", "join", f.server(t).URL+"/#good", "--yes"); err != nil {
			t.Fatalf("join: %v\n%s", err, out)
		}
	}
}
