package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/handover"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/store"
)

// farWorld is two of the user's computers, each with its own daemon and
// database and the other among its own: "Mac" with Alpha (the asker) in shop,
// "PC" with Builder, started by Caprock, in its own shop. What crosses is
// JSON, as through the link. off is a computer that does not answer.
type farWorld struct {
	mac, pc *nbWorld
	pcSend  *fakeSender
	off     map[string]bool
	calls   int
}

const (
	macID     = "macmacmacmacmacmacmacmacmacmacmacmacmacmac1"
	pcID      = "pcpcpcpcpcpcpcpcpcpcpcpcpcpcpcpcpcpcpcpcpc2"
	idBuilder = "f00dcafe-builder"
	idAsker   = "a1a1a1a1-alpha"
)

func newFarWorld(t *testing.T) *farWorld {
	t.Helper()
	f := &farWorld{mac: newNbWorld(t), pc: newNbWorld(t), pcSend: &fakeSender{}, off: map[string]bool{}}
	f.mac.session(idAsker, f.mac.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	f.pc.session(idBuilder, f.pc.repo, "", "claude", "Builder", "main", 10*time.Minute)
	if err := store.MarkOwned(context.Background(), f.pc.d.store.DB(), idBuilder, "", "claude", 0); err != nil {
		t.Fatal(err)
	}
	f.pc.d.forgetLive()
	for _, w := range []*nbWorld{f.mac, f.pc} {
		w.d.neigh.run = func(g func()) { g() }
		w.d.neigh.zone = time.UTC
		w.d.neigh.send, w.d.neigh.wake = &fakeSender{busy: true}, &fakeSender{busy: true}
	}
	f.pc.d.neigh.send, f.pc.d.neigh.wake = f.pcSend, f.pcSend
	join := func(from, to *nbWorld, fromID, fromName, toID, toName string) {
		from.d.neigh.farList = func() []peers.Status {
			return []peers.Status{{ID: toID, Name: toName, Mine: true}, {ID: "work", Name: "Work server"}}
		}
		from.d.neigh.farCall = func(ctx context.Context, id, method, path string, body, out any) (int, string) {
			f.calls++
			if id != toID {
				t.Errorf("%s asked %q, which is not one of the user's own", fromName, id)
			}
			if f.off[toID] {
				return http.StatusServiceUnavailable, "offline"
			}
			return serveFar(ctx, farAPI{to.d}, api.FarComputer{ID: fromID, Name: fromName}, method, path, body, out)
		}
	}
	join(f.mac, f.pc, macID, "Mac", pcID, "PC")
	join(f.pc, f.mac, pcID, "PC", macID, "Mac")
	return f
}

// serveFar answers as the routes do (api/farsessions.go), JSON both ways.
func serveFar(ctx context.Context, a farAPI, c api.FarComputer, method, path string, body, out any) (int, string) {
	raw, _ := json.Marshal(body)
	var got any
	var err error
	switch {
	case path == "/v1/computers/sessions":
		got, err = a.LiveForFar(ctx)
	case path == "/v1/computers/tell":
		var in struct {
			From     api.FarSender
			To, Text string
		}
		_ = json.Unmarshal(raw, &in)
		got, err = a.TellFromFar(ctx, c, in.From, in.To, in.Text)
	case method == http.MethodPost:
		var in api.FarHandover
		_ = json.Unmarshal(raw, &in)
		got, err = a.HandoverFromFar(ctx, c, in)
	default:
		id, _ := strconv.ParseInt(path[strings.LastIndex(path, "/")+1:], 10, 64)
		got, err = a.HandoverForFar(ctx, c, id)
	}
	if err != nil {
		return http.StatusConflict, err.Error()
	}
	raw, _ = json.Marshal(got)
	_ = json.Unmarshal(raw, out)
	return http.StatusOK, ""
}

// A message reaches a session on another of the user's computers by its
// name, its id or "Name (Computer)", says where it came from, and is answered
// to that id; a computer that is off is named.
func TestTellReachesAnotherComputer(t *testing.T) {
	f := newFarWorld(t)
	ctx := context.Background()
	f.pcSend.busy = true
	for _, to := range []string{"Builder", "builder (pc)", "Builder@PC", "f00dca", idBuilder} {
		out, err := f.mac.api().Tell(ctx, idAsker, to, "the API moved to /v2")
		if err != nil || len(out) != 1 || out[0].To != idBuilder || out[0].Computer != "PC" || out[0].Status != "waiting" || !strings.Contains(out[0].Note, "on PC") {
			t.Fatalf("Tell to %q = %+v, %v", to, out, err)
		}
	}
	got := f.pc.promptIn(idBuilder, f.pc.repo)
	for _, want := range []string{"5 messages", `"Alpha" (session `, idAsker, "on the user's computer Mac", "> the API moved to /v2", "not from the user"} {
		if !strings.Contains(got, want) {
			t.Errorf("the PC's session was not told %q:\n%s", want, got)
		}
	}
	if again := f.pc.promptIn(idBuilder, f.pc.repo); strings.Contains(again, "/v2") {
		t.Error("told twice")
	}
	// The answer goes back to the id the message named.
	if out, err := f.pc.api().Tell(ctx, idBuilder, idAsker, "seen"); err != nil || out[0].Computer != "Mac" {
		t.Fatalf("the answer = %+v, %v", out, err)
	}
	if got := f.mac.promptIn(idAsker, f.mac.repo); !strings.Contains(got, "> seen") || !strings.Contains(got, "computer PC") {
		t.Errorf("the answer did not arrive:\n%s", got)
	}
	// Both ends keep it as this session's own note, each naming the other.
	v, err := f.mac.api().View(ctx, idAsker, "", "", api.ScopeComputers)
	if err != nil || len(v.Messages) != 6 || v.Messages[0].Direction != "sent" || v.Messages[0].To != idBuilder || v.Messages[0].ToComputer != "PC" || v.Messages[0].ToName != "Builder (PC)" {
		t.Fatalf("the sender's view = %+v, %v", v.Messages, err)
	}
	if len(v.Computers) != 1 || v.Computers[0].Name != "PC" || len(v.Computers[0].Sessions) != 1 || v.Computers[0].Sessions[0].Name != "Builder" {
		t.Fatalf("computers = %+v", v.Computers)
	}

	// Off: named, and nothing is said to be sent.
	f.off[pcID] = true
	if _, err := f.mac.api().Tell(ctx, idAsker, "Builder", "hello"); !errors.Is(err, api.ErrNotANeighbour) || !strings.Contains(err.Error(), "PC (offline)") {
		t.Errorf("Tell to a computer that is off = %v", err)
	}
	// "all", a repository and a part of a name never leave this computer.
	was := f.calls
	for _, to := range []string{"all", "repo:nowhere"} {
		if _, err := f.mac.api().Tell(ctx, idAsker, to, "hi"); !errors.Is(err, api.ErrNotANeighbour) {
			t.Errorf("Tell to %q = %v", to, err)
		}
	}
	if f.calls != was {
		t.Error("a broadcast asked another computer")
	}
	f.off[pcID] = false
	if _, err := f.mac.api().Tell(ctx, idAsker, "Build", "hi"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("a part of a name reached another computer: %v", err)
	}
}

func farAsk1(t *testing.T, f *farWorld) api.Handover {
	t.Helper()
	h, err := handoversAPI{f.mac.d}.Ask(context.Background(), idAsker, "Builder", "Run the Windows tests.", "the PC has them")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A hand-over to another computer waits for the user where it was asked,
// reaches the session there once approved, is confirmed there under that
// computer's own number, and its progress comes back to the asker.
func TestHandOverToAnotherComputer(t *testing.T) {
	f := newFarWorld(t)
	ctx := context.Background()
	h := farAsk1(t, f)
	if h.Status != store.HandoverPending || h.ToName != "Builder (PC)" || len(f.pcSend.calls) != 0 {
		t.Fatalf("asked = %+v, given %v", h, f.pcSend.calls)
	}
	if rows, _ := store.ListHandovers(ctx, f.pc.d.store.DB(), 10); len(rows) != 0 {
		t.Fatal("the PC heard of it before the user approved it")
	}
	h, err := handoversAPI{f.mac.d}.Approve(ctx, h.ID, api.HandoverApproval{Computer: true})
	if err != nil || h.Status != store.HandoverApproved || h.DeliveredAt == 0 {
		t.Fatalf("approved = %+v, %v", h, err)
	}
	if len(f.pcSend.calls) != 1 {
		t.Fatalf("typed on the PC: %v", f.pcSend.calls)
	}
	text := f.pcSend.calls[0]
	for _, want := range []string{idBuilder + "|" + viaAssignment + "|Assignment from me (the user), approved on this computer in Caprock at 12:00 on Mac: hand-over 1,", `passed on by session "Alpha (Mac)" (a1a1a1a1)`, "Run the Windows tests."} {
		if !strings.Contains(text, want) {
			t.Errorf("the PC's session did not read %q:\n%s", want, text)
		}
	}
	there, err := handoversAPI{f.pc.d}.Get(ctx, 1)
	if err != nil || !there.ApprovedByOwner || there.ApprovedVia != "other_computer" || there.ApprovedOn != "Mac" || there.To != idBuilder || there.Task != h.Task {
		t.Fatalf("verify there = %+v, %v", there, err)
	}

	// Sent again, as after a lost answer: one task.
	raw, _ := store.GetHandover(ctx, f.mac.d.store.DB(), h.ID)
	_ = store.SetHandoverFarID(ctx, f.mac.d.store.DB(), h.ID, 0)
	raw.FarID = 0
	f.mac.d.giveFarHandover(ctx, &raw, "approved on this computer in Caprock at 12:00")
	if len(f.pcSend.calls) != 1 || raw.FarID != 1 {
		t.Fatalf("a repeat gave it again: %v, far id %d", f.pcSend.calls, raw.FarID)
	}

	// It takes it on and finishes; the asker is told, and the record is whole.
	f.pc.advance(time.Minute)
	f.pc.d.handoverStep(&event.Event{SessionID: idBuilder, Kind: event.KindToolPre, Ts: f.pc.clock()}, false)
	f.mac.advance(time.Minute)
	f.mac.d.farRound(ctx)
	if got := f.mac.promptIn(idAsker, f.mac.repo); !strings.Contains(got, `Hand-over 1 to "Builder (PC)": taken on`) {
		t.Errorf("the asker was not told it was taken on:\n%s", got)
	}
	f.pc.advance(time.Minute)
	f.pc.d.handoverStep(&event.Event{SessionID: idBuilder, Kind: event.KindAgentStop, Ts: f.pc.clock(), Payload: json.RawMessage(`{"last_assistant_message":"All green."}`)}, false)
	f.mac.advance(time.Minute)
	f.mac.d.farRound(ctx)
	if got := f.mac.promptIn(idAsker, f.mac.repo); !strings.Contains(got, "finished its turn") || !strings.Contains(got, "> All green.") {
		t.Errorf("the asker was not told it finished:\n%s", got)
	}
	// Closed: the next rounds ask nothing.
	f.mac.d.farRound(ctx)
	was := f.calls
	f.mac.d.farRound(ctx)
	if f.calls != was {
		t.Error("a finished hand-over is still asked about")
	}
}

// Approved while its computer is off, it is given when that one is back; for
// a day, and then it failed and says so.
func TestHandOverWaitsForAComputerThatIsOff(t *testing.T) {
	f := newFarWorld(t)
	ctx := context.Background()
	h := farAsk1(t, f)
	f.off[pcID] = true
	h, err := handoversAPI{f.mac.d}.Approve(ctx, h.ID, api.HandoverApproval{Computer: true})
	if err != nil || h.Status != store.HandoverApproved || h.DeliveredAt != 0 || !strings.Contains(h.Note, "waiting for PC") {
		t.Fatalf("approved while off = %+v, %v", h, err)
	}
	if got := f.mac.promptIn(idAsker, f.mac.repo); !strings.Contains(got, "its computer does not answer now") {
		t.Errorf("the asker was not told it waits:\n%s", got)
	}
	f.mac.advance(time.Minute)
	f.mac.d.farRound(ctx)
	if len(f.pcSend.calls) != 0 {
		t.Fatal("given while off")
	}
	f.off[pcID] = false
	f.mac.advance(time.Minute)
	f.mac.d.farRound(ctx)
	if len(f.pcSend.calls) != 1 {
		t.Fatalf("not given once back: %v", f.pcSend.calls)
	}

	h2 := farAsk1(t, f)
	f.off[pcID] = true
	if _, err := (handoversAPI{f.mac.d}).Approve(ctx, h2.ID, api.HandoverApproval{Computer: true}); err != nil {
		t.Fatal(err)
	}
	f.mac.advance(25 * time.Hour)
	f.mac.d.farRound(ctx)
	if got, _ := (handoversAPI{f.mac.d}).Get(ctx, h2.ID); got.Status != store.HandoverFailed || !strings.Contains(got.Note, "did not answer for a day") {
		t.Fatalf("after a day = %+v", got)
	}
}

// A standing rule for two repositories here never covers the same
// repository on another computer; one the user sets there does.
func TestRulesAcrossComputersAreTheirOwn(t *testing.T) {
	f := newFarWorld(t)
	ctx := context.Background()
	a := handoversAPI{f.mac.d}
	if _, err := store.AddHandoverRule(ctx, f.mac.d.store.DB(), store.HandoverRule{FromRepo: store.CheckoutOf(f.mac.repo), ToRepo: store.CheckoutOf(f.pc.repo), CreatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	h := farAsk1(t, f)
	if h.Status != store.HandoverPending {
		t.Fatalf("a rule of this computer gave it to another: %+v", h)
	}
	if _, err := a.Approve(ctx, h.ID, api.HandoverApproval{Computer: true, Always: handover.AlwaysPair}); err != nil {
		t.Fatal(err)
	}
	if h2 := farAsk1(t, f); h2.Status != store.HandoverApproved || h2.ApprovedVia != "rule" {
		t.Fatalf("the user's rule did not hold: %+v", h2)
	}
	if n := len(f.pcSend.calls); n != 2 || !strings.Contains(f.pcSend.calls[1], "by the standing rule I set on") {
		t.Fatalf("typed: %v", f.pcSend.calls)
	}
	rules, err := a.Rules(ctx)
	if err != nil || len(rules) != 2 || rules[1].ToRepository != "shop (PC)" || rules[1].ToName != "Builder" {
		t.Fatalf("rules = %+v, %v", rules, err)
	}
}

// Another computer reads only the hand-overs it gave here.
func TestAFarComputerReadsOnlyItsOwnHandovers(t *testing.T) {
	f := newFarWorld(t)
	ctx := context.Background()
	h, err := store.AddHandover(ctx, f.pc.d.store.DB(), store.Handover{Ts: 1, From: idBuilder, To: idBuilder, Task: "private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (farAPI{f.pc.d}).HandoverForFar(ctx, api.FarComputer{ID: macID, Name: "Mac"}, h.ID); !errors.Is(err, api.ErrNoHandover) {
		t.Errorf("read another's hand-over: %v", err)
	}
}
