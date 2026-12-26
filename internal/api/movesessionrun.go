package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/projects"
	"github.com/dspv/caprock/internal/readiness"
	"github.com/dspv/caprock/internal/store"
)

// Running a move (ADR-137, movesession.go), on the computer the user clicked
// on. Each end is this computer or one it links to, so a session goes from
// here to a server, comes back from it, and goes from one server to another
// by the same steps: read both ends, pack there, carry the parts, start, end
// the old one.

const (
	// moveCallWait bounds one ordinary request to a linked computer;
	// movePackWait one that packs a repository.
	moveCallWait = time.Minute
	movePackWait = 10 * time.Minute
	// moveCloneWait bounds cloning the repository there first.
	moveCloneWait = 30 * time.Minute
)

var (
	movePoll = time.Second
	// moveLostFor is how long the other computer may not answer while the
	// session starts there before the move is given up as unknown.
	moveLostFor = 3 * time.Minute
	// moveStartMax bounds the start there as a whole: over a project's setup
	// command at its longest (wtsetup.DefaultTimeout).
	moveStartMax = 15 * time.Minute
)

// moveErr is why a move stopped, and what the page does about it: "update"
// (an older Caprock on one side), "wait" (in a turn), "missing" (the
// repository is not there), "offline", "timeout", "unknown" (it may have
// started there) or "error".
type moveErr struct{ msg, state string }

func (e *moveErr) Error() string { return e.msg }

type moveLeaving interface {
	state(ctx context.Context) (MoveState, error)
	pack(ctx context.Context, known []string) (string, MoveManifest, error)
	read(ctx context.Context, id string, file int, off int64) ([]byte, error)
	finished(ctx context.Context, id string, to store.SessionMove) (MoveEnd, error)
	drop(ctx context.Context, id string)
}

type moveArriving interface {
	look(ctx context.Context, st MoveState) (MoveLook, error)
	begin(ctx context.Context, m MoveManifest) (string, error)
	write(ctx context.Context, id string, file int, off int64, b []byte) error
	start(ctx context.Context, id string) (MoveProgress, error)
	progress(ctx context.Context, id string) (MoveProgress, error)
	drop(ctx context.Context, id string)
	clone(ctx context.Context, url string) error
}

// ---- this computer

type moveHere struct {
	s       *Server
	session string
}

func (h moveHere) state(ctx context.Context) (MoveState, error) {
	return h.s.mover().MoveState(ctx, h.session)
}
func (h moveHere) pack(ctx context.Context, known []string) (string, MoveManifest, error) {
	return h.s.movePack(ctx, h.session, known)
}
func (h moveHere) read(_ context.Context, id string, file int, off int64) ([]byte, error) {
	return h.s.moveRead(id, file, off)
}
func (h moveHere) finished(ctx context.Context, id string, to store.SessionMove) (MoveEnd, error) {
	return h.s.moveFinished(ctx, id, to)
}
func (h moveHere) drop(_ context.Context, id string) { h.s.movesOut.drop(id) }

type moveToHere struct{ s *Server }

func (h moveToHere) look(ctx context.Context, st MoveState) (MoveLook, error) {
	return h.s.moveLook(ctx, st.Checkout, st.Have, st.Mode)
}
func (h moveToHere) begin(ctx context.Context, m MoveManifest) (string, error) {
	return h.s.moveBegin(ctx, m)
}
func (h moveToHere) write(_ context.Context, id string, file int, off int64, b []byte) error {
	_, err := h.s.moveWrite(id, file, off, b)
	return err
}
func (h moveToHere) start(_ context.Context, id string) (MoveProgress, error) {
	return h.s.moveStart(id)
}
func (h moveToHere) progress(_ context.Context, id string) (MoveProgress, error) {
	return h.s.moveProgress(id)
}
func (h moveToHere) drop(_ context.Context, id string) { h.s.movesIn.drop(id) }

