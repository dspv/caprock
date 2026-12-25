package team

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dspv/caprock/teamapi"
)

// passServer is a team server that knows one person.
func passServer(t *testing.T, features []string) *httptest.Server {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	mux := http.NewServeMux()
	mux.HandleFunc(teamapi.PathHello, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(teamapi.Hello{Product: "caprock-teams", Majors: []int{1}, Minor: 4, Features: features, PassKey: base64.RawURLEncoding.EncodeToString(pub)})
	})
	mux.HandleFunc(teamapi.PathPass, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer machine-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var raw map[string]any
		_ = json.NewDecoder(r.Body).Decode(&raw)
		link, _ := raw["link"].(string)
		if len(raw) != 1 || link == "" {
			t.Errorf("a pass request says more than the link: %v", raw)
		}
		p, _ := teamapi.SignPass(priv, teamapi.PassClaims{ID: "p1", Link: link, Member: "m1", Name: "Ana Pérez", Exp: time.Now().Add(time.Minute).Unix()})
		_ = json.NewEncoder(w).Encode(teamapi.PassResponse{Pass: p})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestAPassFromTheTeamNamesThePerson(t *testing.T) {
	srv := passServer(t, []string{teamapi.FeaturePasses})
	s, _ := enrolledService(t, srv.URL)
	c := &Controller{DataDir: s.DataDir, Secret: s.Secret}
	ctx := context.Background()
	link := teamapi.LinkFingerprint("h", "k")
	p, err := c.Pass(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	if who, err := c.CheckPass(ctx, p, link); err != nil || who.Name != "Ana Pérez" || who.Member != "m1" {
		t.Errorf("%+v %v", who, err)
	}
	if _, err := c.CheckPass(ctx, p, teamapi.LinkFingerprint("h", "other")); err == nil {
		t.Error("the pass opened another link")
	}
	// The same words from another team's server are worth nothing here.
	other, _ := enrolledService(t, passServer(t, []string{teamapi.FeaturePasses}).URL)
	if _, err := (&Controller{DataDir: other.DataDir, Secret: other.Secret}).CheckPass(ctx, p, link); err == nil {
		t.Error("another team's pass was accepted")
	}
}

func TestAServerWithoutPassesSaysSo(t *testing.T) {
	s, _ := enrolledService(t, passServer(t, []string{teamapi.FeatureUsage}).URL)
	c := &Controller{DataDir: s.DataDir, Secret: s.Secret}
	if _, err := c.Pass(context.Background(), "x"); !errors.Is(err, ErrNoPasses) {
		t.Error(err)
	}
	if _, err := c.CheckPass(context.Background(), "x", "x"); !errors.Is(err, ErrNoPasses) {
		t.Error(err)
	}
	alone := &Controller{DataDir: t.TempDir(), Secret: s.Secret}
	if alone.Joined() != "" || c.Joined() == "" {
		t.Error("membership")
	}
	if _, err := alone.Pass(context.Background(), "x"); !errors.Is(err, ErrNotEnrolled) {
		t.Error(err)
	}
}

func TestAComputerNobodyNamedIsToldWhichItIs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(teamapi.PathHello, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(teamapi.Hello{Product: "caprock-teams", Majors: []int{1}, Minor: 4, Features: []string{teamapi.FeaturePasses}, PassKey: "k"})
	})
	mux.HandleFunc(teamapi.PathPass, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(teamapi.Error{Code: teamapi.CodeUnnamed, Message: "the server's own words"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s, _ := enrolledService(t, srv.URL)
	c := &Controller{DataDir: s.DataDir, Secret: s.Secret}
	_, err := c.Pass(context.Background(), "x")
	var un ErrUnnamed
	if !errors.As(err, &un) || un.Machine == "" || len(un.Machine) > 8 || c.Joined()[:len(un.Machine)] != un.Machine {
		t.Errorf("%v", err)
	}
}
