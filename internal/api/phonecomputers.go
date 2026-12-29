package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/peers"
)

// *This phone reaches all my computers* (ADR-067, amended 2026-12-30): the
// user links their computers once, and ticks a phone on one of them. That
// phone may then ask this computer to let it into each of *My computers*:
// this one asks that computer for a phone code made for this phone, and the
// phone redeems it there itself, over its own channel. Every pair is an
// ordinary phone of that computer, listed and removable there, and no token
// passes through here.
//
// The tick is given at this computer only, never by a phone, and to a phone
// that may control sessions. Untick it, take its control away or remove it
// here, and the other computers drop it too (pairing.Device.Ref); a computer
// removed from another takes the phones it brought there with it (Device.By).

// phoneCodeWait bounds asking one computer for a code, or to drop a phone.
const phoneCodeWait = 15 * time.Second

// phoneComputer is one of the user's other computers, as a phone lists it.
type phoneComputer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version string `json:"version,omitempty"`
}

// phoneComputers is GET /v1/computers/mine.
type phoneComputers struct {
	// Allowed says this computer lets the phone into the others.
	Allowed   bool            `json:"allowed"`
	Computers []phoneComputer `json:"computers"`
	// More is how many there are when the phone may not list them.
	More int `json:"more,omitempty"`
}

// mineHere is the computers the user ticked as their own.
func (s *Server) mineHere() []peers.Status {
	out := []peers.Status{}
	if s.d.Machines == nil {
		return out
	}
	for _, m := range s.d.Machines.List() {
		if m.Mine {
			out = append(out, m)
		}
	}
	return out
}