func (h moveToHere) clone(ctx context.Context, addr string) error {
	parent := h.s.cloneDir()
	if h.s.d.Projects == nil || parent == "" {
		return errors.New("there is no folder on this computer to clone it into")
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	op, _, err := h.s.d.Projects.Clone("move-"+hex.EncodeToString(b[:]), addr, parent, "")
	if err != nil {
		return err
	}
	for {
		if !sleepCtx(ctx, movePoll) {
			return ctx.Err()
		}
		for _, o := range h.s.d.Projects.Ops() {
			if o.ID != op.ID {
				continue
			}
			switch o.State {
			case projects.OpDone:
				return nil
			case projects.OpFailed:
				return errors.New(o.Error)
			}
		}
	}
}

// ---- a linked computer

type moveFar struct {
	s       *Server
	id      string
	st      peers.Status
	session string
}

func (f moveFar) call(ctx context.Context, wait time.Duration, method, path string, body, out any) error {
	return f.s.moveCall(ctx, f.id, f.st, wait, method, path, body, out)
}

func (f moveFar) state(ctx context.Context) (st MoveState, err error) {
	return st, f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/state", map[string]any{"v": MoveVersion, "session": f.session}, &st)
}
func (f moveFar) pack(ctx context.Context, known []string) (string, MoveManifest, error) {
	var p movePacked
	err := f.call(ctx, movePackWait, http.MethodPost, "/v1/move/pack", map[string]any{"v": MoveVersion, "session": f.session, "known": known}, &p)
	return p.ID, p.Manifest, err
}
func (f moveFar) read(ctx context.Context, id string, file int, off int64) ([]byte, error) {
	var p struct {
		Data string `json:"data"`
	}
	if err := f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/pack/"+id+"/part", map[string]any{"file": file, "off": off}, &p); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(p.Data)
}
func (f moveFar) finished(ctx context.Context, id string, to store.SessionMove) (end MoveEnd, err error) {
	return end, f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/pack/"+id+"/finished", map[string]string{"session": to.SessionID, "name": to.Name}, &end)
}

type moveToFar struct{ moveFar }

func (f moveFar) drop(ctx context.Context, id string) {
	_ = f.call(ctx, machineLeaveWait, http.MethodDelete, "/v1/move/pack/"+id, nil, nil)
}
func (f moveToFar) drop(ctx context.Context, id string) {
	_ = f.call(ctx, machineLeaveWait, http.MethodDelete, "/v1/move/in/"+id, nil, nil)
}
func (f moveToFar) look(ctx context.Context, st MoveState) (l MoveLook, err error) {
	return l, f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/look", moveLookAsk{V: MoveVersion, Checkout: st.Checkout, Have: st.Have, Mode: st.Mode}, &l)
}
func (f moveToFar) begin(ctx context.Context, m MoveManifest) (string, error) {
	var b struct {
		ID string `json:"id"`
	}
	err := f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/in", map[string]any{"manifest": m}, &b)
	return b.ID, err
}
func (f moveToFar) write(ctx context.Context, id string, file int, off int64, b []byte) error {
	return f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/in/"+id+"/part",
		map[string]any{"file": file, "off": off, "data": base64.StdEncoding.EncodeToString(b)}, nil)
}
func (f moveToFar) start(ctx context.Context, id string) (p MoveProgress, err error) {
	return p, f.call(ctx, moveCallWait, http.MethodPost, "/v1/move/in/"+id+"/start", struct{}{}, &p)
}
func (f moveToFar) progress(ctx context.Context, id string) (p MoveProgress, err error) {
	return p, f.call(ctx, moveCallWait, http.MethodGet, "/v1/move/in/"+id, nil, &p)
}
func (f moveToFar) clone(ctx context.Context, addr string) error {
	var rep readiness.Report
	if state, msg := f.s.joinClone(ctx, f.id, addr, &rep); state == joinplan.Failed {
		return errors.New(msg)
	}
	return nil
}

