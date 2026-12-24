package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/remote"
)

// fakeHandovers records what reached the daemon.
type fakeHandovers struct {
	approved []string // device ids that approved, "computer" for the dashboard
	always   []string // the rules those approvals set
	declined []string
	forgot   []string
	removed  []int64
	verified []string // id:session of each verify_assignment that named its caller
}

func (f *fakeHandovers) Ask(_ context.Context, from, to, task, why string) (Handover, error) {
	return Handover{ID: 1, From: from, To: to, Task: task, Status: "pending"}, nil
}
func (f *fakeHandovers) List(context.Context, string) ([]Handover, error) {
	return []Handover{{ID: 1, From: "a", To: "b", Task: "Run the tests.", Status: "pending"}}, nil
}
func (f *fakeHandovers) Get(_ context.Context, id int64) (Handover, error) {
	if id != 1 {
		return Handover{}, ErrNoHandover
	}
	return Handover{ID: 1, Status: "pending"}, nil
}
func (f *fakeHandovers) Approve(_ context.Context, id int64, a HandoverApproval) (Handover, error) {
	by := a.DeviceID
	if a.Computer {
		by = "computer"
	}
	f.approved = append(f.approved, by)
	f.always = append(f.always, a.Always)
	return Handover{ID: id, Status: "approved", ApprovedByOwner: true}, nil
}
func (f *fakeHandovers) Rules(context.Context) ([]HandoverRule, error) {
	return []HandoverRule{{ID: 3, FromRepository: "shop", FromName: "Checkout page", ToRepository: "shop", ToName: "Migrations", CreatedVia: "computer"}}, nil
}
func (f *fakeHandovers) RemoveRule(_ context.Context, id int64) (bool, error) {
	f.removed = append(f.removed, id)
	return id == 3, nil
}
func (f *fakeHandovers) Decline(_ context.Context, id int64, by string) (Handover, error) {
	f.declined = append(f.declined, by)
	return Handover{ID: id, Status: "declined"}, nil
}
func (f *fakeHandovers) Approvers(context.Context) ([]HandoverApprover, error) { return nil, nil }
func (f *fakeHandovers) Verified(_ context.Context, id int64, session string) {
	f.verified = append(f.verified, fmt.Sprintf("%d:%s", id, session))
}
func (f *fakeHandovers) ForgetApprover(_ context.Context, d string) (bool, error) {
	f.forgot = append(f.forgot, d)
	return true, nil
}

const approveBody = `{"public_key":"k","signature":"s","trust_minutes":0}`

// approveFrom is POST /v1/handovers/1/approve as a client shapes it.
func approveFrom(remoteAddr string, hdr map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/handovers/1/approve", strings.NewReader(approveBody))
	r.RemoteAddr = remoteAddr
	r.Host = "127.0.0.1:22776"
	r.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	return r
}

// dashboardHeaders are what the dashboard's fetch() carries on this
// computer: the browser's same-origin marks.
var dashboardHeaders = map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "cors", "Origin": "http://127.0.0.1:22776"}

