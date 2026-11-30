package daemon

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/talks"
)

// A hold reaches Telegram as the person and why, and where to answer it:
// never the held message itself (ADR-110).
func TestTalkHoldMessage(t *testing.T) {
	n := talks.Notice{Talk: "t_0123456789abcdef01234567", Person: "Ana", Title: "Talk with Ana: held", Body: "A message was held: it holds never-share term: 1."}
	got := talkHoldMessage(n, "https://m.caprock.dev/")
	want := "Talk with Ana: held\nA message was held: it holds never-share term: 1.\n\nAnswer it in Caprock: https://m.caprock.dev/#/talks/t_0123456789abcdef01234567"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if got := talkHoldMessage(n, ""); strings.Contains(got, "Answer it") {
		t.Fatalf("no address, no link: %q", got)
	}
}

// A new outcome card reaches Telegram as who proposed it and its version:
// the engine's notice carries no word of the card, and nothing adds one.
func TestTalkOutcomeMessageCarriesNoCard(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var mu sync.Mutex
	var got []talks.Notice
	e := talks.New(talks.Options{DB: st.DB(),
		People: func(id string) (talks.Person, bool) { return talks.Person{Name: "Ana", LetStart: true}, id == "key-A" },
		Notify: func(n talks.Notice) { mu.Lock(); got = append(got, n); mu.Unlock() }})
	open, _ := json.Marshal(talks.Envelope{V: 1, Kind: talks.KindState, State: talks.EnvOpen, Talk: "t_x", Seq: 1, Body: "Plan", Author: talks.Author{Kind: "person", Name: "Ana"}})
	if _, err := e.Receive(ctx, "key-A", open); err != nil {
		t.Fatal(err)
	}
	card, _ := json.Marshal(talks.Envelope{V: 1, Kind: talks.KindOutcome, Talk: "t_x", Seq: 2, Prev: talks.Hash(open),
		Outcome: &talks.Outcome{Version: 1, Decision: "Secret plan Zebra"}, Author: talks.Author{Kind: "agent", Name: "Ana"}})
	if _, err := e.Receive(ctx, "key-A", card); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].Hold != talks.HoldOutcome {
		t.Fatalf("told %+v", got)
	}
	msg := talkHoldMessage(got[0], "https://m.caprock.dev/")
	if strings.Contains(msg, "Zebra") || !strings.Contains(msg, "Ana") || !strings.Contains(msg, "version 1") {
		t.Fatalf("Telegram would say %q", msg)
	}
}