// moveCall makes one request to a linked computer. An older Caprock there
// has no such route: its router answers 404 or 405, its gate 403.
func (s *Server) moveCall(ctx context.Context, id string, st peers.Status, wait time.Duration, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://caprock"+path, rd)
	if err != nil {
		return err
	}
	req.URL = &url.URL{Path: path}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := s.d.Machines.Do(id, req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return &moveErr{state: "timeout", msg: st.Name + " did not answer in time"}
		}
		return &moveErr{state: "offline", msg: st.Name + ": " + err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return &moveErr{state: "offline", msg: st.Name + ": " + err.Error()}
	}
	if res.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
			V     int    `json:"v"`
		}
		_ = json.Unmarshal(data, &e)
		switch {
		case e.V > MoveVersion:
			return &moveErr{state: "update", msg: "Update Caprock on this computer: " + st.Name + " moves sessions in a newer way"}
		case e.V != 0, res.StatusCode == http.StatusNotFound, res.StatusCode == http.StatusMethodNotAllowed, res.StatusCode == http.StatusNotImplemented,
			res.StatusCode == http.StatusForbidden && isMoveTarget(st.Kind, st.Role):
			return &moveErr{state: "update", msg: "Update Caprock on " + st.Name + ": the one there cannot move sessions yet"}
		case res.StatusCode == http.StatusGone:
			return &moveErr{state: "gone", msg: e.Error}
		case res.StatusCode == http.StatusForbidden:
			return &moveErr{state: "error", msg: st.Name + " does not let this computer start sessions there"}
		case e.Error == "":
			e.Error = res.Status
		}
		return &moveErr{state: "error", msg: e.Error}
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return &moveErr{state: "error", msg: st.Name + " answered something this Caprock does not read"}
	}
	return nil
}

// ---- the move

