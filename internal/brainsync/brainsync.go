// Package brainsync makes 2nd Brain one memory across the user's own linked
// computers (ADR-118; 03-contracts.md § 2nd Brain across computers).
//
// A link runs one way (ADR-067): the computer that linked the others — the
// controller — reaches them, never the reverse. So the controller is the
// brain's home and drives every exchange: on each round it sends a reader
// what changed in the home's brain since the reader last took it in, and
// takes back what the reader's sessions learned, in one request through the
// existing end-to-end encrypted channel (POST /v1/brain/sync). Every computer
// then answers recall, the handoff and the MCP tools from its own database —
// the home's memories included — so the 150 ms recall budget is never spent
// on a network, and a reader whose home is asleep still knows everything up
// to the last round, and says how old that is.
//
// What a reader learns while its home is offline waits in its brain_changes
// after the cursor the home last took (the queue is the log itself) and goes
// on the next round; nothing is lost and nothing is taken twice.
//
// Being linked is not enough: a computer gets the brain only once the user
// chose it (Home.Shares), so a stand or a colleague's computer linked for its
// agents holds none of it.
//
// Computers that already hold one brain exchange with each other directly
// too, whichever of them links which (ADR-118, amended 2026-12-29): with the
// home switched off, the others stay level. A reader takes a round from its
// home, from a computer its home says it shares with, and from one it shares
// with itself as that computer's home. Any other computer allowed here — a
// second person's on a shared server — is told no, so two people's brains
// never meet on a computer both reach.
package brainsync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/store"
)

// Path is the route a reader answers on, for a computer allowed there only.
const Path = "/v1/brain/sync"

// Timing of the rounds.
const (
	// Interval is how often the home starts a round with each computer.
	Interval = 3 * time.Minute
	// FirstRound is how long after start the first round waits, so a
	// daemon's start is not slowed by it.
	FirstRound = 30 * time.Second
	// Stale is how long a reader goes without hearing from its home before
	// it says the home is offline: three rounds missed and a little more.
	Stale = 10 * time.Minute
	// RoundWait bounds one request through the link.
	RoundWait = 45 * time.Second
	// MaxPages bounds the pages one round moves each way, so a first round
	// with a big brain is spread over a few rounds rather than one long one.
	MaxPages = 25
	// bodyMax is the most a reply may hold (the link's own limit is 32 MB).
	bodyMax = 24 << 20
)

// Peer is a brain as it names itself to another: its 2nd Brain id and the
// computer's name.
type Peer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Machine is its relay id, in Request.Family only.
	Machine string `json:"machine,omitempty"`
}

// Request is POST /v1/brain/sync's body, from the home to a reader.
type Request struct {
	From Peer `json:"from"`
	// After is how far the home has taken in the reader's changes: the
	// reader sends what changed after it.
	After int64 `json:"after"`
	// Batch is the home's changes after what the reader said it received.
	Batch *store.BrainSyncBatch `json:"batch,omitempty"`
	// Family names the other brains the caller shares with, on a round's
	// first request; null on the others and from an older Caprock.
	Family []Peer `json:"family"`
	// Chosen says the user turned sharing on for this computer there. A
	// caller that does not say so is a Caprock from before the choice, taken
	// only when the two brains already exchanged.
	Chosen bool `json:"chosen,omitempty"`
}

// Response is the reader's answer.
type Response struct {
	Self Peer `json:"self"`
	// On is the reader's own switch, One 2nd Brain across my computers.
	On bool `json:"on"`
	// Home says the reader takes the caller's round: it is its brain's home,
	// or holds the same brain already. When not, HomeName names the computer
	// it takes as its home, and nothing was exchanged.
	Home     bool   `json:"home"`
	HomeName string `json:"home_name,omitempty"`
	// Received is how far the reader has taken in the home's changes.
	Received int64 `json:"received"`
	// Batch is the reader's changes after Request.After.
	Batch *store.BrainSyncBatch `json:"batch,omitempty"`
}

// Caller is the computer a request came from, as this one's devices.json
// knows it.
type Caller struct {
	Device string
	Name   string
}

