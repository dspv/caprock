package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/pairing"
)

// linkRemote is access from anywhere, on, whose link carries the live code
// as the real one's does.
type linkRemote struct{}

func (linkRemote) RemoteState(code string) RemoteState {
	st := RemoteState{Enabled: true, Status: "online", App: "https://m.caprock.dev", HostID: "server-host"}
	st.Link = "https://m.caprock.dev/#/r/server-host"
	if code != "" {
		st.Link += "?code=" + code
	}
	return st
}
func (linkRemote) SetRemote(bool, string, string) error { return nil }

// The laptop asks a linked server for a phone code through the link: the
// code is a phone's, with the role asked for and never a computer's, the QR
// link carries it, a phone redeeming it lands in the server's list as a
// phone, and the laptop reads that list.
func TestALinkedComputerGetsAPhoneCode(t *testing.T) {
	srv, ps, _, _ := pairedPhones(t, Deps{Remote: linkRemote{}})
	laptop := pairedComputer(t, ps, "MacBook", true)

	w := serve(srv, fromDevice("POST", "/v1/pair/phones/code", `{"role":"controller"}`, laptop.Token))
	if w.Code != http.StatusOK {
		t.Fatalf("code: %d %s", w.Code, w.Body)
	}
	var got struct {
		Code   string      `json:"code"`
		Role   string      `json:"role"`
		Kind   string      `json:"kind"`
		Remote RemoteState `json:"remote"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Code) != 6 || got.Role != pairing.RoleController || got.Kind != "" {
		t.Fatalf("answered %s", w.Body)
	}
	if !strings.Contains(got.Remote.Link, got.Code) {
		t.Fatalf("the QR link does not carry the code: %+v", got.Remote)
	}
	if ps.CodeKind() != pairing.KindPhone || ps.CodeRole() != pairing.RoleController {
		t.Fatalf("the live code pairs kind %q role %q", ps.CodeKind(), ps.CodeRole())
	}

	// The laptop's poll sees the same code while it is live.
	w = serve(srv, fromDevice("GET", "/v1/pair/phones", "", laptop.Token))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"code":"`+got.Code+`"`) {
		t.Fatalf("phones: %d %s", w.Code, w.Body)
	}

	phone, err := ps.Redeem(got.Code, "iPhone")
	if err != nil {
		t.Fatal(err)
	}
	if phone.Kind != pairing.KindPhone || phone.Role != pairing.RoleController || phone.Pending {
		t.Fatalf("the phone paired as %+v", phone)
	}

	// Its list is the phones only: not the laptop, which is a computer.
	w = serve(srv, fromDevice("GET", "/v1/pair/phones", "", laptop.Token))
	var list phonesHere
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != http.StatusOK {
		t.Fatalf("phones: %d %s", w.Code, w.Body)
	}
	if list.Code != "" {
		t.Fatalf("a used code is still shown: %s", w.Body)
	}
	names := map[string]bool{}
	for _, d := range list.Devices {
		if d.Kind != pairing.KindPhone {
			t.Fatalf("a %q device is listed with the phones", d.Kind)
		}
		names[d.Name] = true
	}
	if !names["iPhone"] || names["MacBook"] || len(list.Devices) != 3 {
		t.Fatalf("listed %+v", list.Devices)
	}

	// No body is a viewer's code; a computer's kind, or a role above a
	// phone's, is refused.
	w = serve(srv, fromDevice("POST", "/v1/pair/phones/code", "", laptop.Token))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"role":"viewer"`) || ps.CodeKind() != pairing.KindPhone {
		t.Fatalf("no body: %d %s", w.Code, w.Body)
	}
	for _, body := range []string{`{"role":"talk"}`, `{"role":"owner"}`, `{"role":"machine"}`} {
		if w := serve(srv, fromDevice("POST", "/v1/pair/phones/code", body, laptop.Token)); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	w = serve(srv, fromDevice("POST", "/v1/pair/phones/code", `{"role":"viewer","kind":"machine"}`, laptop.Token))
	if w.Code != http.StatusOK || ps.CodeKind() != pairing.KindPhone {
		t.Fatalf("a kind in the body made kind %q: %d %s", ps.CodeKind(), w.Code, w.Body)
	}

	// Cancel withdraws it.
	if w := serve(srv, fromDevice("DELETE", "/v1/pair/phones/code", "", laptop.Token)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"cleared":true`) {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
	if live, _ := ps.CodeActive(); live {
		t.Fatal("the code still works after Cancel")
	}
}

