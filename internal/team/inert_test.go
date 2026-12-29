package team

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/teamapi"
)

// A computer that never joined a Teams server runs nothing of Teams: the
// service returns at once and makes no request, whatever the database holds.
// The owner's rule for Teams in the free product (ADR-120 §0).
func TestNotEnrolledIsInert(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()

	st := openStore(t)
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	addTurn(t, st, 1, t0, "m", 1, 1, 0, 1)
	dir := t.TempDir()
	if Enrolled(dir) {
		t.Fatal("an empty data directory reads as enrolled")
	}
	svc := &Service{DataDir: dir, Store: st, Tick: time.Millisecond,
		NewClient: func(string, string, string) (*Client, error) { return NewClient(srv.URL, "", "x") }}

	done := make(chan struct{})
	go func() { svc.Run(context.Background()); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run kept running on a computer that is not enrolled")
	}
	if err := svc.Round(context.Background()); !errors.Is(err, errOff) {
		t.Errorf("Round = %v, want errOff", err)
	}
	if calls.Load() != 0 {
		t.Errorf("%d requests left a computer that is not enrolled", calls.Load())
	}
}

// Reporting and Receive switched off: no request at all. Reporting off with
// Receive on: only the rules and memories are asked for; nothing is sent up.
func TestReportOffSendsNothing(t *testing.T) {
	var calls, posts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != teamapi.PathRules && r.URL.Path != teamapi.PathMemories {
			posts.Add(1)
		}
	}))
	defer srv.Close()
	svc, st := enrolledService(t, srv.URL)
	s, _ := Load(svc.DataDir)
	s.Report, s.Receive = false, false
	if err := Save(svc.DataDir, s); err != nil {
		t.Fatal(err)
	}
	addSession(t, st, 1, "a", "claude", "/w/s", "/w/s", "main")
	addTurn(t, st, 1, t0, "m", 1, 1, 0, 1)
	if err := svc.Round(context.Background()); !errors.Is(err, errOff) {
		t.Errorf("Round = %v, want errOff", err)
	}
	if calls.Load() != 0 {
		t.Errorf("%d requests with both switches off", calls.Load())
	}
	s.Receive = true
	_ = Save(svc.DataDir, s)
	if err := svc.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || posts.Load() != 0 {
		t.Errorf("Receive only: %d requests, %d not a GET of rules or memories", calls.Load(), posts.Load())
	}
}