// Reader is the side that answers: every computer some other one links.
type Reader struct {
	Store *store.Store
	// On is the switch on this computer.
	On func() bool
	// Home is the device id of the computer this one takes as its home, and
	// its name; "" when none reaches it.
	Home func() (device, name string)
	// Links reports whether this computer shares its brain, as the home,
	// with the one machines.json lists as machine. nil is none.
	Links func(machine string) bool
	// Scope is what never leaves this computer.
	Scope func() store.BrainSyncScope
	// Name is this computer's name.
	Name func() string
	// Changed is told when a batch changed the brain here.
	Changed func()
	Now     func() time.Time
}

// Serve answers one request from caller.
func (r *Reader) Serve(ctx context.Context, caller Caller, req Request) (Response, error) {
	db := r.Store.DB()
	self, err := store.BrainSyncID(ctx, db)
	if err != nil {
		return Response{}, err
	}
	out := Response{Self: Peer{ID: self, Name: r.Name()}, On: r.On()}
	if !out.On {
		return out, nil
	}
	home, homeName := r.Home()
	isHome := home != "" && home == caller.Device
	if !isHome {
		same, err := r.sameBrain(ctx, home, req.From.ID)
		if err != nil {
			return Response{}, err
		}
		if !same {
			out.HomeName = homeName
			return out, nil
		}
	}
	if !req.Chosen {
		p, err := store.GetBrainSyncPeer(ctx, db, req.From.ID)
		if err != nil {
			return Response{}, err
		}
		if p.ReceivedAt == 0 {
			return out, nil
		}
	}
	out.Home = true
	if req.From.ID == "" || req.From.ID == self {
		return Response{}, errors.New("the request names no other brain")
	}
	now := r.Now().UnixMilli()
	if err := store.NoteBrainSyncCaller(ctx, db, req.From.ID, firstOf(req.From.Name, caller.Name), caller.Device); err != nil {
		return Response{}, err
	}
	if isHome && req.Family != nil {
		family := []store.BrainSyncPeer{}
		for _, p := range req.Family {
			if p.ID != "" && p.ID != self && p.ID != req.From.ID && len(family) < maxFamily {
				family = append(family, store.BrainSyncPeer{Peer: p.ID, Name: p.Name, Machine: p.Machine})
			}
		}
		if err := r.Store.SetBrainSyncVouched(ctx, req.From.ID, family); err != nil {
			return Response{}, err
		}
	}
	if req.Batch != nil {
		take := r.Store.ImportBrainBatch
		if isHome {
			take = r.Store.ImportHomeBatch
		}
		got, err := take(ctx, req.From.ID, *req.Batch, now)
		if err != nil {
			return Response{}, err
		}
		if (got.Added > 0 || got.Updated > 0 || got.Deleted > 0 || got.Edges > 0) && r.Changed != nil {
			r.Changed()
		}
	} else if err := touch(ctx, db, req.From.ID, now); err != nil {
		return Response{}, err
	}
	p, err := store.GetBrainSyncPeer(ctx, db, req.From.ID)
	if err != nil {
		return Response{}, err
	}
	out.Received = p.Received
	b, err := store.ExportBrainChanges(ctx, db, req.After, req.From.ID, store.BrainSyncPage, r.Scope())
	if err != nil {
		return Response{}, err
	}
	out.Batch = &b
	return out, nil
}

// maxFamily bounds the computers one home may name.
const maxFamily = 200

// sameBrain reports whether the brain named peer is one this computer's
// already exchanges with: this computer is its home, or home, the device
// this one takes as its home, said it shares with it too.
func (r *Reader) sameBrain(ctx context.Context, home, peer string) (bool, error) {
	if peer == "" {
		return false, nil
	}
	p, err := store.GetBrainSyncPeer(ctx, r.Store.DB(), peer)
	if err != nil {
		return false, err
	}
	if p.Machine != "" && r.Links != nil && r.Links(p.Machine) {
		return true, nil
	}
	if p.Vouched == "" || home == "" {
		return false, nil
	}
	h, err := store.GetBrainSyncPeer(ctx, r.Store.DB(), p.Vouched)
	return err == nil && h.Device == home, err
}

