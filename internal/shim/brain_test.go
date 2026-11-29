package shim

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func runWith(t *testing.T, run func(), budget time.Duration) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); run() }()
	select {
	case <-done:
	case <-time.After(budget):
		t.Fatalf("did not return within %s", budget)
	}
}

// Gemini CLI parses stdout as JSON: whatever happens the shim prints one
// valid object — the daemon's answer, passed through, or {} (ADR-115).
func TestGeminiHookPrintsTheAnswerOrAnEmptyObject(t *testing.T) {
	dir := isolate(t)
	var out bytes.Buffer
	runWith(t, func() { RunBrain(GeminiArg, strings.NewReader(hookBody(t, "BeforeAgent")), &out) }, 2*time.Second)
	if out.String() != "{}\n" {
		t.Errorf("no daemon: %q", out.String())
	}
	reply := `{"hookSpecificOutput":{"hookEventName":"BeforeAgent","additionalContext":"From Caprock's 2nd Brain"}}`
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, reply)
	}))
	defer srv.Close()
	runtimeFor(t, dir, srv.URL)
	out.Reset()
	runWith(t, func() { RunBrain(GeminiArg, strings.NewReader(hookBody(t, "BeforeAgent")), &out) }, 2*time.Second)
	if out.String() != reply+"\n" || path != "/v1/hook/brain/gemini" {
		t.Errorf("stdout %q, path %q", out.String(), path)
	}
}

func TestASlowGeminiHookIsAnEmptyObjectWithinBudget(t *testing.T) {
	dir := isolate(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-time.After(2 * time.Second):
		}
		fmt.Fprint(w, `{"late":true}`)
	}))
	defer srv.Close()
	defer close(release)
	runtimeFor(t, dir, srv.URL)
	var out bytes.Buffer
	start := time.Now()
	runWith(t, func() { RunBrain(GeminiArg, strings.NewReader(hookBody(t, "BeforeAgent")), &out) }, 3*time.Second)
	if out.String() != "{}\n" {
		t.Errorf("printed %q", out.String())
	}
	if el := time.Since(start); el > time.Second {
		t.Errorf("took %s; rule 3 caps a hook under a second", el)
	}
}

// Cursor's sessionStart waits for the daemon, which may give the preamble
// as additional_context; any other hook still prints its neutral answer
// first, and a sessionStart without a daemon prints {}.
func TestCursorSessionStartCarriesTheDaemonsAnswer(t *testing.T) {
	dir := isolate(t)
	var out bytes.Buffer
	runWith(t, func() { RunCursor(strings.NewReader(hookBody(t, "sessionStart")), &out) }, 2*time.Second)
	if out.String() != "{}\n" {
		t.Errorf("no daemon: %q", out.String())
	}
	reply := `{"additional_context":"You are running in Caprock."}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, reply)
	}))
	defer srv.Close()
	runtimeFor(t, dir, srv.URL)
	out.Reset()
	runWith(t, func() { RunCursor(strings.NewReader(hookBody(t, "sessionStart")), &out) }, 2*time.Second)
	if out.String() != reply+"\n" {
		t.Errorf("sessionStart: %q", out.String())
	}
	out.Reset()
	runWith(t, func() { RunCursor(strings.NewReader(hookBody(t, "beforeSubmitPrompt")), &out) }, 2*time.Second)
	if out.String() != `{"continue":true}`+"\n" {
		t.Errorf("beforeSubmitPrompt: %q", out.String())
	}
}
