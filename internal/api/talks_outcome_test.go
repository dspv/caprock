package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/talks"
)

// The outcome card's buttons on the owner's side: a card the person's
// Caprock delivers is listed, Accept counts for this side, an Accept of a
// version that is not current is 409, an edit is a new version, and Keep in
// 2nd Brain files the card as a decision here — with nothing queued to go
// to the other side. A person's token reaches none of these routes.
func TestTheOutcomeCardButtons(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	eng := talks.New(talks.Options{DB: st.DB(), People: func(id string) (talks.Person, bool) {
		return talks.Person{Name: "Ana", LetStart: true}, id == "key-ana"
	}, Settings: func() talks.Settings { return talks.Settings{NeverShare: []string{"Zebra"}} }})
	s, ps, _, _ := pairedPhones(t, Deps{Store: st, Talks: &fakeTalks{eng: eng}})
	ana := pairedPerson(t, ps, "Ana", "key-ana")

	open, _ := json.Marshal(talks.Envelope{V: 1, Kind: talks.KindState, State: talks.EnvOpen, Talk: "t_1", Seq: 1, Body: "Pick a date", Caps: []string{talks.CapOutcome}})
	card, _ := json.Marshal(talks.Envelope{V: 1, Kind: talks.KindOutcome, Talk: "t_1", Seq: 2, Prev: talks.Hash(open), Caps: []string{talks.CapOutcome},
		Outcome: &talks.Outcome{Version: 1, Decision: "Launch on the 3rd", Actions: []talks.Action{{Who: "Ana", What: "book the room", By: "Friday"}}}})
	for _, env := range [][]byte{open, card} {
		r := fromDevice("POST", "/v1/talks/inbox", `{"envelope":`+string(env)+`}`, ana.Token)
		remote.SetPeerKey(r.Header, "key-ana")
		if w := serve(s, r); w.Code != http.StatusOK {
			t.Fatalf("deliver: %d %s", w.Code, w.Body)
		}
	}
	var v talks.View
	w := serve(s, local("GET", "/v1/talks/t_1", ""))
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || len(v.Cards) != 1 || !v.Cards[0].Current || v.Cards[0].Side != "them" {
		t.Fatalf("the talk: %d %s", w.Code, w.Body)
	}
	h := v.Cards[0].Hash

	if w := serve(s, local("POST", "/v1/talks/t_1/outcome/accept", `{"hash":"`+strings.Repeat("0", 64)+`"}`)); w.Code != http.StatusConflict {
		t.Fatalf("an Accept of no version: %d %s", w.Code, w.Body)
	}
	var c talks.Card
	w = serve(s, local("POST", "/v1/talks/t_1/outcome/accept", `{"hash":"`+h+`"}`))
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || w.Code != 200 || !c.AcceptedByMe || c.AcceptedByThem || c.Agreed {
		t.Fatalf("accept: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/talks/t_1/outcome/accept", `{"hash":"`+h+`"}`)); w.Code != http.StatusConflict {
		t.Fatalf("a second Accept: %d", w.Code)
	}

	// Keep in 2nd Brain: a decision here, and nothing more in the outbox.
	before, _, _ := store.TalkOutboxWaiting(ctx, st.DB(), "t_1")
	var kept struct {
		Node    store.BrainNode `json:"node"`
		Created bool            `json:"created"`
	}
	w = serve(s, local("POST", "/v1/talks/t_1/outcome/keep", `{"hash":"`+h+`"}`))
	if err := json.Unmarshal(w.Body.Bytes(), &kept); err != nil || w.Code != 200 || !kept.Created {
		t.Fatalf("keep: %d %s", w.Code, w.Body)
	}
	if kept.Node.Kind != store.BrainDecision || kept.Node.Title != "Launch on the 3rd" || !strings.Contains(kept.Node.Summary, "#/talks/t_1") || !strings.Contains(kept.Node.Summary, "Ana: book the room (by Friday)") {
		t.Fatalf("the memory: %+v", kept.Node)
	}
	if after, _, _ := store.TalkOutboxWaiting(ctx, st.DB(), "t_1"); after != before {
		t.Fatalf("Keep queued %d envelopes for the other side", after-before)
	}

	// An edit: a new version with no Accept; the guard refuses a caught one.
	if w := serve(s, local("POST", "/v1/talks/t_1/outcome", `{"decision":"Launch with Zebra"}`)); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a caught card: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/talks/t_1/outcome", `{"decision":""}`)); w.Code != http.StatusBadRequest {
		t.Fatalf("a card with no decision: %d %s", w.Code, w.Body)
	}
	w = serve(s, local("POST", "/v1/talks/t_1/outcome", `{"decision":"Launch on the 5th","open":["the venue"]}`))
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || w.Code != 200 || c.Version != 2 || c.AcceptedByMe || c.AcceptedByThem || !c.Current {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/talks/t_1/outcome/accept", `{"hash":"`+h+`"}`)); w.Code != http.StatusConflict {
		t.Fatalf("an Accept of the old version: %d", w.Code)
	}

	// The person's token reaches none of them.
	for _, p := range []string{"/v1/talks/t_1/outcome", "/v1/talks/t_1/outcome/accept", "/v1/talks/t_1/outcome/keep"} {
		r := fromDevice("POST", p, `{"hash":"`+h+`"}`, ana.Token)
		remote.SetPeerKey(r.Header, "key-ana")
		if w := serve(s, r); w.Code != http.StatusForbidden {
			t.Fatalf("a person posted %s: %d", p, w.Code)
		}
	}
}