// Nobody but a computer the owner allowed there, as a controller, through
// its link: not the server's own clients, not a phone of either role, not a
// computer still waiting for Allow, not a computer moved down to viewer.
func TestAPhoneCodeIsRefusedWithoutAnAllowedComputer(t *testing.T) {
	srv, ps, viewer, controller := pairedPhones(t, Deps{Remote: linkRemote{}})
	waiting := pairedComputer(t, ps, "Stranger", false)
	demoted := pairedComputer(t, ps, "Old laptop", true)
	if !ps.SetRole(demoted.ID, pairing.RoleViewer) {
		t.Fatal("could not demote the computer")
	}
	for _, route := range [][2]string{{"POST", "/v1/pair/phones/code"}, {"GET", "/v1/pair/phones"}, {"DELETE", "/v1/pair/phones/code"}} {
		for name, r := range map[string]*http.Request{
			"loopback":          local(route[0], route[1], `{"role":"viewer"}`),
			"viewer phone":      fromDevice(route[0], route[1], `{"role":"viewer"}`, viewer.Token),
			"controller phone":  fromDevice(route[0], route[1], `{"role":"viewer"}`, controller.Token),
			"waiting computer":  fromDevice(route[0], route[1], `{"role":"viewer"}`, waiting.Token),
			"computer a viewer": fromDevice(route[0], route[1], `{"role":"viewer"}`, demoted.Token),
			"unknown token":     fromDevice(route[0], route[1], `{"role":"viewer"}`, "nope"),
		} {
			if w := serve(srv, r); w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s from %s: %d %s", route[0], route[1], name, w.Code, w.Body)
			}
		}
	}
	if live, _ := ps.CodeActive(); live {
		t.Fatal("a refused caller left a code live")
	}

	// The handlers refuse on their own, whatever the gate lets through.
	for _, h := range []http.HandlerFunc{srv.handlePhonesHere, srv.handlePhoneCodeForComputer, srv.handleClearPhoneCodeForComputer} {
		w := serve2(h, local("POST", "/v1/pair/phones/code", `{"role":"viewer"}`))
		if w.Code != http.StatusForbidden {
			t.Errorf("a handler served loopback: %d", w.Code)
		}
	}
}

// A computer's code being shown on the server is never replaced by a phone
// code, and Cancel leaves it alone; without access from anywhere there is
// no code, and nothing is turned on.
func TestAPhoneCodeLeavesAComputersCodeAlone(t *testing.T) {
	srv, ps, _, _ := pairedPhones(t, Deps{Remote: linkRemote{}})
	laptop := pairedComputer(t, ps, "MacBook", true)
	machineCode, err := ps.NewCodeFor(pairing.RoleController, pairing.KindMachine)
	if err != nil {
		t.Fatal(err)
	}
	if w := serve(srv, fromDevice("POST", "/v1/pair/phones/code", `{"role":"viewer"}`, laptop.Token)); w.Code != http.StatusConflict {
		t.Fatalf("over a computer's code: %d %s", w.Code, w.Body)
	}
	if w := serve(srv, fromDevice("DELETE", "/v1/pair/phones/code", "", laptop.Token)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"cleared":false`) {
		t.Fatalf("cancel over a computer's code: %d %s", w.Code, w.Body)
	}
	if w := serve(srv, fromDevice("GET", "/v1/pair/phones", "", laptop.Token)); strings.Contains(w.Body.String(), machineCode) {
		t.Fatalf("a computer's code was shown as a phone's: %s", w.Body)
	}
	if ps.Code() != machineCode || ps.CodeKind() != pairing.KindMachine {
		t.Fatal("the computer's code was replaced or withdrawn")
	}

	off := &fakeRemote{on: false}
	srv2, ps2, _, _ := pairedPhones(t, Deps{Remote: off})
	laptop2 := pairedComputer(t, ps2, "MacBook", true)
	if w := serve(srv2, fromDevice("POST", "/v1/pair/phones/code", `{"role":"viewer"}`, laptop2.Token)); w.Code != http.StatusConflict {
		t.Fatalf("with access from anywhere off: %d %s", w.Code, w.Body)
	}
	if off.on {
		t.Fatal("a linked computer turned access from anywhere on")
	}
}

// The laptop reaches it through its own proxy to the computer, as its
// paired device there: the route the dashboard calls.
func TestThePhoneCodeThroughTheLaptopsProxy(t *testing.T) {
	rs, ps, _, _ := pairedPhones(t, Deps{Remote: linkRemote{}})
	laptop := pairedComputer(t, ps, "MacBook", true)
	fm := &fakeMachines{status: "online", far: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.RemoteAddr = testPhone
		r.Header.Set(deviceTokenHeader, laptop.Token)
		rs.ServeHTTP(w, r)
	})}
	s := New(Deps{Machines: fm})
	w := serve(s, local("POST", "/v1/m/mini/v1/pair/phones/code", `{"role":"viewer"}`))
	if w.Code != http.StatusOK || ps.CodeKind() != pairing.KindPhone || ps.CodeRole() != pairing.RoleViewer {
		t.Fatalf("through the proxy: %d %s", w.Code, w.Body)
	}
}

func serve2(h http.HandlerFunc, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h(w, r)
	return w
}