// touch says the home was heard from now, its cursor kept.
func touch(ctx context.Context, q store.Querier, peer string, now int64) error {
	_, err := q.ExecContext(ctx, `UPDATE brain_sync_peers SET received_at = ? WHERE peer = ?`, now, peer)
	return err
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Link is the channel to the computers this one reaches (peers.Manager).
type Link interface {
	List() []peers.Status
	// Check asks computer id what this one is there.
	Check(ctx context.Context, id string) (peers.Status, error)
	Do(id string, req *http.Request) (*http.Response, error)
}

// MachineState is how sharing with one linked computer stands, for the
// 2nd Brain screen and Settings → Computers.
type MachineState struct {
	Machine string `json:"machine"`
	Name    string `json:"name"`
	// Peer is its 2nd Brain id, once it answered.
	Peer string `json:"peer,omitempty"`
	// State: "sharing", "off" (its switch is off), "other_home" (it takes
	// another computer as its home; HomeName says which), "old" (its
	// Caprock predates this), "offline", "error", "not_shared" (the user did
	// not choose it: nothing goes there), "paused" (it exchanged before there
	// was a choice, and the user has not made it yet).
	State    string `json:"state"`
	HomeName string `json:"home_name,omitempty"`
	Error    string `json:"error,omitempty"`
	LastOK   int64  `json:"last_ok,omitempty"`
	LastTry  int64  `json:"last_try,omitempty"`
	// Sent and Taken count the memories that went there and came here in
	// this daemon's life.
	Sent  int `json:"sent"`
	Taken int `json:"taken"`
	// HasCopy: it exchanged with this brain at least once, so memories from
	// here are on it, shared with now or not.
	HasCopy bool `json:"has_copy,omitempty"`
}

// Home is the side that drives rounds: the computer that linked the others.
type Home struct {
	Store *store.Store
	Link  Link
	On    func() bool
	// Shares reports whether the user chose machine to hold this brain
	// (ADR-118, amended 2026-12-29). Only then is it asked or sent anything.
	Shares func(ctx context.Context, m peers.Status) bool
	Scope  func() store.BrainSyncScope
	Name   func() string
	// Changed is told when a round changed the brain here.
	Changed func()
	Now     func() time.Time
	Log     *slog.Logger

	// rounds keeps one round at a time: the timer's and Sync now's.
	rounds sync.Mutex
	mu     sync.Mutex
	state  map[string]*MachineState
}

// Run starts a round with every computer every Interval until ctx ends.
func (h *Home) Run(ctx context.Context) {
	t := time.NewTimer(FirstRound)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		h.RoundAll(ctx)
		t.Reset(Interval)
	}
}

// checkWait bounds asking a computer what this one is there.
const checkWait = 15 * time.Second

// Eligible reports whether a linked computer is one to share with: linked
// with full control and not waiting, refused or removed there.
func Eligible(m peers.Status) bool {
	if m.Kind != "machine" {
		return false
	}
	switch m.Status {
	case peers.StatusRevoked, peers.StatusPending, "refused":
		return false
	}
	return true
}

// RoundAll runs one round with each linked computer in turn.
func (h *Home) RoundAll(ctx context.Context) {
	if !h.On() {
		return
	}
	h.rounds.Lock()
	defer h.rounds.Unlock()
	for _, m := range h.Link.List() {
		if ctx.Err() != nil {
			return
		}
		if !h.Shares(ctx, m) {
			h.drop(m.ID)
			continue
		}
		if m.Kind == "" {
			// Not known since this daemon started: ask. Waiting for a screen
			// to ask left a computer nobody sat at sharing nothing for days
			// after a restart (2026-12-29).
			m = h.ask(ctx, m)
		}
		if !Eligible(m) {
			continue
		}
		if err := h.Round(ctx, m); err != nil && h.Log != nil {
			h.Log.Info("2nd Brain round did not finish", "component", "brainsync", "machine", m.ID, "err", err)
		}
	}
}

// ask is computer m as it says it is now; one that does not answer is noted
// as offline, so the screen says why nothing moves.
func (h *Home) ask(ctx context.Context, m peers.Status) peers.Status {
	ctx, cancel := context.WithTimeout(ctx, checkWait)
	defer cancel()
	got, err := h.Link.Check(ctx, m.ID)
	if err != nil {
		h.note(m, func(s *MachineState) { s.State, s.Error, s.LastTry = "offline", err.Error(), h.Now().UnixMilli() })
		return m
	}
	return got
}

