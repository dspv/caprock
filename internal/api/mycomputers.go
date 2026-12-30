package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/peers"
)

// *My computers* (ADR-067, amended 2026-12-29): the user ticks which linked
// computers are their own, on one of them, and each of those then reaches
// every other. No group key and no trust passed along: this computer, which
// has full control of each, asks one to let the other in and hands the link
// over, so every pair is an ordinary one-way link of its own, listed and
// removable on both ends.
//
// What the computer asked keeps: the link it gives is redeemed only by the
// computer it names (its relay key), and the device it lists remembers who
// introduced it, so removing the introducer removes it too
// (pairing.Device.By). A computer still cannot survive its own removal.

// mineRefusal is what anything but an allowed computer is told.
const mineRefusal = "this is asked from the owner's other computer, through its link"

// mineOnline bounds the wait for this computer to be reachable.
const mineOnline = 20 * time.Second

// mineLinkWait bounds one pairing between two computers.
const mineLinkWait = 60 * time.Second

// computerLinks is GET /v1/computers/links: who this computer is, and the
// computers it reaches, and those of them it has as the user's own. Ids
// only: no name, relay or token.
type computerLinks struct {
	ID      string   `json:"id"`
	Reaches []string `json:"reaches"`
	Mine    []string `json:"mine"`
}

// MineLink is one direction between two of the user's computers.
type MineLink struct {
	From     string `json:"from"`
	To       string `json:"to"`
	FromName string `json:"from_name"`
	ToName   string `json:"to_name"`
	// State is "linked" (now), "already", or "failed" with Error.
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

type mineSetter interface {
	SetMine(id string, on, met bool) error
}

func (s *Server) selfID() string {
	if s.d.Remote == nil {
		return ""
	}
	return s.d.Remote.RemoteState("").HostID
}

func (s *Server) handleComputerLinks(w http.ResponseWriter, r *http.Request) {
	if fromAllowedComputer(r) == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return
	}
	writeJSON(w, http.StatusOK, s.computerLinksHere())
}

func (s *Server) computerLinksHere() computerLinks {
	out := computerLinks{ID: s.selfID(), Reaches: []string{}, Mine: []string{}}
	if s.d.Machines != nil {
		for _, m := range s.d.Machines.List() {
			if m.Status != peers.StatusRevoked {
				out.Reaches = append(out.Reaches, m.ID)
				if m.Mine {
					out.Mine = append(out.Mine, m.ID)
				}
			}
		}
	}
	return out
}

// introduce makes a link here that only the computer whose relay key is key
// can use. by is the device that asked, "" for this computer's own user.
func (s *Server) introduce(key, by string) (string, int, error) {
	if key == "" || key == s.selfID() {
		return "", http.StatusBadRequest, errors.New("name the computer to let in by its id")
	}
	ps, _ := s.lanState()
	if ps == nil || s.d.Remote == nil || !s.d.Remote.RemoteState("").Enabled {
		return "", http.StatusConflict, errors.New("access from anywhere is off on that computer")
	}
	if live, _ := ps.CodeActive(); live {
		return "", http.StatusConflict, errors.New("that computer is showing a code for another device right now: try again in five minutes")
	}
	code, err := ps.NewCodeForKeyBy(key, by)
	if err != nil {
		return "", http.StatusInternalServerError, err
	}
	link := s.d.Remote.RemoteState(code).Link
	if link == "" {
		ps.ClearCode()
		return "", http.StatusConflict, errors.New("that computer has no link to give")
	}
	return link, 0, nil
}