// handleComputersMine is GET /v1/computers/mine, asked by a phone: the user's
// other computers, online or not. A phone nobody ticked is told only that
// there are more, so the user learns where the switch is; a viewer not even
// that. One another computer let in here (Ref) may read the list, which it
// has from there already, and ask for nothing.
func (s *Server) handleComputersMine(w http.ResponseWriter, r *http.Request) {
	out := phoneComputers{Computers: []phoneComputer{}}
	mine := s.mineHere()
	dev := deviceFrom(r)
	if dev != nil && dev.Kind == pairing.KindPhone && !dev.Computers && dev.Ref == "" {
		if dev.Role == pairing.RoleController {
			out.More = len(mine)
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	out.Allowed = dev == nil || dev.Computers
	for _, m := range mine {
		out.Computers = append(out.Computers, phoneComputer{ID: m.ID, Name: m.Name, Status: m.Status, Version: m.Version})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleComputerForPhone is POST /v1/computers/mine/{id}/phone, asked by a
// ticked phone: a link that pairs this phone with that computer.
func (s *Server) handleComputerForPhone(w http.ResponseWriter, r *http.Request) {
	dev := deviceFrom(r)
	if dev == nil || dev.Kind != pairing.KindPhone || !dev.Computers || dev.Role != pairing.RoleController {
		s.failCode(w, http.StatusForbidden, errors.New("this phone was not let into your other computers: tick it on this computer, in Settings → Devices → Use on your phone"))
		return
	}
	id := r.PathValue("id")
	mine := false
	for _, m := range s.mineHere() {
		mine = mine || m.ID == id
	}
	if !mine {
		s.failCode(w, http.StatusNotFound, errors.New("no such computer among yours"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), phoneCodeWait)
	defer cancel()
	var out struct {
		Link string `json:"link"`
	}
	if code, why := s.farCall(ctx, id, http.MethodPost, "/v1/computers/phone", map[string]string{"phone": dev.ID}, &out); why != "" {
		s.failCode(w, code, errors.New(why))
		return
	}
	s.d.Log.Info("a phone was let into another of the user's computers", "component", "api", "device", dev.ID, "device_name", dev.Name, "machine", id)
	writeJSON(w, http.StatusOK, map[string]string{"link": out.Link})
}

// readPhoneRef is the {"phone"} body both calls between computers carry.
func (s *Server) readPhoneRef(w http.ResponseWriter, r *http.Request) (*pairing.Device, string, bool) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(mineRefusal))
		return nil, "", false
	}
	var req struct {
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.Phone == "" || len(req.Phone) > 64 {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"phone": "<the phone's id there>"}`))
		return nil, "", false
	}
	return dev, req.Phone, true
}

// handlePhoneIntroduced is POST /v1/computers/phone {"phone"}, asked by
// another of the user's computers: a link for a phone it let in.
func (s *Server) handlePhoneIntroduced(w http.ResponseWriter, r *http.Request) {
	dev, ref, ok := s.readPhoneRef(w, r)
	if !ok {
		return
	}
	ps, _ := s.lanState()
	if ps == nil || s.d.Remote == nil || !s.d.Remote.RemoteState("").Enabled {
		s.failCode(w, http.StatusConflict, errors.New("access from anywhere is off on that computer"))
		return
	}
	if live, _ := ps.CodeActive(); live {
		s.failCode(w, http.StatusConflict, errors.New("that computer is showing a code for another device right now: try again in five minutes"))
		return
	}
	code, err := ps.NewPhoneCodeBy(dev.ID, ref)
	if err != nil {
		s.fail(w, err)
		return
	}
	link := s.d.Remote.RemoteState(code).Link
	if link == "" {
		ps.ClearCode()
		s.failCode(w, http.StatusConflict, errors.New("that computer has no link to give"))
		return
	}
	s.d.Log.Info("a linked computer let a phone in", "component", "api", "device", dev.ID, "device_name", dev.Name, "phone", ref)
	writeJSON(w, http.StatusOK, map[string]string{"link": link})
}

// handlePhoneDropped is POST /v1/computers/phone/remove {"phone"}: the
// computer that let that phone in takes it back.
func (s *Server) handlePhoneDropped(w http.ResponseWriter, r *http.Request) {
	dev, ref, ok := s.readPhoneRef(w, r)
	if !ok {
		return
	}
	n := 0
	if ps, _ := s.lanState(); ps != nil {
		if n = ps.RevokeRef(dev.ID, ref); n > 0 {
			s.saveDevices()
			s.closeRemovedSockets(ps)
			s.devicesChanged()
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"revoked": n})
}

// dropPhoneElsewhere asks each of the user's computers to drop phone id, and
// answers the names of those that did not: it stays there until removed on
// them.
func (s *Server) dropPhoneElsewhere(ctx context.Context, id string) []string {
	mine := s.mineHere()
	why := make([]string, len(mine))
	done := make(chan struct{})
	for i, m := range mine {
		go func() {
			defer func() { done <- struct{}{} }()
			ctx, cancel := context.WithTimeout(ctx, phoneCodeWait)
			defer cancel()
			_, why[i] = s.farCall(ctx, m.ID, http.MethodPost, "/v1/computers/phone/remove", map[string]string{"phone": id}, nil)
		}()
	}
	missed := []string{}
	for range mine {
		<-done
	}
	for i, m := range mine {
		if why[i] != "" {
			missed = append(missed, m.Name)
		}
	}
	return missed
}

// phoneReaches reports whether device id is a phone let into the others.
func phoneReaches(ps *pairing.Store, id string) bool {
	for _, d := range ps.Devices() {
		if d.ID == id {
			return d.Computers
		}
	}
	return false
}

// handlePhoneComputers is PUT /v1/pair/devices/{id}/computers {"on"}: the
// user's tick, at this computer.
func (s *Server) handlePhoneComputers(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	var req struct {
		On *bool `json:"on"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.On == nil {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"on": true|false}`))
		return
	}
	id := r.PathValue("id")
	ps, _ := s.lanState()
	if ps == nil {
		s.failCode(w, http.StatusConflict, errors.New("this daemon is not listening on the network"))
		return
	}
	had := phoneReaches(ps, id)
	if !ps.SetComputers(id, *req.On) {
		s.failCode(w, http.StatusConflict, errors.New("only a phone that can control sessions here can reach your other computers"))
		return
	}
	s.saveDevices()
	missed := []string{}
	if had && !*req.On {
		missed = s.dropPhoneElsewhere(r.Context(), id)
	}
	s.devicesChanged()
	s.d.Log.Info("a phone's reach over the user's computers changed", "component", "api", "device", id, "on", *req.On, "missed", len(missed))
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "on": *req.On, "missed": missed})
}
