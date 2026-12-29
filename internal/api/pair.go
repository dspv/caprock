package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"net"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/lan"
	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/remote"
)

// The pairing endpoints.
//
// Two audiences, and the split between them is the point:
//
//   - the **owner**, at the machine, on loopback: issues a code, sees which
//     devices are paired, revokes one or all of them;
//   - the **device**, on the network, holding nothing: exchanges a code for a
//     token, once.
//
// Everything an owner does is loopback-only, enforced here rather than left to
// the gate. A paired tablet is a device the owner let in to read figures; it is
// not a second control room, and it must not be able to pair a third device or
// revoke the laptop that admitted it.

type pairRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type pairResponse struct {
	Token string `json:"token"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

type pairState struct {
	// Enabled is whether this daemon is listening on the network at all.
	Enabled bool `json:"enabled"`
	// URL is what to type into the other device, empty when disabled.
	URL string `json:"url,omitempty"`
	// Code is the outstanding pairing code, shown only to the owner.
	Code string `json:"code,omitempty"`
	// CodeRole is the role a device pairing with Code gets: "controller"
	// when the owner left *This phone can type and start agents* ticked,
	// else "viewer". Empty without a live code.
	CodeRole string `json:"code_role,omitempty"`
	// CodeKind is "machine" when the live code pairs a computer (ADR-067),
	// absent for a phone's code and without one.
	CodeKind string `json:"code_kind,omitempty"`
	// Tunnelled says the address reaches other networks (Tailscale) rather
	// than only this one. The distinction is the whole difference between
	// "works from the sofa" and "works from anywhere", and a screen that does
	// not draw it sends someone to try their tablet on mobile data and
	// conclude the feature is broken.
	Tunnelled bool `json:"tunnelled,omitempty"`
	// Addresses are every address network access answers on, url first:
	// the LAN one, the Tailscale one and its MagicDNS name (WP-15). The
	// pairing panel draws a QR for the one the owner picks; a code works on
	// any of them. Empty when off.
	Addresses []pairAddress `json:"addresses,omitempty"`
	// Tailscale says this machine has a Tailscale address right now, whether
	// or not phone access is on or listening on it. Off, Addresses is empty,
	// and the panel still has to say "works anywhere" or "this Wi-Fi only"
	// before the owner turns anything on; it polls this every few seconds
	// while open, so installing Tailscale flips it without a restart.
	Tailscale bool `json:"tailscale,omitempty"`
	// KeepOn is *Keep on after Caprock restarts* (ADR-060).
	KeepOn bool `json:"keep_on,omitempty"`
	// Remote is access from anywhere through a relay (ADR-058); absent in a
	// build without it. A code works over it and over the network alike.
	Remote *RemoteState `json:"remote,omitempty"`
	// Telegram says a Telegram bot and chat are set up, so the panel can
	// offer "Send the link to my phone" (POST /v1/pair/send-link).
	Telegram bool `json:"telegram,omitempty"`
	// ExpiresInSec counts the code down. Zero when there is none.
	ExpiresInSec int              `json:"expires_in_sec,omitempty"`
	Devices      []pairing.Public `json:"devices"`
}

// pairAddress is one address a phone can open: kind "lan" (the same Wi-Fi
// only), "tailscale" (a 100.x address: anywhere the phone has Tailscale) or
// "magicdns" (the Tailscale address by its MagicDNS name).
type pairAddress struct {
	URL  string `json:"url"`
	Kind string `json:"kind"`
}

// pairAddresses lists url and the alternates as the panel offers them.
func pairAddresses(url string, alts []string) []pairAddress {
	var out []pairAddress
	for _, u := range append([]string{url}, alts...) {
		host := hostOf(u)
		if host == "" {
			continue
		}
		kind := "magicdns"
		if ip := net.ParseIP(host); ip != nil {
			kind = "lan"
			if lan.Tunnelled(ip) {
				kind = "tailscale"
			}
		}
		out = append(out, pairAddress{URL: u, Kind: kind})
	}
	return out
}

// tailscaleUp is lan.TailscaleUp, replaceable in tests.
var tailscaleUp = lan.TailscaleUp

// handlePairState reports what the owner needs to see: whether the network
// listener is up, at what address, any code still live, and every paired
// device.
func (s *Server) handlePairState(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	ps, lanURL := s.lanState()
	// Enabled is the network listener. The guest list can be live without it
	// — access from anywhere uses the same devices — so it is not "ps != nil".
	st := pairState{Enabled: ps != nil && lanURL != "", URL: lanURL, Devices: []pairing.Public{}, Tailscale: tailscaleUp()}
	if s.d.LAN != nil {
		st.KeepOn = s.d.LAN.LANKeepOn()
	}
	if s.d.PhoneLink != nil {
		st.Telegram = s.d.PhoneLink.PhoneLinkReady()
	}
	if host := hostOf(lanURL); host != "" {
		st.Tunnelled = lan.Tunnelled(net.ParseIP(host))
		st.Addresses = pairAddresses(lanURL, s.lanAlternates())
	}
	if ps != nil {
		if live, left := ps.CodeActive(); live {
			st.Code = ps.Code()
			st.CodeRole = ps.CodeRole()
			st.CodeKind = ps.CodeKind()
			st.ExpiresInSec = int(left / time.Second)
		}
		st.Devices = ps.Devices()
		if s.d.Remote != nil {
			rs := s.d.Remote.RemoteState(st.Code)
			st.Remote = &rs
		}
	} else {
		// Off, but the guest list is kept on disk. "Off · 1 phone paired" is
		// the honest answer; "Off" alone hid a phone that will be let back in
		// the moment network access is turned on.
		st.Devices = s.devicesOnDisk()
		if s.d.Remote != nil {
			rs := s.d.Remote.RemoteState("")
			st.Remote = &rs
		}
	}
	writeJSON(w, http.StatusOK, st)
}

// handlePairNewCode issues a code for the owner to read out or scan.
//
// The body may name the role the device pairing with it gets —
// {"role": "controller"} when the owner left *This phone can type and start
// agents* ticked (ADR-034, amended 2026-10-14). Loopback-only like the rest
// of the owner's side, so the role is still decided on the machine. No body,
// or no role, pairs a viewer, as every code did before.
func (s *Server) handlePairNewCode(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	var req struct {
		Role string `json:"role"`
		Kind string `json:"kind"`
	}
	const shape = `send {"role": "viewer"|"controller"} or {"kind": "machine"}, or no body`
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			s.failCode(w, http.StatusBadRequest, errors.New(shape))
			return
		}
	}
	if req.Role == "" {
		req.Role = pairing.RoleViewer
	}
	if !pairing.ValidRole(req.Role) || (req.Kind != pairing.KindPhone && req.Kind != pairing.KindMachine) {
		s.failCode(w, http.StatusBadRequest, errors.New(shape))
		return
	}
	if req.Kind == pairing.KindMachine {
		// A computer pairs as a controller, and only after the owner allows
		// it by name (ADR-067).
		req.Role = pairing.RoleController
		// Let another computer in turns access from anywhere on if it is
		// off: pressing it, at the machine, is that decision (ADR-058,
		// amended 2026-10-14). A computer reaches this one only through a
		// relay, and the relay is this machine's own choice.
		if s.d.Remote == nil {
			s.failCode(w, http.StatusNotImplemented, errors.New("this build cannot be reached through a relay"))
			return
		}
		if !s.d.Remote.RemoteState("").Enabled {
			if err := s.d.Remote.SetRemote(true, "", ""); err != nil {
				s.failCode(w, http.StatusConflict, err)
				return
			}
		}
	}
	ps, lanURL := s.lanState()
	if ps == nil {
		s.failCode(w, http.StatusConflict, errors.New("network access is off — turn it on from Settings"))
		return
	}
	code, err := ps.NewCodeFor(req.Role, req.Kind)
	if err != nil {
		s.fail(w, err)
		return
	}
	resp := map[string]any{
		"code":           code,
		"role":           req.Role,
		"expires_in_sec": int(pairing.CodeTTL / time.Second),
		"url":            lanURL,
	}
	if req.Kind == pairing.KindMachine {
		resp["kind"] = pairing.KindMachine
	}
	if s.d.Remote != nil {
		resp["remote"] = s.d.Remote.RemoteState(code)
	}
	writeJSON(w, http.StatusOK, resp)
}

// handlePairClearCode withdraws the outstanding code. The screen's Cancel
// calls it: a code hidden from the owner but still valid on the daemon would be
// an invitation nobody can see. Answers 200 when there was nothing to withdraw
// or network access is off — either way, no code works afterwards.
func (s *Server) handlePairClearCode(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	if ps, _ := s.lanState(); ps != nil {
		ps.ClearCode()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"cleared": true})
}

// handlePairRedeem is the one thing a device may do before it is trusted:
// exchange a code for a token.
func (s *Server) handlePairRedeem(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.lanState()
	if ps == nil {
		s.failCode(w, http.StatusConflict, errors.New("this daemon is not listening on the network"))
		return
	}
	var req pairRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("send a JSON body with a code"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		// The device list is only useful if a row says which thing it is, and
		// a person pairing a tablet will not name it unprompted.
		name = "a device"
	}
	if fromThisMachine(r, s.lanHosts()...) {
		// A browser on this machine opened the network address rather than
		// loopback, and paired like a phone. Said in the name, first so a long
		// name cannot cut it off, or the list shows a "Mac" nobody remembers
		// pairing.
		name = "This computer · " + name
	}
	// The key the request's channel proved (remote.KindProve): a join's
	// code is redeemed by the one computer it names alone (ADR-108).
	dev, err := ps.RedeemFrom(strings.TrimSpace(req.Code), name, remote.PeerKey(r))
	if err != nil {
		// Same answer for wrong, expired, exhausted and never-issued. Each
		// distinction tells someone guessing how close they are.
		s.failCode(w, http.StatusUnauthorized, errors.New("that code does not work — ask for a new one on the machine Caprock runs on"))
		return
	}
	// The route it paired by is the first thing known about how it reaches
	// the machine; its next request would say the same.
	_, _, _ = ps.CheckVia(dev.Token, transportOf(r))
	s.saveDevices()
	if dev.Kind == pairing.KindMachine && !dev.Pending {
		// A join's code (ADR-108): allowed here before it asked, by
		// `caprock join` run on this machine.
		s.d.Log.Info("a computer joined with a key and is allowed", "component", "api", "device", dev.ID, "device_name", dev.Name)
	} else if dev.Kind == pairing.KindMachine {
		// The owner is asked by name: the dashboard's card, the prompt of
		// `caprock pair --computer`, or `caprock machines pending`.
		s.d.Log.Info("a computer redeemed a code and waits to be allowed", "component", "api", "device", dev.ID, "device_name", dev.Name)
	}
	s.devicesChanged()
	writeJSON(w, http.StatusOK, pairResponse{Token: dev.Token, ID: dev.ID, Name: dev.Name})
}

// handlePairRevoke removes one device, or all of them.
func (s *Server) handlePairRevoke(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	ps, _ := s.lanState()
	id := r.PathValue("id")
	if ps == nil && s.d.DataDir != "" {
		// Off, with a guest list on disk: removing a phone must not require
		// first opening the door to it.
		s.revokeOnDisk(w, id)
		return
	}
	if ps == nil {
		s.failCode(w, http.StatusConflict, errors.New("this daemon is not listening on the network"))
		return
	}
	if id == "all" {
		var reached []string
		for _, d := range ps.Devices() {
			if d.Computers {
				reached = append(reached, d.ID)
			}
		}
		n := ps.RevokeAll()
		s.saveDevices()
		s.closeDeviceSockets("")
		s.devicesChanged()
		for _, id := range reached {
			s.dropPhoneElsewhere(r.Context(), id)
		}
		writeJSON(w, http.StatusOK, map[string]int{"revoked": n})
		return
	}
	reached := phoneReaches(ps, id)
	if !ps.Revoke(id) {
		s.failCode(w, http.StatusNotFound, errors.New("no such device"))
		return
	}
	s.saveDevices()
	// Its token stops at the next request; a socket it holds open stops now.
	s.closeRemovedSockets(ps)
	s.devicesChanged()
	out := map[string]any{"revoked": 1}
	if reached {
		// It was let into the user's other computers through this one.
		out["missed"] = s.dropPhoneElsewhere(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, out)
}

// devicesOnDisk is the saved guest list without tokens, for a daemon that is
// not listening. Empty, never nil, when there is none or it cannot be read.
func (s *Server) devicesOnDisk() []pairing.Public {
	out := []pairing.Public{}
	if s.d.DataDir == "" {
		return out
	}
	saved, err := config.ReadDevices(s.d.DataDir)
	if err != nil {
		return out
	}
	tmp := pairing.New()
	tmp.Load(saved)
	return append(out, tmp.Devices()...)
}

// revokeOnDisk removes one device, or all, from the saved guest list while
// network access is off.
func (s *Server) revokeOnDisk(w http.ResponseWriter, id string) {
	saved, err := config.ReadDevices(s.d.DataDir)
	if err != nil {
		s.fail(w, err)
		return
	}
	tmp := pairing.New()
	tmp.Load(saved)
	n := 0
	if id == "all" {
		n = tmp.RevokeAll()
	} else if tmp.Revoke(id) {
		n = 1
	}
	if n == 0 && id != "all" {
		s.failCode(w, http.StatusNotFound, errors.New("no such device"))
		return
	}
	if err := config.WriteDevices(s.d.DataDir, tmp.Snapshot()); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"revoked": n})
}

// saveDevices writes the guest list to disk.
//
// Best-effort on purpose: the device is already paired or already revoked in
// memory, and failing the request afterwards would tell the user the opposite
// of what happened. A failure costs a re-pair after the next restart, and is
// logged rather than shown.
func (s *Server) saveDevices() {
	ps, _ := s.lanState()
	if ps == nil || s.d.DataDir == "" {
		return
	}
	if err := config.WriteDevices(s.d.DataDir, ps.Snapshot()); err != nil {
		s.d.Log.Warn("could not save the paired devices", "component", "api", "err", err)
	}
}

// handleSetLAN turns network access on or off from the dashboard.
//
// Loopback-only, like everything else an owner does here: switching this on is
// the decision that lets other devices in, and a device that was let in must
// not be able to make it.
//
// It exists because the alternative was "restart the daemon with --lan", which
// requires a terminal on the machine — and the person who wants this is
// usually holding the tablet, not sitting at the machine. `caprock up --lan`
// still does the same thing at startup.
func (s *Server) handleSetLAN(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("network access is switched on from the machine Caprock runs on"))
		return
	}
	if s.d.LAN == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this build cannot change network access while running — start it with `caprock up --lan`"))
		return
	}
	var req struct {
		On bool `json:"on"`
		// Keep, when present, stores *Keep on after Caprock restarts*
		// (ADR-060). Only with on: true — turning access off always clears it,
		// because "off" that comes back on at the next start is not off.
		Keep *bool `json:"keep,omitempty"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
	}
	if !req.On {
		if err := s.d.LAN.DisableLAN(); err != nil {
			s.fail(w, err)
			return
		}
		if err := s.d.LAN.SetLANKeepOn(false); err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "keep_on": false})
		return
	}
	url, err := s.d.LAN.EnableLAN()
	if err != nil {
		s.failCode(w, http.StatusConflict, err)
		return
	}
	if req.Keep != nil {
		if err := s.d.LAN.SetLANKeepOn(*req.Keep); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "url": url, "keep_on": s.d.LAN.LANKeepOn()})
}