// handleIntroduceComputer is POST /v1/computers/introduce {"id"}: another of
// the user's computers asks this one to let a third in.
func (s *Server) handleIntroduceComputer(w http.ResponseWriter, r *http.Request) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"id": "<the computer to let in>"}`))
		return
	}
	link, code, err := s.introduce(req.ID, dev.ID)
	if err != nil {
		s.failCode(w, code, err)
		return
	}
	s.d.Log.Info("a linked computer introduced another", "component", "api", "device", dev.ID, "device_name", dev.Name, "machine", req.ID)
	writeJSON(w, http.StatusOK, map[string]string{"link": link})
}

// meet pairs this computer with the one link names, as one of the user's own.
func (s *Server) meet(ctx context.Context, link string) (string, error) {
	st, err := s.d.Machines.Pair(ctx, link)
	if err != nil {
		return "", err
	}
	if sm, ok := s.d.Machines.(mineSetter); ok {
		if err := sm.SetMine(st.ID, true, true); err != nil {
			return "", err
		}
	}
	return st.ID, nil
}

// handleMeetComputer is POST /v1/computers/meet {"link"}: another of the
// user's computers hands this one a link to a third.
func (s *Server) handleMeetComputer(w http.ResponseWriter, r *http.Request) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return
	}
	if s.d.Machines == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("that computer cannot reach others"))
		return
	}
	var req struct {
		Link string `json:"link"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil || req.Link == "" {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"link": "<a link a computer gave>"}`))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), mineLinkWait)
	defer cancel()
	id, err := s.meet(ctx, req.Link)
	if err != nil {
		writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
		return
	}
	s.d.Log.Info("linked with a computer another one introduced", "component", "api", "device", dev.ID, "device_name", dev.Name, "machine", id)
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// handleOwnComputer is POST /v1/computers/own {"id"}: the user ticked this
// computer and that one, which this one reaches already, as their own on
// another of them. A pair linked by hand before had nobody to say so here.
func (s *Server) handleOwnComputer(w http.ResponseWriter, r *http.Request) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return
	}
	setter, ok := s.d.Machines.(mineSetter)
	if !ok {
		s.failCode(w, http.StatusNotImplemented, errors.New("that computer cannot keep which computers are yours"))
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.ID == "" {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"id": "<a computer this one reaches>"}`))
		return
	}
	if _, err := s.d.Machines.Get(req.ID); err != nil {
		writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
		return
	}
	if err := setter.SetMine(req.ID, true, false); err != nil {
		s.fail(w, err)
		return
	}
	s.d.Log.Info("a linked computer is the user's own", "component", "api", "device", dev.ID, "device_name", dev.Name, "machine", req.ID)
	writeJSON(w, http.StatusOK, map[string]string{"id": req.ID})
}

// part ends both directions between this computer and id, here.
func (s *Server) part(ctx context.Context, id string) {
	if s.d.Machines != nil {
		if _, err := s.d.Machines.Get(id); err == nil {
			ctx, cancel := context.WithTimeout(ctx, machineLeaveWait)
			_ = s.d.Machines.Leave(ctx, id)
			cancel()
			_ = s.d.Machines.Forget(id)
		}
	}
	if ps, _ := s.lanState(); ps != nil && len(ps.RevokeKey(id)) > 0 {
		s.saveDevices()
		s.closeRemovedSockets(ps)
		s.devicesChanged()
	}
}