// An approval comes from a person's screen: the phone itself — over the
// network, or through the relay channel whose mark this process alone can
// make — signed, or the dashboard on this computer with a browser's
// same-origin marks (amended 2026-12-08). Not the runtime token (the CLI, a
// script), not a plain loopback request (the MCP server's shape), not a
// paired phone's token read out of devices.json, not a Via header that
// makes loopback look relayed, not a forged relay mark, not the LAN
// listener from this computer's own address, not a page on another origin.
// Declining stays open to the computer.
func TestHandoverApprovalOnlyFromAPersonsScreen(t *testing.T) {
	f := &fakeHandovers{}
	s, ps, viewer, controller := pairedPhones(t, Deps{Handovers: f, Token: "runtime-token"})
	old := ownAddressesOf
	t.Cleanup(func() {
		ownAddressesOf = old
		ownAddresses.mu.Lock()
		ownAddresses.list = nil
		ownAddresses.mu.Unlock()
	})
	ownAddressesOf = func() []net.IP { return []net.IP{net.ParseIP("192.168.1.10")} }
	ownAddresses.mu.Lock()
	ownAddresses.list = nil
	ownAddresses.mu.Unlock()

	code, err := ps.NewCodeFor(pairing.RoleController, pairing.KindMachine)
	if err != nil {
		t.Fatal(err)
	}
	machine, err := ps.Redeem(code, "MacBook")
	if err != nil {
		t.Fatal(err)
	}
	ps.Allow(machine.ID)

	with := func(extra map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range dashboardHeaders {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	refused := map[string]*http.Request{
		"loopback with the runtime token":             approveFrom("127.0.0.1:50000", map[string]string{"Authorization": "Bearer runtime-token"}),
		"the MCP server's request shape":              approveFrom("127.0.0.1:50000", nil),
		"same-origin marks without an Origin":         approveFrom("127.0.0.1:50000", map[string]string{"Sec-Fetch-Site": "same-origin"}),
		"an Origin without fetch metadata":            approveFrom("127.0.0.1:50000", map[string]string{"Origin": "http://127.0.0.1:22776"}),
		"the dashboard's marks and the runtime token": approveFrom("127.0.0.1:50000", with(map[string]string{"Authorization": "Bearer runtime-token"})),
		"the dashboard's marks, forwarded":            approveFrom("127.0.0.1:50000", with(map[string]string{"X-Forwarded-For": "203.0.113.9"})),
		"a page on another origin":                    approveFrom("127.0.0.1:50000", with(map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"})),
		"the dashboard's marks from the LAN":          approveFrom(testPhone, dashboardHeaders),
		"a stolen phone token on loopback":            approveFrom("127.0.0.1:50000", map[string]string{deviceTokenHeader: controller.Token, "Via": "1.1 caprock-remote"}),
		"a stolen phone token with browser marks":     approveFrom("127.0.0.1:50000", with(map[string]string{deviceTokenHeader: controller.Token})),
		"a forged relay mark":                         approveFrom("127.0.0.1:50000", map[string]string{deviceTokenHeader: controller.Token, "Via": "1.1 caprock-remote", remote.RelayHeader: "forged"}),
		"from this computer's LAN address":            approveFrom("192.168.1.10:50000", map[string]string{deviceTokenHeader: controller.Token}),
		"a viewer phone":                              approveFrom(testPhone, map[string]string{deviceTokenHeader: viewer.Token}),
		"another computer":                            approveFrom(testPhone, map[string]string{deviceTokenHeader: machine.Token}),
		"no token from the network":                   approveFrom(testPhone, nil),
	}
	for name, r := range refused {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(f.approved) != 0 {
		t.Fatalf("an approval reached the daemon from no person's screen: %v", f.approved)
	}

	// Nor does a rule come from anywhere else: the MCP server's shape asking
	// for one is refused before anything is decided.
	mcpRule := approveFrom("127.0.0.1:50000", nil)
	mcpRule.Body = io.NopCloser(strings.NewReader(`{"trust_minutes":0,"always":"repository"}`))
	wr := httptest.NewRecorder()
	s.ServeHTTP(wr, mcpRule)
	if wr.Code != http.StatusForbidden || len(f.always) != 0 || !strings.Contains(wr.Body.String(), "same-origin marks") {
		t.Fatalf("a rule from the MCP server's shape: %d %s, %v", wr.Code, wr.Body, f.always)
	}

	// The dashboard on this computer, with one click, and the rule it sets.
	dash := approveFrom("127.0.0.1:50000", dashboardHeaders)
	dash.Body = io.NopCloser(strings.NewReader(`{"trust_minutes":0,"always":"pair"}`))
	w0 := httptest.NewRecorder()
	s.ServeHTTP(w0, dash)
	if w0.Code != http.StatusOK || len(f.approved) != 1 || f.approved[0] != "computer" || f.always[0] != "pair" {
		t.Fatalf("the dashboard: %d %s, approved %v %v", w0.Code, w0.Body, f.approved, f.always)
	}
	f.approved, f.always = nil, nil

	// The phone itself, over the network and through the relay channel.
	w := httptest.NewRecorder()
	s.ServeHTTP(w, approveFrom(testPhone, map[string]string{deviceTokenHeader: controller.Token}))
	if w.Code != http.StatusOK {
		t.Fatalf("the phone over the network: %d %s", w.Code, w.Body)
	}
	relayed := approveFrom("127.0.0.1:50000", map[string]string{deviceTokenHeader: controller.Token, "Via": "1.1 caprock-remote"})
	remote.SetRelayed(relayed.Header)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, relayed)
	if w.Code != http.StatusOK {
		t.Fatalf("the phone through the relay: %d %s", w.Code, w.Body)
	}
	if len(f.approved) != 2 || f.approved[0] != controller.ID || f.approved[1] != controller.ID {
		t.Errorf("approved by %v", f.approved)
	}

	// Declining needs no proof, from the computer or the phone.
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/v1/handovers/1/decline", strings.NewReader("{}")),
	} {
		r.RemoteAddr, r.Host = "127.0.0.1:50000", "127.0.0.1:22776"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Errorf("decline on the computer: %d %s", w.Code, w.Body)
		}
	}
	if len(f.declined) != 1 || f.declined[0] != "computer" {
		t.Errorf("declined by %v", f.declined)
	}

	// Forgetting a phone's key is the computer's alone.
	r := httptest.NewRequest(http.MethodDelete, "/v1/handovers/approvers/"+controller.ID, nil)
	r.RemoteAddr = testPhone
	r.Header.Set(deviceTokenHeader, controller.Token)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || len(f.forgot) != 0 {
		t.Errorf("a phone forgot a key: %d %v", w.Code, f.forgot)
	}

	// A standing rule is removed on the computer; not from a phone.
	r = httptest.NewRequest(http.MethodDelete, "/v1/handovers/rules/3", nil)
	r.RemoteAddr = testPhone
	r.Header.Set(deviceTokenHeader, controller.Token)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || len(f.removed) != 0 {
		t.Errorf("a phone removed a rule: %d %v", w.Code, f.removed)
	}
	for id, want := range map[string]int{"3": http.StatusNoContent, "9": http.StatusNotFound} {
		r = httptest.NewRequest(http.MethodDelete, "/v1/handovers/rules/"+id, nil)
		r.RemoteAddr, r.Host = "127.0.0.1:50000", "127.0.0.1:22776"
		for k, v := range dashboardHeaders {
			r.Header.Set(k, v)
		}
		w = httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("remove rule %s: %d %s", id, w.Code, w.Body)
		}
	}
}

// The list tells each screen what it may do: the computer approves with one
// click, the phone by signing; and it lists the standing rules.
func TestHandoverListSaysWhereToApprove(t *testing.T) {
	f := &fakeHandovers{}
	s, _, _, controller := pairedPhones(t, Deps{Handovers: f})
	read := func(r *http.Request) HandoversView {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var v HandoversView
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return v
	}
	local := httptest.NewRequest(http.MethodGet, "/v1/handovers?status=pending", nil)
	local.RemoteAddr, local.Host = "127.0.0.1:50000", "127.0.0.1:22776"
	if v := read(local); !v.Here.CanApprove || v.Here.Via != "computer" || len(v.Handovers) != 1 || len(v.Rules) != 1 || v.Rules[0].FromName != "Checkout page" {
		t.Errorf("on the computer: %+v", v)
	}
	phone := httptest.NewRequest(http.MethodGet, "/v1/handovers?status=pending", nil)
	phone.RemoteAddr = testPhone
	phone.Header.Set(deviceTokenHeader, controller.Token)
	if v := read(phone); !v.Here.CanApprove || v.Here.Why != "" || v.Here.Via != "phone" {
		t.Errorf("on the phone: %+v", v)
	}
	// An unknown number is a 404, which verify_assignment reads as "not the user's".
	r := httptest.NewRequest(http.MethodGet, "/v1/handovers/42", nil)
	r.RemoteAddr, r.Host = "127.0.0.1:50000", "127.0.0.1:22776"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown hand-over: %d", w.Code)
	}
}

// verify_assignment names its caller (verifier): from this computer that
// reaches the daemon, so the receiver's call takes the hand-over on; a
// paired phone reading the same number never does.
func TestHandoverVerifierOnlyFromThisComputer(t *testing.T) {
	f := &fakeHandovers{}
	s, _, _, controller := pairedPhones(t, Deps{Handovers: f})
	get := func(r *http.Request) {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	local := httptest.NewRequest(http.MethodGet, "/v1/handovers/1?verifier=receiver-1", nil)
	local.RemoteAddr, local.Host = "127.0.0.1:50000", "127.0.0.1:22776"
	get(local)
	plain := httptest.NewRequest(http.MethodGet, "/v1/handovers/1", nil)
	plain.RemoteAddr, plain.Host = "127.0.0.1:50000", "127.0.0.1:22776"
	get(plain)
	phone := httptest.NewRequest(http.MethodGet, "/v1/handovers/1?verifier=receiver-1", nil)
	phone.RemoteAddr = testPhone
	phone.Header.Set(deviceTokenHeader, controller.Token)
	get(phone)
	if strings.Join(f.verified, ",") != "1:receiver-1" {
		t.Errorf("verified %v, want only the computer's call", f.verified)
	}
}
