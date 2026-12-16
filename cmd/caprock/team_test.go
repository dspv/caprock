package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

type fakeTeams struct {
	mu     sync.Mutex
	enrols []teamapi.EnrolRequest
	leaves int
}

func (f *fakeTeams) server(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc(teamapi.PathHello, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(teamapi.Hello{Product: "caprock-teams", Team: "Platform", Majors: []int{1}, Features: []string{teamapi.FeatureUsage, teamapi.FeatureLeave}})
	})
	mux.HandleFunc(teamapi.PathEnrol, func(w http.ResponseWriter, r *http.Request) {
		var req teamapi.EnrolRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.enrols = append(f.enrols, req)
		f.mu.Unlock()
		if req.Token != "good" {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(teamapi.Error{Code: teamapi.CodeBadToken, Message: "unknown team token"})
			return
		}
		_ = json.NewEncoder(w).Encode(teamapi.EnrolResponse{MachineSecret: "s3cret", Team: "Platform"})
	})
	mux.HandleFunc(teamapi.PathLeave, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		f.leaves++
		f.mu.Unlock()
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func teamEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.EnvDataDir, dir)
	t.Setenv(secret.EnvStore, "file") // never the real keychain
	return dir
}

func TestTeamStatusWhenNotJoinedSaysNothingRuns(t *testing.T) {
	teamEnv(t)
	out, err := runCLI(t, "team")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "has not joined") || !strings.Contains(out, "Nothing of Teams runs") {
		t.Errorf("out = %q", out)
	}
	if !strings.Contains(out, "No server yet? Run your own, free for up to 5 developers: https://caprock.dev/teams/?ref=team-cli\n") {
		t.Errorf("no hint for a computer with no server: %q", out)
	}
}

func TestTeamJoinPreviewLeave(t *testing.T) {
	dir := teamEnv(t)
	f := &fakeTeams{}
	srv := f.server(t)

	out, err := runCLI(t, "team", "join", srv.URL+"/#good", "--yes", "--hide-email")
	if err != nil {
		t.Fatalf("join: %v\n%s", err, out)
	}
	for _, want := range []string{"Teams: joining \"Platform\"", "Never sent: prompts", "joined \"Platform\""} {
		if !strings.Contains(out, want) {
			t.Errorf("join output lacks %q:\n%s", want, out)
		}
	}
	st, err := team.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Report || !st.Receive || !st.HideEmail || len(st.MachineID) != 32 || st.Server != srv.URL {
		t.Errorf("state = %+v", st)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, team.StateFile))
	if strings.Contains(string(raw), "s3cret") {
		t.Error("the machine secret was written into team.json")
	}
	if got, _ := (secret.File{Path: filepath.Join(dir, team.SecretItem.File)}).Get(t.Context()); got != "s3cret" {
		t.Errorf("secret = %q", got)
	}
	if len(f.enrols) != 1 || f.enrols[0].MachineID != st.MachineID {
		t.Errorf("enrols = %+v", f.enrols)
	}
	if team.CheckPersonCode(st.Person) != nil || f.enrols[0].Person != st.Person || f.enrols[0].Status.Person != st.Person {
		t.Errorf("person code: state %q, enrol %+v", st.Person, f.enrols[0])
	}
	out, err = runCLI(t, "team", "status")
	if err != nil || !strings.Contains(out, "--same-as "+st.Person) || !strings.Contains(out, "&person="+st.Person) {
		t.Errorf("status does not say how to join another computer: %v\n%s", err, out)
	}

	out, err = runCLI(t, "team", "preview")
	if err != nil || !strings.Contains(out, "[]") {
		t.Errorf("preview on an empty computer: %v %q", err, out)
	}

	out, err = runCLI(t, "team", "join", srv.URL+"/#good", "--yes")
	if err == nil || !strings.Contains(err.Error(), "already joined") {
		t.Errorf("second join: %v %q", err, out)
	}

	out, err = runCLI(t, "team", "leave")
	if err != nil {
		t.Fatal(err)
	}
	if f.leaves != 1 || team.Enrolled(dir) {
		t.Errorf("leave: server calls %d, still enrolled %v\n%s", f.leaves, team.Enrolled(dir), out)
	}
	if _, err := os.Stat(filepath.Join(dir, team.SecretItem.File)); !os.IsNotExist(err) {
		t.Errorf("secret left behind: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, team.StateFile)); !os.IsNotExist(err) {
		t.Errorf("team.json, which holds the person code, left behind: %v", err)
	}

	// Joining again after leaving makes a new code: the old one went with
	// the team settings.
	if out, err := runCLI(t, "team", "join", srv.URL+"/#good", "--yes"); err != nil {
		t.Fatalf("rejoin: %v\n%s", err, out)
	}
	again, err := team.Load(dir)
	if err != nil || again.Person == st.Person || team.CheckPersonCode(again.Person) != nil {
		t.Errorf("rejoin person %q (was %q): %v", again.Person, st.Person, err)
	}
}

