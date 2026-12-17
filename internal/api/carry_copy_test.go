package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/carry"
	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/readiness"
)

func copyOffer() carry.Offer {
	return carry.Offer{
		GitLab:   []readiness.ForgeHost{},
		Terminal: &carry.TerminalOffer{OhMyZsh: true, Dotfiles: []string{"~/.zshrc"}, Secrets: []carry.SecretLine{{ID: ".zshrc:0123456789ab", File: ".zshrc", Line: 3, Name: "GITHUB_TOKEN", Masked: "export GITHUB_TOKEN=••••"}}},
		Cloud:    []carry.CloudOffer{{Provider: carry.WhatAWS, Label: "AWS", Profiles: []string{"default"}, Files: []string{"config"}}},
	}
}

// The terminal and a cloud CLI's profiles go only on a click (ADR-129):
// the page's own try is refused. The lines included by the user reach the
// read; Remove from <name> undoes it there.
func TestCarryCopyOnlyOnClick(t *testing.T) {
	here := &fakeCarrier{auto: true, offer: copyOffer()}
	far := &fakeCarrier{}
	s := carryPair(t, here, far)

	w := serve(s, local("GET", "/v1/machines/mini/carry", ""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"GITHUB_TOKEN"`) || !strings.Contains(w.Body.String(), `"provider":"aws"`) {
		t.Fatalf("state: %d %s", w.Code, w.Body)
	}
	// This computer's own offer, before any is linked: the plan's ticks.
	if w := serve(s, local("GET", "/v1/carry/offer", "")); w.Code != 200 || !strings.Contains(w.Body.String(), `"oh_my_zsh":true`) {
		t.Fatalf("offer: %d %s", w.Code, w.Body)
	}
	for _, what := range []string{"terminal", "aws"} {
		if w := serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"`+what+`","auto":true}`)); w.Code != http.StatusConflict || len(far.applied) != 0 {
			t.Fatalf("%s by itself: %d %s", what, w.Code, w.Body)
		}
	}
	w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"terminal","include":[".zshrc:0123456789ab"]}`))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "terminal copied") {
		t.Fatalf("click: %d %s", w.Code, w.Body)
	}
	if !slices.Equal(here.included, []string{".zshrc:0123456789ab"}) || len(far.applied) != 1 || far.applied[0].Terminal == nil {
		t.Fatalf("included %v applied %+v", here.included, far.applied)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry", `{"what":"aws"}`)); w.Code != 200 || far.applied[1].Cloud == nil {
		t.Fatalf("aws: %d %s", w.Code, w.Body)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry/remove", `{"what":"terminal"}`)); w.Code != 200 || far.removed[0] != "terminal@" {
		t.Fatalf("remove: %d %s %v", w.Code, w.Body, far.removed)
	}
	if sent, _ := carry.Find(here.CarrySent("mini"), "terminal", ""); sent.Removed == 0 {
		t.Fatalf("not kept as removed: %+v", sent)
	}
	if w = serve(s, local("POST", "/v1/machines/mini/carry/remove", `{"what":"git"}`)); w.Code != http.StatusBadRequest {
		t.Fatalf("git removed: %d", w.Code)
	}
}

// Files arrive only from a computer allowed there, and only with the item
// that copies them.
func TestCarryCopyReceivingIsAComputers(t *testing.T) {
	far := &fakeCarrier{}
	rs, ps, viewer, controller := pairedPhones(t, Deps{Carry: far})
	dev := pairedComputer(t, ps, "MacBook", true)
	body := `{"what":"terminal","terminal":{"dotfiles":[{"path":".zshrc","data":"cGx1Z2lucz0oZ2l0KQo="}]}}`
	for name, r := range map[string]*http.Request{
		"loopback":         local("POST", "/v1/setup/carry", body),
		"viewer phone":     fromDevice("POST", "/v1/setup/carry", body, viewer.Token),
		"controller phone": fromDevice("POST", "/v1/setup/carry", body, controller.Token),
		"loopback remove":  local("POST", "/v1/setup/carry/remove", `{"what":"terminal"}`),
	} {
		if w := serve(rs, r); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if len(far.applied) != 0 || len(far.removed) != 0 {
		t.Fatal("a refused caller's files were written")
	}
	if w := serve(rs, fromDevice("POST", "/v1/setup/carry", `{"what":"git","name":"A","email":"a@b.c","terminal":{}}`, dev.Token)); w.Code != http.StatusBadRequest {
		t.Fatalf("files with a sign-in: %d %s", w.Code, w.Body)
	}
	if w := serve(rs, fromDevice("POST", "/v1/setup/carry", body, dev.Token)); w.Code != 200 || len(far.applied) != 1 {
		t.Fatalf("computer: %d %s", w.Code, w.Body)
	}
}

// A key's plan with the terminal and the cloud CLIs: each a copy step after
// Git, the included lines passed to the read, a provider this computer does
// not have skipped saying so.
func TestDriveJoinSetupCopies(t *testing.T) {
	pc := &newPC{installed: map[string]bool{}, runs: map[string]string{}}
	here := &fakeCarrier{offer: copyOffer()}
	s, steps := driveOn(t, pc, here, joinplan.Plan{Tools: []string{"git"}, Terminal: true, IncludeLines: []string{".zshrc:0123456789ab"}, Cloud: []string{"wrangler", "aws"}})
	var ids []string
	for _, st := range steps {
		ids = append(ids, st.ID)
	}
	if !slices.Equal(ids, []string{"tool:git", "copy:terminal", "copy:aws", "copy:wrangler"}) {
		t.Fatalf("steps %v", ids)
	}
	got := stateOf(t, s.joinView("mini"))
	if got["copy:terminal"] != "ok" || got["copy:aws"] != "ok" || got["copy:wrangler"] != "skipped" {
		t.Fatalf("states %v", got)
	}
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if strings.Join(pc.carried, ",") != "terminal,aws" {
		t.Fatalf("carried %v", pc.carried)
	}
	if !slices.Equal(here.included, []string{".zshrc:0123456789ab"}) {
		t.Fatalf("included %v", here.included)
	}
	// A plan naming a cloud CLI no key brings is refused.
	if _, _, err := s.NewJoinPlan(joinplan.Plan{Cloud: []string{"gcloud"}}); err == nil {
		t.Fatal("gcloud accepted")
	}
}