// family is the other brains this one shares with as their home, for the
// computer whose brain is except.
func (h *Home) family(ctx context.Context, except string) ([]Peer, error) {
	linked := map[string]bool{}
	for _, m := range h.Link.List() {
		linked[m.ID] = Eligible(m) && h.Shares(ctx, m)
	}
	ps, err := store.ListBrainSyncPeers(ctx, h.Store.DB())
	if err != nil {
		return nil, err
	}
	out := []Peer{}
	for _, p := range ps {
		if p.Peer != except && p.ReceivedAt > 0 && linked[p.Machine] {
			out = append(out, Peer{ID: p.Peer, Name: p.Name, Machine: p.Machine})
		}
	}
	return out, nil
}

// States is every linked computer's state, in the link's order.
func (h *Home) States() []MachineState {
	h.mu.Lock()
	defer h.mu.Unlock()
	linked := map[string]bool{}
	for _, m := range h.Link.List() {
		linked[m.ID] = true
	}
	out := []MachineState{}
	for id, s := range h.state {
		if linked[id] { // one forgotten since is no reader
			out = append(out, *s)
		}
	}
	slices.SortFunc(out, func(a, b MachineState) int {
		if a.Name != b.Name {
			if a.Name < b.Name {
				return -1
			}
			return 1
		}
		if a.Machine < b.Machine {
			return -1
		}
		return 1
	})
	return out
}

// drop forgets how sharing with a computer stood: nothing is shared with it.
func (h *Home) drop(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.state, id)
}

func (h *Home) note(m peers.Status, f func(s *MachineState)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.state == nil {
		h.state = map[string]*MachineState{}
	}
	s := h.state[m.ID]
	if s == nil {
		s = &MachineState{Machine: m.ID}
		h.state[m.ID] = s
	}
	s.Name = m.Name
	f(s)
}

// errOld is a computer whose Caprock has no such route.
var errOld = errors.New("that computer runs a Caprock from before one 2nd Brain across computers: update Caprock there")

// Round is one exchange with computer m: what the home learned goes there,
// what m learned comes here, a page at a time, until both are level or
// MaxPages each way were moved.
func (h *Home) Round(ctx context.Context, m peers.Status) error {
	db := h.Store.DB()
	now := h.Now().UnixMilli()
	h.note(m, func(s *MachineState) { s.LastTry = now })
	self, err := store.BrainSyncID(ctx, db)
	if err != nil {
		return err
	}
	from := Peer{ID: self, Name: h.Name()}
	peer := h.peerOf(ctx, m)
	var after int64
	if peer != "" {
		p, err := store.GetBrainSyncPeer(ctx, db, peer)
		if err != nil {
			return err
		}
		after = p.Received
	}
	family, err := h.family(ctx, peer)
	if err != nil {
		return err
	}
	req := Request{From: from, After: after, Family: family, Chosen: true}
	sent, taken := 0, 0
	for page := 0; page < 2*MaxPages+1; page++ {
		res, err := h.call(ctx, m.ID, req)
		if err != nil {
			state := "offline"
			if errors.Is(err, errOld) {
				state = "old"
			} else if errors.As(err, new(*refusedError)) {
				state = "error"
			}
			h.note(m, func(s *MachineState) { s.State, s.Error = state, err.Error() })
			return err
		}
		if res.Self.ID == "" || res.Self.ID == self {
			err := errors.New("that computer answered with no brain of its own")
			h.note(m, func(s *MachineState) { s.State, s.Error = "error", err.Error() })
			return err
		}
		switch {
		case !res.On:
			h.note(m, func(s *MachineState) { s.Peer, s.State, s.Error, s.HomeName = res.Self.ID, "off", "", "" })
			return nil
		case !res.Home:
			h.note(m, func(s *MachineState) {
				s.Peer, s.State, s.Error, s.HomeName = res.Self.ID, "other_home", "", res.HomeName
			})
			return nil
		}
		peer = res.Self.ID
		if err := store.NoteBrainSyncPeer(ctx, db, peer, firstOf(res.Self.Name, m.Name), m.ID); err != nil {
			return err
		}
		more := false
		if b := res.Batch; b != nil {
			got, err := h.Store.ImportBrainBatch(ctx, peer, *b, h.Now().UnixMilli())
			if err != nil {
				return err
			}
			taken += got.Added + got.Updated
			if (got.Added > 0 || got.Updated > 0 || got.Deleted > 0 || got.Edges > 0) && h.Changed != nil {
				h.Changed()
			}
			req.After, more = b.Through, b.More
		}
		push, err := store.ExportBrainChanges(ctx, db, res.Received, peer, store.BrainSyncPage, h.Scope())
		if err != nil {
			return err
		}
		req.Batch, req.Family = nil, nil
		if push.Through != res.Received || !push.Empty() {
			req.Batch = &push
			sent += len(push.Nodes)
			more = true
		}
		if !more || page >= 2*MaxPages {
			break
		}
	}
	h.note(m, func(s *MachineState) {
		s.Peer, s.State, s.Error, s.HomeName, s.LastOK = peer, "sharing", "", "", h.Now().UnixMilli()
		s.Sent += sent
		s.Taken += taken
	})
	return nil
}

