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
}

// Request is POST /v1/brain/sync's body, from the home to a reader.
type Request struct {
	From Peer `json:"from"`
	// After is how far the home has taken in the reader's changes: the
	// reader sends what changed after it.
	After int64 `json:"after"`
	// Batch is the home's changes after what the reader said it received.
	Batch *store.BrainSyncBatch `json:"batch,omitempty"`
}

// Response is the reader's answer.
type Response struct {
	Self Peer `json:"self"`
	// On is the reader's own switch, One 2nd Brain across my computers.
	On bool `json:"on"`
	// Home says the reader takes the caller as its brain's home; when not,
	// HomeName names the computer it does take, and nothing was exchanged.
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
	if home == "" || home != caller.Device {
		out.HomeName = homeName
		return out, nil
	}
	out.Home = true
	if req.From.ID == "" || req.From.ID == self {
		return Response{}, errors.New("the request names no other brain")
	}
	now := r.Now().UnixMilli()
	if err := store.NoteBrainSyncPeer(ctx, db, req.From.ID, firstOf(req.From.Name, caller.Name), caller.Device); err != nil {
		return Response{}, err
	}
	if req.Batch != nil {
		got, err := r.Store.ImportBrainBatch(ctx, req.From.ID, *req.Batch, now)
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
	// Caprock predates this), "offline", "error".
	State    string `json:"state"`
	HomeName string `json:"home_name,omitempty"`
	Error    string `json:"error,omitempty"`
	LastOK   int64  `json:"last_ok,omitempty"`
	LastTry  int64  `json:"last_try,omitempty"`
	// Sent and Taken count the memories that went there and came here in
	// this daemon's life.
	Sent  int `json:"sent"`
	Taken int `json:"taken"`
}

// Home is the side that drives rounds: the computer that linked the others.
type Home struct {
	Store *store.Store
	Link  Link
	On    func() bool
	Scope func() store.BrainSyncScope
	Name  func() string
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

// eligible reports whether a linked computer is one to share with: linked
// with full control and not waiting, refused or removed there.
func eligible(m peers.Status) bool {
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
		if !eligible(m) {
			continue
		}
		if err := h.Round(ctx, m); err != nil && h.Log != nil {
			h.Log.Info("2nd Brain round did not finish", "component", "brainsync", "machine", m.ID, "err", err)
		}
	}
}

// States is every linked computer's state, in the link's order.
func (h *Home) States() []MachineState {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []MachineState{}
	for _, s := range h.state {
		out = append(out, *s)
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
	req := Request{From: from, After: after}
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
		req.Batch = nil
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
	err := q.QueryRowContext(ctx, `SELECT received_at, memories FROM brain_sync_peers WHERE machine = ? ORDER BY received_at DESC LIMIT 1`, device).
		Scan(&h.LastHeard, &h.Memories)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	h.Stale = h.LastHeard == 0 || now.Sub(time.UnixMilli(h.LastHeard)) > Stale
	return h, nil
}