// pairMe is what a dashboard needs to know about the device it runs on.
type pairMe struct {
	// Role is "owner" on the machine itself, else the device's role.
	Role string `json:"role"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	// Via is how this request reached the machine (pairing.ViaLAN,
	// ViaTailscale, ViaRelay); empty on the machine itself.
	Via string `json:"via,omitempty"`
	// Anywhere says access from anywhere (ADR-058) is on. With Via "lan" the
	// phone is on a link that dies off this Wi-Fi while one that does not
	// exists, and its page says how to get it (owner, 2026-10-14).
	Anywhere bool `json:"anywhere,omitempty"`
	// App is the phone's page for access from anywhere (m.caprock.dev unless
	// the owner chose another), sent with Anywhere so a Wi-Fi link's notice
	// can name where the app it should use lives.
	App string `json:"app,omitempty"`
	// Installed echoes what the device reported with ?app= and the machine
	// recorded: whether it runs as the installed app.
	Installed bool `json:"installed,omitempty"`
	// Kind is "machine" for a computer (ADR-067), absent for a phone.
	Kind string `json:"kind,omitempty"`
	// Computer is what this computer is called (its own name, else its host
	// name; 2026-12-17), so a computer linked with it lists the same name.
	Computer string `json:"computer,omitempty"`
	// Pending says the owner has not allowed this computer yet: it reaches
	// nothing but this answer until they do.
	Pending bool `json:"pending,omitempty"`
}

// handlePairMe tells a dashboard which controls to draw (ADR-034). The daemon
// enforces the role either way; this only keeps a viewer's screen free of
// buttons that would answer 403.
func (s *Server) handlePairMe(w http.ResponseWriter, r *http.Request) {
	dev := deviceFrom(r)
	if dev == nil {
		writeJSON(w, http.StatusOK, pairMe{Role: "owner"})
		return
	}
	me := pairMe{Role: dev.Role, ID: dev.ID, Name: dev.Name, Via: transportOf(r), Installed: dev.App, Kind: dev.Kind, Pending: dev.Pending}
	// The phone says whether it runs as the installed app (?app=1) or as a
	// tab Chrome offers to install (?app=0), so the owner's checklist on the
	// machine can tick *App installed*. A label, never an authorisation.
	if v := r.URL.Query().Get("app"); v == "1" || v == "0" {
		me.Installed = v == "1"
		if ps, _ := s.lanState(); ps != nil && ps.SetApp(deviceTokenOf(r), me.Installed) {
			s.saveDevices()
		}
	}
	if s.d.Remote != nil {
		st := s.d.Remote.RemoteState("")
		if st.Enabled {
			me.Anywhere, me.App = true, st.App
		}
		me.Computer = st.Name
	}
	writeJSON(w, http.StatusOK, me)
}

// handlePairSetRole makes one paired device a controller, or a viewer again
// (ADR-034). Loopback-only, like every other decision about who may do what:
// a controller must not be able to promote another device, or itself.
//
// Taking control away takes effect on the device's next request and on its
// next keystroke into a terminal already open (serveTerm asks again per frame).
func (s *Server) handlePairSetRole(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || !pairing.ValidRole(req.Role) {
		s.failCode(w, http.StatusBadRequest, errors.New(`send {"role": "viewer"|"controller"}`))
		return
	}
	id := r.PathValue("id")
	ps, _ := s.lanState()
	if ps == nil {
		if s.d.DataDir == "" {
			s.failCode(w, http.StatusConflict, errors.New("this daemon is not listening on the network"))
			return
		}
		// Off, with a guest list on disk: the role is set there, and holds
		// when network access is turned on again.
		s.setRoleOnDisk(w, id, req.Role)
		return
	}
	reached := phoneReaches(ps, id)
	if !ps.SetRole(id, req.Role) {
		s.failCode(w, http.StatusNotFound, errors.New("no such device"))
		return
	}
	s.saveDevices()
	// A socket opened under the old role closes, and reopens under the new
	// one: the live stream a demoted device held is no exception.
	s.closeDeviceSockets(id)
	s.devicesChanged()
	s.d.Log.Info("paired device role changed", "component", "api", "device", id, "role", req.Role)
	out := map[string]any{"id": id, "role": req.Role}
	if reached && req.Role != pairing.RoleController {
		out["missed"] = s.dropPhoneElsewhere(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, out)
}

// setRoleOnDisk is handlePairSetRole for a daemon that is not listening.
func (s *Server) setRoleOnDisk(w http.ResponseWriter, id, role string) {
	saved, err := config.ReadDevices(s.d.DataDir)
	if err != nil {
		s.fail(w, err)
		return
	}
	tmp := pairing.New()
	tmp.Load(saved)
	if !tmp.SetRole(id, role) {
		s.failCode(w, http.StatusNotFound, errors.New("no such device"))
		return
	}
	if err := config.WriteDevices(s.d.DataDir, tmp.Snapshot()); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "role": role})
}

// fromThisMachine reports whether r came from the machine's own network
// address — the one the LAN listener is bound to.
func fromThisMachine(r *http.Request, lanHosts ...string) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	for _, lanHost := range lanHosts {
		if lanHost != "" && host == lanHost {
			return true
		}
	}
	return false
}

// handlePairAllow lets a computer that redeemed a code in (ADR-067): the
// owner's Allow, by name, on this machine — the dashboard's card, the prompt
// of `caprock pair --computer`, or `caprock machines allow <name>` over SSH.
// Loopback-only like every decision about who gets in. Deny is Remove
// (DELETE /v1/pair/devices/{id}).
func (s *Server) handlePairAllow(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("pairing is managed from the machine Caprock runs on"))
		return
	}
	id := r.PathValue("id")
	ps, _ := s.lanState()
	if ps == nil {
		if s.d.DataDir == "" {
			s.failCode(w, http.StatusConflict, errors.New("this daemon is not listening on the network"))
			return
		}
		saved, err := config.ReadDevices(s.d.DataDir)
		if err != nil {
			s.fail(w, err)
			return
		}
		tmp := pairing.New()
		tmp.Load(saved)
		if !tmp.Allow(id) {
			s.failCode(w, http.StatusNotFound, errors.New("no computer is waiting with that id"))
			return
		}
		if err := config.WriteDevices(s.d.DataDir, tmp.Snapshot()); err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "role": pairing.RoleController})
		return
	}
	if !ps.Allow(id) {
		s.failCode(w, http.StatusNotFound, errors.New("no computer is waiting with that id"))
		return
	}
	s.saveDevices()
	s.devicesChanged()
	s.d.Log.Info("a computer was allowed to control this one", "component", "api", "device", id)
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "role": pairing.RoleController})
}

// handlePairForgetMe is a paired device withdrawing itself (ADR-067): what a
// computer's Forget asks of the machine it forgets, best effort. Its token
// stops working and its sockets close. The machine itself is no device.
func (s *Server) handlePairForgetMe(w http.ResponseWriter, r *http.Request) {
	dev := deviceFrom(r)
	if dev == nil {
		s.failCode(w, http.StatusBadRequest, errors.New("this is the machine itself, not a paired device"))
		return
	}
	ps, _ := s.lanState()
	if ps == nil || !ps.Revoke(dev.ID) {
		s.failCode(w, http.StatusNotFound, errors.New("no such device"))
		return
	}
	s.saveDevices()
	s.closeRemovedSockets(ps)
	s.devicesChanged()
	if dev.Kind == pairing.KindPerson && dev.Key != "" && s.d.Talks != nil {
		// The other person's Remove (ADR-110): this side forgets them too,
		// and their Talks end as ended by them.
		s.d.Talks.PersonLeft(r.Context(), dev.Key)
	}
	if dev.Computers {
		s.dropPhoneElsewhere(r.Context(), dev.ID)
	}
	s.d.Log.Info("a paired device removed itself", "component", "api", "device", dev.ID, "device_name", dev.Name)
	writeJSON(w, http.StatusOK, map[string]int{"revoked": 1})
}

// devicesChanged tells every open dashboard that the guest list changed, so
// the machine's own screen re-reads GET /v1/pair/state (loopback-only) and
// asks about a computer that waits. The frame carries nothing: a paired
// phone on the live stream learns no name from it.
func (s *Server) devicesChanged() {
	if s.d.Bus != nil {
		s.d.Bus.Publish(bus.Frame{Type: bus.FrameDevices, Data: struct{}{}})
	}
}
