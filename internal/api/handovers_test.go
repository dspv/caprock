package api

import (
	"context"
	"encoding/json"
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
	approved []string // device ids that approved
	declined []string
	forgot   []string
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
func (f *fakeHandovers) Approve(_ context.Context, id int64, deviceID, _, _, _ string, _ int) (Handover, error) {
	f.approved = append(f.approved, deviceID)
	return Handover{ID: id, Status: "approved", ApprovedByOwner: true}, nil
}
func (f *fakeHandovers) Decline(_ context.Context, id int64, by string) (Handover, error) {
	f.declined = append(f.declined, by)
	return Handover{ID: id, Status: "declined"}, nil
}
func (f *fakeHandovers) Approvers(context.Context) ([]HandoverApprover, error) { return nil, nil }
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

// The approval cannot be made from this computer, whatever it holds: the
// runtime token, a paired phone's token read out of devices.json, a Via
// header that makes loopback look relayed, a forged relay mark, a request
// to the LAN listener from this computer's own address, the dashboard's
// own headers. Only the phone itself — over the network, or through the
// relay channel whose mark this process alone can make — reaches the
// daemon's Approve; and declining stays open to the computer.
func TestHandoverApprovalOnlyFromThePhone(t *testing.T) {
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

	refused := map[string]*http.Request{
		"loopback with the runtime token":  approveFrom("127.0.0.1:50000", map[string]string{"Authorization": "Bearer runtime-token"}),
		"the dashboard on the computer":    approveFrom("127.0.0.1:50000", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://127.0.0.1:22776"}),
		"a stolen phone token on loopback": approveFrom("127.0.0.1:50000", map[string]string{deviceTokenHeader: controller.Token, "Via": "1.1 caprock-remote"}),
		"a forged relay mark":              approveFrom("127.0.0.1:50000", map[string]string{deviceTokenHeader: controller.Token, "Via": "1.1 caprock-remote", remote.RelayHeader: "forged"}),
		"from this computer's LAN address": approveFrom("192.168.1.10:50000", map[string]string{deviceTokenHeader: controller.Token}),
		"a viewer phone":                   approveFrom(testPhone, map[string]string{deviceTokenHeader: viewer.Token}),
		"another computer":                 approveFrom(testPhone, map[string]string{deviceTokenHeader: machine.Token}),
		"no token from the network":        approveFrom(testPhone, nil),
	}
	for name, r := range refused {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(f.approved) != 0 {
		t.Fatalf("an approval reached the daemon from the computer: %v", f.approved)
	}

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
}

// The list tells each screen what it may do: the computer shows the card
// and points to the phone; the phone approves.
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
	if v := read(local); v.Here.CanApprove || !strings.Contains(v.Here.Why, "phone") || len(v.Handovers) != 1 {
		t.Errorf("on the computer: %+v", v)
	}
	phone := httptest.NewRequest(http.MethodGet, "/v1/handovers?status=pending", nil)
	phone.RemoteAddr = testPhone
	phone.Header.Set(deviceTokenHeader, controller.Token)
	if v := read(phone); !v.Here.CanApprove || v.Here.Why != "" {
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