// peerOf is the 2nd Brain id last heard from machine m, if any.
func (h *Home) peerOf(ctx context.Context, m peers.Status) string {
	h.mu.Lock()
	if s := h.state[m.ID]; s != nil && s.Peer != "" {
		h.mu.Unlock()
		return s.Peer
	}
	h.mu.Unlock()
	var peer string
	_ = h.Store.DB().QueryRowContext(ctx, `SELECT peer FROM brain_sync_peers WHERE machine = ? ORDER BY received_at DESC LIMIT 1`, m.ID).Scan(&peer)
	return peer
}

// refusedError is a computer that answered with a refusal.
type refusedError struct {
	status int
	msg    string
}

func (e *refusedError) Error() string { return fmt.Sprintf("%s (%d)", e.msg, e.status) }

func (h *Home) call(ctx context.Context, id string, req Request) (Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, RoundWait)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://machine"+Path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	res, err := h.Link.Do(id, r)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, bodyMax))
	if err != nil {
		return Response{}, err
	}
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return Response{}, errOld
	default:
		var refused struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &refused)
		if refused.Error == "" {
			refused.Error = http.StatusText(res.StatusCode)
		}
		return Response{}, &refusedError{status: res.StatusCode, msg: refused.Error}
	}
	var out Response
	if err := json.Unmarshal(b, &out); err != nil {
		return Response{}, errors.New("that computer's answer did not parse")
	}
	return out, nil
}

// Status is GET /v1/brain/sync: how this computer shares its brain.
type Status struct {
	On   bool `json:"on"`
	Self Peer `json:"self"`
	// Home is this computer's home, when another computer reaches it.
	Home *HomeState `json:"home,omitempty"`
	// Homes are the computers that reach this one, any of which may be the
	// home; the picker shows them when there is more than one.
	Homes []HomeChoice `json:"homes"`
	// Readers are the computers this one links: the home's side.
	Readers []MachineState `json:"readers"`
}

// HomeState is this computer's home as a reader sees it.
type HomeState struct {
	Device string `json:"device"`
	Name   string `json:"name"`
	// LastHeard is when the home last reached this computer, unix ms; 0 for
	// never.
	LastHeard int64 `json:"last_heard,omitempty"`
	// Stale says the home has not been heard from for Stale: answers here
	// come from this computer's copy, as of LastHeard.
	Stale bool `json:"stale"`
	// Memories counts the memories that came from it.
	Memories int `json:"memories"`
	// Picked says the user chose it; false is the default, the first
	// computer allowed here.
	Picked bool `json:"picked"`
}

// HomeChoice is a computer that reaches this one.
type HomeChoice struct {
	Device string `json:"device"`
	Name   string `json:"name"`
}

// HomeOf reads this computer's home's state from what the home last left in
// brain_sync_peers.
func HomeOf(ctx context.Context, q store.Querier, device, name string, picked bool, now time.Time) (*HomeState, error) {
	if device == "" {
		return nil, nil
	}
	h := &HomeState{Device: device, Name: name, Picked: picked}
	err := q.QueryRowContext(ctx, `SELECT received_at, memories FROM brain_sync_peers WHERE device = ? OR (device = '' AND machine = ?) ORDER BY received_at DESC LIMIT 1`, device, device).
		Scan(&h.LastHeard, &h.Memories)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	h.Stale = h.LastHeard == 0 || now.Sub(time.UnixMilli(h.LastHeard)) > Stale
	return h, nil
}