// moveAsk is the body of both local routes: session on computer From ("" for
// this one) to computer To.
type moveAsk struct {
	Session string `json:"session"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	// Clone: the repository is not on To, and the user said to clone it.
	Clone bool `json:"clone,omitempty"`
}

// MoveCheck is POST /v1/moves/check: what a move would do, before it does.
type MoveCheck struct {
	// From and To are the two computers' names.
	From     string `json:"from"`
	To       string `json:"to"`
	Branch   string `json:"branch,omitempty"`
	Unpushed int    `json:"unpushed"`
	Changed  int    `json:"changed"`
	New      int    `json:"new"`
	Nested   int    `json:"nested,omitempty"`
	// Hidden are changed files git was told to take as unchanged: they stay.
	Hidden int `json:"hidden,omitempty"`
	// Live and Owned: whether the session there is ended by the move.
	Live     bool `json:"live"`
	Owned    bool `json:"owned"`
	Shells   int  `json:"shells,omitempty"`
	Monitors int  `json:"monitors,omitempty"`
	// Repo is the copy on To, "" when there is none; CloneURL then says
	// where it can be cloned from.
	Repo     string `json:"repo,omitempty"`
	CloneURL string `json:"clone_url,omitempty"`
	// Asks and SignedOut are MoveReady's.
	Asks      bool `json:"asks,omitempty"`
	SignedOut bool `json:"signed_out,omitempty"`
	// Refusal is why it cannot move now; State is moveErr's word for it.
	Refusal string `json:"refusal,omitempty"`
	State   string `json:"state,omitempty"`
}

func (s *Server) moveEnds(ask moveAsk) (moveLeaving, moveArriving, string, error) {
	if ask.Session == "" || ask.From == ask.To {
		return nil, nil, "", errors.New(`say what goes where: {"session": "<id>", "from": "<computer>", "to": "<computer>"}, one of the two may be this computer ("")`)
	}
	var out moveLeaving = moveHere{s, ask.Session}
	var in moveArriving = moveToHere{s}
	name := s.mover().MoveComputer()
	if ask.From != "" {
		st, err := s.d.Machines.Get(ask.From)
		if err != nil {
			return nil, nil, "", err
		}
		out = moveFar{s, ask.From, st, ask.Session}
	}
	if ask.To != "" {
		st, err := s.d.Machines.Get(ask.To)
		if err != nil {
			return nil, nil, "", err
		}
		in, name = moveToFar{moveFar{s: s, id: ask.To, st: st}}, st.Name
	}
	return out, in, name, nil
}

// checkMove reads both ends. A MoveCheck with a Refusal is an answer, not an
// error.
func (s *Server) checkMove(ctx context.Context, out moveLeaving, in moveArriving, to string) (MoveState, MoveLook, MoveCheck) {
	c := MoveCheck{To: to}
	stop := func(err error) MoveCheck {
		c.Refusal, c.State = err.Error(), "error"
		var me *moveErr
		if errors.As(err, &me) {
			c.State = me.state
		}
		return c
	}
	st, err := out.state(ctx)
	if err != nil {
		return st, MoveLook{}, stop(err)
	}
	c.From, c.Branch, c.Unpushed, c.Changed, c.New, c.Nested = st.Computer, st.Checkout.Branch, st.Checkout.Unpushed, st.Checkout.Changed, st.Checkout.New, len(st.Checkout.Nested)
	c.Hidden = len(st.Checkout.Hidden)
	c.Live, c.Owned, c.Shells, c.Monitors = st.Live, st.Owned, st.Shells, st.Monitors
	if st.Refusal != "" {
		c.Refusal, c.State = st.Refusal, "error"
		if st.Wait {
			c.State = "wait"
		}
		return st, MoveLook{}, c
	}
	l, err := in.look(ctx, st)
	if err != nil {
		return st, l, stop(err)
	}
	c.Repo, c.Asks, c.SignedOut = l.Repo, l.Asks, l.SignedOut
	switch {
	case !l.Installed:
		c.Refusal, c.State = "Claude Code is not installed on "+to, "error"
	case l.Repo == "":
		c.State, c.CloneURL = "missing", st.Checkout.CloneURL
		if c.CloneURL == "" {
			c.Refusal = "This repository is not a project on " + to + ", and has no address to clone it from: add it there first"
		}
	}
	return st, l, c
}

func (s *Server) moveLocal(w http.ResponseWriter, r *http.Request, ask *moveAsk) bool {
	return s.machinesLocal(w, r) && s.requireMover(w) && decodeLimited(w, r, 4<<10, ask, `{"session": "<id>", "from"?: "<computer>", "to"?: "<computer>", "clone"?: true}`)
}

// handleMoveCheck is POST /v1/moves/check.
func (s *Server) handleMoveCheck(w http.ResponseWriter, r *http.Request) {
	var ask moveAsk
	if !s.moveLocal(w, r, &ask) {
		return
	}
	out, in, to, err := s.moveEnds(ask)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_, _, c := s.checkMove(r.Context(), out, in, to)
	writeJSON(w, http.StatusOK, c)
}

// MoveResult is a finished move's last line.
type MoveResult struct {
	MoveArrived
	// Machine is the computer it runs on now, "" for this one, and Name its
	// name.
	Machine string `json:"machine"`
	Name    string `json:"name"`
	MoveEnd
}

// handleMove is POST /v1/moves, answered as NDJSON:
//
//	{"step": "reading"|"cloning"|"packing"|"sending"|"starting", "sent"?, "total"?}
//	{"moved": MoveResult}                 the last line, on success
//	{"error": "...", "state": "..."}      the last line, on failure
//
// Leaving the page cancels it until the session is starting there; from then
// on it is carried through.
func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	var ask moveAsk
	if !s.moveLocal(w, r, &ask) {
		return
	}
	out, in, to, err := s.moveEnds(ask)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	key := ask.From + "/" + ask.Session
	if _, busy := s.moving.LoadOrStore(key, true); busy {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this session is being moved already"})
		return
	}
	defer s.moving.Delete(key)
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	line := func(v any) {
		_ = enc.Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}
	res, err := s.runMove(r.Context(), ask, out, in, to, line)
	if err != nil {
		var me *moveErr
		if !errors.As(err, &me) {
			me = &moveErr{state: "error", msg: err.Error()}
		}
		s.d.Log.Info("session not moved", "component", "move", "session", ask.Session, "from", ask.From, "to", ask.To, "state", me.state, "err", me.msg)
		line(map[string]string{"error": me.msg, "state": me.state})
		return
	}
	s.d.Log.Info("session moved", "component", "move", "session", ask.Session, "from", ask.From, "to", ask.To, "as", res.SessionID)
	for _, id := range []string{ask.From, ask.To} {
		if id != "" {
			s.MachineChanged(id)
		}
	}
	line(map[string]MoveResult{"moved": res})
}

func (s *Server) runMove(ctx context.Context, ask moveAsk, out moveLeaving, in moveArriving, to string, line func(any)) (res MoveResult, err error) {
	step := func(name string) { line(map[string]string{"step": name}) }
	step("reading")
	st, look, c := s.checkMove(ctx, out, in, to)
	if c.Refusal != "" {
		return res, &moveErr{state: c.State, msg: c.Refusal}
	}
	if look.Repo == "" {
		if !ask.Clone {
			return res, &moveErr{state: "missing", msg: "This repository is not on " + to + " yet"}
		}
		step("cloning")
		cctx, cancel := context.WithTimeout(ctx, moveCloneWait)
		err := in.clone(cctx, st.Checkout.CloneURL)
		cancel()
		if err != nil {
			return res, &moveErr{state: "error", msg: "The repository did not clone on " + to + ": " + err.Error()}
		}
		if look, err = in.look(ctx, st); err != nil {
			return res, err
		}
		if look.Repo == "" {
			return res, &moveErr{state: "error", msg: "The repository was cloned on " + to + ", but it is not the one this session works in"}
		}
	}
	// What was made at either end goes when the move does not come off.
	late := context.WithoutCancel(ctx)
	step("packing")
	packID, m, err := out.pack(ctx, look.Known)
	if err != nil {
		return res, err
	}
	packed, begun := true, ""
	defer func() {
		if packed {
			out.drop(late, packID)
		}
		if begun != "" {
			in.drop(late, begun)
		}
	}()
	if begun, err = in.begin(ctx, m); err != nil {
		return res, err
	}
	var total, sent int64
	for _, f := range m.Files {
		total += f.Size
	}
	sending := func() { line(map[string]any{"step": "sending", "sent": sent, "total": total}) }
	sending()
	for i, f := range m.Files {
		for off := int64(0); off < f.Size; {
			b, err := out.read(ctx, packID, i, off)
			if err == nil && len(b) == 0 {
				err = errors.New("the session stopped arriving part-way")
			}
			if err == nil {
				err = in.write(ctx, begun, i, off, b)
			}
			if err != nil {
				return res, err
			}
			off += int64(len(b))
			sent += int64(len(b))
			sending()
		}
	}
	if err := ctx.Err(); err != nil {
		return res, &moveErr{state: "error", msg: "cancelled"}
	}
	step("starting")
	got, err := s.awaitArrival(late, in, begun, to)
	if err != nil {
		return res, err
	}
	begun = "" // its answer is kept there for a while; nothing to remove
	res = MoveResult{MoveArrived: got, Machine: ask.To, Name: to}
	end, err := out.finished(late, packID, store.SessionMove{Machine: ask.To, Name: to, SessionID: got.SessionID, At: time.Now().UnixMilli()})
	if err != nil {
		// It runs there; only the old one was not told.
		s.d.Log.Warn("moved, but the session it left was not ended", "component", "move", "session", ask.Session, "err", err)
		end = MoveEnd{LeftRunning: st.Live}
	} else {
		packed = false
	}
	res.MoveEnd = end
	return res, nil
}

// awaitArrival starts the session there and waits for its answer. A link
// that drops meanwhile is waited out: until it says, nobody knows whether the
// session runs, and the one here must not be ended.
func (s *Server) awaitArrival(ctx context.Context, in moveArriving, id, to string) (MoveArrived, error) {
	unknown := &moveErr{state: "unknown", msg: to + " stopped answering while the session was starting there. It may be running: look there before you go on here. Nothing here was ended."}
	p, err := in.start(ctx, id)
	began := time.Now()
	lost := began
	for first := true; ; first = false {
		var me *moveErr
		if !first && time.Since(began) > moveStartMax {
			return MoveArrived{}, unknown
		}
		switch {
		case err == nil:
			lost = time.Now()
		case errors.As(err, &me) && me.state == "gone" && !first:
			// Its daemon restarted meanwhile: a session it had started
			// outlives that, and it no longer knows of the move.
			return MoveArrived{}, unknown
		case errors.As(err, &me) && (me.state == "offline" || me.state == "timeout"):
			if time.Since(lost) > moveLostFor {
				return MoveArrived{}, unknown
			}
		default:
			return MoveArrived{}, err
		}
		switch p.State {
		case moveDone:
			if p.Arrived != nil {
				return *p.Arrived, nil
			}
			return MoveArrived{}, errors.New("the session started, but its id did not arrive")
		case moveFailed:
			return MoveArrived{}, &moveErr{state: "error", msg: fmt.Sprintf("It did not start on %s: %s. The session is still where it was.", to, strings.TrimRight(strings.TrimSpace(p.Error), "."))}
		}
		sleepCtx(ctx, movePoll)
		p, err = in.progress(ctx, id)
		if err == nil && p.State == moveReceiving {
			// The request to start never arrived. Asking again is safe: it
			// starts once.
			p, err = in.start(ctx, id)
		}
		if err != nil {
			p = MoveProgress{}
		}
	}
}
