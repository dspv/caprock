package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/dspv/caprock/internal/pairing"
)

// *Pair your phone with this computer too* (OQ-33, .ai/26-server.md P3):
// the owner's laptop asks a linked computer — a ready server, or any
// computer it reaches — for an ordinary phone pairing code, and draws its QR
// on the laptop. The phone then pairs with that computer directly, through
// its relay, and lands in that computer's device list.
//
// These routes answer a computer the owner allowed here and nothing else:
// the request has to come over the end-to-end link (the gate held its token
// to the key its channel proved), from a device of kind machine with the
// controller role, not waiting for Allow. Not this machine's own clients —
// they have Settings → Devices → Use on your phone (POST /v1/pair/code) — and not a phone, whatever
// its role: a phone must not be able to invite a second phone.
//
// The code is a phone's code, always: a viewer, or a controller when the
// owner left *It can control sessions* ticked, never a computer's code and
// never a role above a phone's (pairing.ValidRole).

// phoneCodeRefusal is what anything but an allowed computer is told.
const phoneCodeRefusal = "a phone code for this computer is asked from the owner's other computer, through its link; on this computer use Settings → Devices → Use on your phone"

// fromAllowedComputer is the device that made r when it is a computer the
// owner allowed here with the controller role, else nil.
func fromAllowedComputer(r *http.Request) *pairing.Device {
	dev := deviceFrom(r)
	if dev == nil || dev.Kind != pairing.KindMachine || dev.Pending || dev.Role != pairing.RoleController {
		return nil
	}
	return dev
}

// phonesHere is GET /v1/pair/phones' answer: the phones paired with this
// computer, and the phone code still live, if one is.
type phonesHere struct {
	Devices      []pairing.Public `json:"devices"`
	Code         string           `json:"code,omitempty"`
	CodeRole     string           `json:"code_role,omitempty"`
	ExpiresInSec int              `json:"expires_in_sec,omitempty"`
	// Remote is this computer's access from anywhere, its link carrying the
	// live code: what the laptop's QR opens.
	Remote *RemoteState `json:"remote,omitempty"`
}

// livePhoneCode is the outstanding code when it pairs a phone, and how long
// it has left; "" when there is none, or the live one is a computer's or a
// person's.
func livePhoneCode(ps *pairing.Store) (code, role string, left time.Duration) {
	live, left := ps.CodeActive()
	if !live || ps.CodeKind() != pairing.KindPhone {
		return "", "", 0
	}
	return ps.Code(), ps.CodeRole(), left
}

// handlePhonesHere is GET /v1/pair/phones, asked by a linked computer: this
// computer's phones (no computer, no person), and the live phone code.
func (s *Server) handlePhonesHere(w http.ResponseWriter, r *http.Request) {
	if fromAllowedComputer(r) == nil {
		s.failCode(w, http.StatusForbidden, errors.New(phoneCodeRefusal))
		return
	}
	ps, _ := s.lanState()
	if ps == nil {
		s.failCode(w, http.StatusConflict, errors.New("this computer is not reachable by a phone now"))
		return
	}
	out := phonesHere{Devices: []pairing.Public{}}
	for _, d := range ps.Devices() {
		if d.Kind == pairing.KindPhone {
			out.Devices = append(out.Devices, d)
		}
	}
	code, role, left := livePhoneCode(ps)
	if code != "" {
		out.Code, out.CodeRole, out.ExpiresInSec = code, role, int(left/time.Second)
	}
	if s.d.Remote != nil {
		rs := s.d.Remote.RemoteState(code)
		out.Remote = &rs
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePhoneCodeForComputer is POST /v1/pair/phones/code {"role":
// "viewer"|"controller"}, asked by a linked computer: a new phone code here.
// It never turns anything on: access from anywhere is already on, or the
// asking computer could not have reached this one; without it, 409. It never
// replaces a live code for a computer or a person, which someone at this
// computer, or a `caprock join`, is using right now.
func (s *Server) handlePhoneCodeForComputer(w http.ResponseWriter, r *http.Request) {
	dev := fromAllowedComputer(r)
	if dev == nil {
		s.failCode(w, http.StatusForbidden, errors.New(phoneCodeRefusal))
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	const shape = `send {"role": "viewer"|"controller"}, or no body`
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			s.failCode(w, http.StatusBadRequest, errors.New(shape))
			return
		}
	}
	if req.Role == "" {
		req.Role = pairing.RoleViewer
	}
	if !pairing.ValidRole(req.Role) {
		s.failCode(w, http.StatusBadRequest, errors.New(shape))
		return
	}
	ps, _ := s.lanState()
	if ps == nil {
		s.failCode(w, http.StatusConflict, errors.New("this computer is not reachable by a phone now"))
		return
	}
	if s.d.Remote == nil || !s.d.Remote.RemoteState("").Enabled {
		s.failCode(w, http.StatusConflict, errors.New("access from anywhere is off on this computer, so a phone could not reach it: turn it on there"))
		return
	}
	if live, _ := ps.CodeActive(); live && livePhoneCodeOnly(ps) == "" {
		s.failCode(w, http.StatusConflict, errors.New("this computer is showing a link for another computer right now: try again in five minutes"))
		return
	}
	code, err := ps.NewCodeFor(req.Role, pairing.KindPhone)
	if err != nil {
		s.fail(w, err)
		return
	}
	if s.d.Log != nil {
		s.d.Log.Info("a linked computer asked for a phone code here", "component", "api", "device", dev.ID, "device_name", dev.Name, "role", req.Role)
	}
	rs := s.d.Remote.RemoteState(code)
	writeJSON(w, http.StatusOK, map[string]any{
		"code":           code,
		"role":           req.Role,
		"expires_in_sec": int(pairing.CodeTTL / time.Second),
		"remote":         rs,
	})
}

// livePhoneCodeOnly is the live code when it is a phone's, else "".
func livePhoneCodeOnly(ps *pairing.Store) string {
	code, _, _ := livePhoneCode(ps)
	return code
}

// handleClearPhoneCodeForComputer is DELETE /v1/pair/phones/code, the
// laptop's Cancel: withdraws the live code when it is a phone's, and leaves a
// computer's or a person's alone. 200 either way.
func (s *Server) handleClearPhoneCodeForComputer(w http.ResponseWriter, r *http.Request) {
	if fromAllowedComputer(r) == nil {
		s.failCode(w, http.StatusForbidden, errors.New(phoneCodeRefusal))
		return
	}
	cleared := false
	if ps, _ := s.lanState(); ps != nil && livePhoneCodeOnly(ps) != "" {
		ps.ClearCode()
		cleared = true
	}
	writeJSON(w, http.StatusOK, map[string]bool{"cleared": cleared})
}