// handlePartComputer is POST /v1/computers/part {"id"}: the user removed that
// computer from their own on another of them.
func (s *Server) handlePartComputer(w http.ResponseWriter, r *http.Request) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.ID == "" {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"id": "<the computer to remove>"}`))
		return
	}
	s.part(r.Context(), req.ID)
	s.d.Log.Info("removed a computer at another one's word", "component", "api", "device", dev.ID, "device_name", dev.Name, "machine", req.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
}

// waitReachable turns this computer's access from anywhere on when it is off,
// since the others are to reach it, and waits for its relay.
func (s *Server) waitReachable(ctx context.Context) error {
	if s.d.Remote == nil {
		return errors.New("this build cannot be reached through a relay")
	}
	if !s.d.Remote.RemoteState("").Enabled {
		if err := s.d.Remote.SetRemote(true, "", ""); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, mineOnline)
	defer cancel()
	for {
		st := s.d.Remote.RemoteState("")
		if st.Status == "online" {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("this computer could not reach its relay: " + st.Error)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// handleLinkMine is POST /v1/machines/mine {"machines": [id…]}: these linked
// computers are the user's own, and each reaches every other, this one
// included. Pairs that are linked stay as they are, so pressing it again
// finishes what an offline computer missed.
func (s *Server) handleLinkMine(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) {
		return
	}
	var req struct {
		Machines []string `json:"machines"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil || len(req.Machines) == 0 || len(req.Machines) > 20 {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"machines": [ids]}, 1 to 20`))
		return
	}
	setter, ok := s.d.Machines.(mineSetter)
	if !ok {
		s.failCode(w, http.StatusNotImplemented, errors.New("this daemon cannot keep which computers are yours"))
		return
	}
	ctx := r.Context()
	type box struct {
		name    string
		err     string
		reaches map[string]bool
		mine    map[string]bool
	}
	boxes := map[string]*box{}
	ids := []string{}
	for _, id := range req.Machines {
		m, err := s.d.Machines.Get(id)
		if err != nil {
			writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
			return
		}
		if boxes[id] == nil {
			boxes[id] = &box{name: m.Name, reaches: map[string]bool{}, mine: map[string]bool{}}
			ids = append(ids, id)
		}
	}
	if err := s.waitReachable(ctx); err != nil {
		s.failCode(w, http.StatusConflict, err)
		return
	}
	self := s.selfID()
	for _, id := range ids {
		if err := setter.SetMine(id, true, false); err != nil {
			s.fail(w, err)
			return
		}
		var l computerLinks
		if _, why := s.farCall(ctx, id, http.MethodGet, "/v1/computers/links", nil, &l); why != "" {
			boxes[id].err = why
			continue
		}
		for _, to := range l.Reaches {
			boxes[id].reaches[to] = true
		}
		for _, to := range l.Mine {
			boxes[id].mine[to] = true
		}
	}
	links := []MineLink{}
	for _, from := range ids {
		for _, to := range append([]string{self}, ids...) {
			if from == to {
				continue
			}
			l := MineLink{From: from, To: to, FromName: boxes[from].name, ToName: "this computer", State: "failed"}
			if b := boxes[to]; b != nil {
				l.ToName = b.name
				if b.err != "" {
					l.Error = b.name + ": " + b.err
				}
			}
			if why := boxes[from].err; why != "" {
				l.Error = boxes[from].name + ": " + why
			}
			switch {
			case l.Error != "":
			case boxes[from].reaches[to]:
				l.State = "already"
				if !boxes[from].mine[to] {
					if _, why := s.farCall(ctx, from, http.MethodPost, "/v1/computers/own", map[string]string{"id": to}, nil); why != "" {
						l.State, l.Error = "failed", boxes[from].name+": "+why
					}
				}
			default:
				if err := s.linkOne(ctx, from, to, self); err != nil {
					l.Error = err.Error()
				} else {
					l.State = "linked"
				}
			}
			links = append(links, l)
		}
	}
	s.d.Log.Info("linked the user's own computers", "component", "api", "computers", len(ids)+1)
	writeJSON(w, http.StatusOK, map[string]any{"links": links})
}

// linkOne lets computer from reach computer to: to makes the link, from
// redeems it.
func (s *Server) linkOne(ctx context.Context, from, to, self string) error {
	var link string
	if to == self {
		l, _, err := s.introduce(from, "")
		if err != nil {
			return errors.New(strings.ReplaceAll(err.Error(), "that computer", "this computer"))
		}
		link = l
	} else {
		var out struct {
			Link string `json:"link"`
		}
		if _, why := s.farCall(ctx, to, http.MethodPost, "/v1/computers/introduce", map[string]string{"id": from}, &out); why != "" {
			return errors.New(why)
		}
		link = out.Link
	}
	ctx, cancel := context.WithTimeout(ctx, mineLinkWait)
	defer cancel()
	if _, why := s.farCall(ctx, from, http.MethodPost, "/v1/computers/meet", map[string]string{"link": link}, nil); why != "" {
		return errors.New(why)
	}
	return nil
}

// handleRemoveMine is DELETE /v1/machines/mine/{id}: that computer is no
// longer one of the user's own. Every other one drops it, both ways, then
// this one does. The answer names those that did not answer: there it stays
// until removed on them.
func (s *Server) handleRemoveMine(w http.ResponseWriter, r *http.Request) {
	if !s.machinesLocal(w, r) {
		return
	}
	id := r.PathValue("id")
	if _, err := s.d.Machines.Get(id); err != nil {
		writeJSON(w, machineErrStatus(err), map[string]string{"error": err.Error()})
		return
	}
	missed := []string{}
	for _, m := range s.d.Machines.List() {
		if m.ID == id || !m.Mine {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*machineLeaveWait)
		_, why := s.farCall(ctx, m.ID, http.MethodPost, "/v1/computers/part", map[string]string{"id": id}, nil)
		cancel()
		if why != "" {
			missed = append(missed, m.Name)
		}
	}
	s.part(r.Context(), id)
	s.d.Log.Info("removed one of the user's own computers everywhere", "component", "api", "machine", id, "missed", len(missed))
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "missed": missed})
}