const otherComputer = "q3Zb0x_7Lr2Vd9Kp4WmT8A"

func TestTeamJoinSameAsKeepsTheOtherComputersCode(t *testing.T) {
	dir := teamEnv(t)
	f := &fakeTeams{}
	srv := f.server(t)
	out, err := runCLI(t, "team", "join", srv.URL+"/#good", "--yes", "--same-as", otherComputer)
	if err != nil {
		t.Fatalf("join: %v\n%s", err, out)
	}
	st, err := team.Load(dir)
	if err != nil || st.Person != otherComputer || f.enrols[0].Person != otherComputer {
		t.Errorf("state %+v, enrols %+v, %v", st, f.enrols, err)
	}
}

func TestTeamJoinLinkCarriesThePerson(t *testing.T) {
	dir := teamEnv(t)
	f := &fakeTeams{}
	srv := f.server(t)
	out, err := runCLI(t, "team", "join", srv.URL+"/#good&person="+otherComputer, "--yes")
	if err != nil {
		t.Fatalf("join: %v\n%s", err, out)
	}
	st, err := team.Load(dir)
	if err != nil || st.Person != otherComputer || f.enrols[0].Token != "good" || f.enrols[0].Person != otherComputer {
		t.Errorf("state %+v, enrols %+v, %v", st, f.enrols, err)
	}
}

func TestTeamJoinRefusesABadPersonCode(t *testing.T) {
	for _, args := range [][]string{
		{"--same-as", "alice@example.com"},
		{"--same-as", otherComputer + "=="},
	} {
		dir := teamEnv(t)
		f := &fakeTeams{}
		srv := f.server(t)
		_, err := runCLI(t, append([]string{"team", "join", srv.URL + "/#good", "--yes"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "not a person code") {
			t.Errorf("%v: err = %v", args, err)
		}
		if len(f.enrols) != 0 || team.Enrolled(dir) {
			t.Errorf("%v: a bad code still enrolled", args)
		}
	}
	dir := teamEnv(t)
	f := &fakeTeams{}
	srv := f.server(t)
	_, err := runCLI(t, "team", "join", srv.URL+"/#good&person=bad", "--yes")
	if err == nil || !strings.Contains(err.Error(), "not a person code") || len(f.enrols) != 0 || team.Enrolled(dir) {
		t.Errorf("bad code in the link: %v", err)
	}
}

func TestTeamJoinRefusedTokenLeavesNothing(t *testing.T) {
	dir := teamEnv(t)
	srv := (&fakeTeams{}).server(t)
	_, err := runCLI(t, "team", "join", srv.URL, "--token", "bad", "--yes")
	if err == nil || !strings.Contains(err.Error(), "unknown team token") {
		t.Fatalf("err = %v", err)
	}
	if team.Enrolled(dir) {
		t.Error("a refused enrolment left this computer enrolled")
	}
}

func TestTeamJoinRefusesPlainHTTPToAnotherHost(t *testing.T) {
	teamEnv(t)
	_, err := runCLI(t, "team", "join", "http://teams.example.com", "--token", "x", "--yes")
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("err = %v", err)
	}
}

func TestTeamJoinAnswerNoSendsNothing(t *testing.T) {
	dir := teamEnv(t)
	makeDB(t, dir) // read already, so join shows the preview and asks
	f := &fakeTeams{}
	srv := f.server(t)
	root := newRoot()
	var out strings.Builder
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader("n\n"))
	root.SetArgs([]string{"team", "join", srv.URL, "--token", "good"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if len(f.enrols) != 0 || team.Enrolled(dir) || !strings.Contains(out.String(), "Nothing was sent") {
		t.Errorf("enrols %d, enrolled %v, out %q", len(f.enrols), team.Enrolled(dir), out.String())
	}
}

// A server on a certificate this computer does not trust — Caddy's local CA,
// a company's own — is named as such, with the flag that fixes it; any other
// failure to reach it is not.
func TestJoinNamesCAFileOnAnUntrustedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	c, err := team.NewClient(srv.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Hello(context.Background())
	if err == nil {
		t.Fatal("an httptest certificate was trusted")
	}
	got := reachErr(c.Base, "", err).Error()
	if !strings.Contains(got, "could not reach") || !strings.Contains(got, "add --ca-file <its PEM file>") {
		t.Errorf("untrusted: %q", got)
	}
	if got := reachErr(c.Base, "root.pem", err).Error(); !strings.Contains(got, "root.pem does not vouch") {
		t.Errorf("untrusted with a CA file: %q", got)
	}
	if got := reachErr(c.Base, "", errors.New("connection refused")).Error(); strings.Contains(got, "--ca-file") {
		t.Errorf("refused: %q", got)
	}
}
