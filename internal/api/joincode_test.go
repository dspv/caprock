package api

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
)

type fakeCodes struct {
	typed string
	plan  joinplan.Plan
	steps []joinplan.Step
	err   error
}

func (f *fakeCodes) NewJoinCode() (peers.CodeState, error) {
	return peers.CodeState{State: peers.JoinWaiting, Code: "K7Q-4MZ-81X", ExpiresAt: 1}, nil
}

func (f *fakeCodes) JoinCodeState() peers.CodeState {
	return peers.CodeState{State: peers.JoinWaiting, Code: "K7Q-4MZ-81X", ExpiresAt: 1}
}

func (f *fakeCodes) WithdrawJoinCode() {}

func (f *fakeCodes) AddByCode(_ context.Context, code string, plan joinplan.Plan, steps []joinplan.Step) (AddByCodeResult, error) {
	if f.err != nil {
		return AddByCodeResult{}, f.err
	}
	f.typed, f.plan, f.steps = code, plan, steps
	return AddByCodeResult{JoinState: peers.JoinState{State: peers.JoinWaiting, Setup: len(steps) > 0}, Name: "Mac mini"}, nil
}

// ADR-108 amended 2026-12-15: codes are shown and typed on the machine
// itself; the plan is checked as a key's is; each failure has its own code.
func TestJoinCodesFromTheMachineOnly(t *testing.T) {
	fc := &fakeCodes{}
	s, _, viewer, controller := pairedPhones(t, Deps{Codes: fc})
	code := remote.JoinCode{Nameplate: "K7Q", Password: "4MZ81"}.String()

	w := serve(s, local("POST", "/v1/machines/join-code", ""))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("show: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("GET", "/v1/machines/join-code", "")); w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("state: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("DELETE", "/v1/machines/join-code", "")); w.Code != 200 {
		t.Fatalf("withdraw: %d %s", w.Code, w.Body)
	}

	w = serve(s, local("POST", "/v1/machines/add-by-code", `{"code":"`+code+`","tools":["node","git"],"sign_ins":true}`))
	var res AddByCodeResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != 200 || res.Name != "Mac mini" {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	if fc.typed != code || len(fc.plan.Tools) != 2 || fc.plan.Tools[0] != "git" || !fc.plan.SignIns || len(fc.steps) == 0 || fc.plan.AcceptBypass {
		t.Fatalf("handed over %q with %+v, %d steps", fc.typed, fc.plan, len(fc.steps))
	}
	for _, c := range []struct {
		body string
		want int
	}{
		{`{}`, 400},
		{`{"code":"hello"}`, 400},
		{`{"code":"K7Q-4MZ-81"}`, 400},
		{`{"code":"` + code + `","tools":["rust"]}`, 400},
	} {
		if w := serve(s, local("POST", "/v1/machines/add-by-code", c.body)); w.Code != c.want {
			t.Errorf("%s: %d %s, want %d", c.body, w.Code, w.Body, c.want)
		}
	}
	for _, c := range []struct {
		err  error
		want int
	}{
		{peers.ErrCodeGone, 404},
		{peers.ErrCodeMismatch, 403},
		{peers.ErrCodeSpent, 410},
		{peers.ErrNoIdentity, 409},
		{context.DeadlineExceeded, 504},
	} {
		fc.err = c.err
		if w := serve(s, local("POST", "/v1/machines/add-by-code", `{"code":"`+code+`"}`)); w.Code != c.want {
			t.Errorf("%v: %d %s, want %d", c.err, w.Code, w.Body, c.want)
		}
	}

	// No paired device may show a code or type one.
	for _, tok := range []string{viewer.Token, controller.Token} {
		for _, r := range []struct{ method, path, body string }{
			{"POST", "/v1/machines/join-code", ""},
			{"GET", "/v1/machines/join-code", ""},
			{"DELETE", "/v1/machines/join-code", ""},
			{"POST", "/v1/machines/add-by-code", `{"code":"` + code + `"}`},
		} {
			if w := serve(s, fromDevice(r.method, r.path, r.body, tok)); w.Code != 403 && w.Code != 401 {
				t.Errorf("%s %s from a phone: %d", r.method, r.path, w.Code)
			}
		}
	}
	if w := serve(New(Deps{}), local("POST", "/v1/machines/join-code", "")); w.Code != 501 {
		t.Fatalf("without codes: %d", w.Code)
	}
}
