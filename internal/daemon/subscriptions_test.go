package daemon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/loop"
	"github.com/dspv/caprock/internal/mcpreg"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
)

func subsDaemon(t *testing.T) *Daemon {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Daemon{
		store: st, log: log, bus: bus.New(), baseCtx: context.Background(),
		mgr:   agents.NewManager(st, t.TempDir(), "", log),
		opt:   Options{Config: config.Defaults(), DataDir: t.TempDir(), DisableIngest: true},
		table: &cost.Table{}, det: loop.New(5, time.Minute),
		start: time.Now(),
	}
}

func TestSubscriptionsAddRenameRemove(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	ctx := context.Background()

	work, err := a.Add(ctx, "claude", "  Work  Max ")
	if err != nil {
		t.Fatal(err)
	}
	if work.Label != "Work Max" || work.EnvVar != "CLAUDE_CONFIG_DIR" || work.SignedIn || work.LoginCommand == "" {
		t.Fatalf("added: %+v", work)
	}
	dir := subs.Dir(d.opt.DataDir, work.ID)
	// Its sign-out is pointed at the same folder as its sign-in, and on macOS
	// the Keychain item named is the one Claude Code keys to that folder.
	if work.LogoutCommand != subs.LogoutCommandHere("claude", dir) {
		t.Fatalf("logout: %q", work.LogoutCommand)
	}
	if wantItem := map[bool]string{true: subs.KeychainService(dir)}[runtime.GOOS == "darwin"]; work.KeychainItem != wantItem {
		t.Fatalf("keychain item %q, want %q", work.KeychainItem, wantItem)
	}
	if st, err := hooks.Inspect(filepath.Join(dir, "settings.json"), hooks.ShimCommand(d.opt.DataDir)); err != nil || len(st.Missing) != 0 {
		t.Fatalf("hooks in the new directory: %+v %v", st, err)
	}
	// Saved, so a restart keeps it.
	saved, err := config.Load(d.opt.DataDir)
	if err != nil || len(saved.Subscriptions) != 1 {
		t.Fatalf("saved: %+v %v", saved.Subscriptions, err)
	}

	if _, err := a.Add(ctx, "claude", "work max"); err == nil {
		t.Fatal("a second subscription with the same name was added")
	}
	if _, err := a.Add(ctx, "claude", "Default"); err == nil {
		t.Fatal("a subscription called Default was added")
	}
	if _, err := a.Add(ctx, "gemini", "x"); err == nil {
		t.Fatal("a gemini subscription was added")
	}
	if _, err := a.Add(ctx, "claude", "Personal"); err != nil {
		t.Fatal(err)
	}
	// No cap and no licence (owner decision, 2026-11-27, ADR-048): a third
	// added sign-in, the fourth with the Default one, is added like the rest.
	third, err := a.Add(ctx, "claude", "Third")
	if err != nil {
		t.Fatalf("a fourth Claude Code sign-in without a licence: %v", err)
	}
	// Codex counts on its own.
	if _, err := a.Add(ctx, "codex", "Team"); err != nil {
		t.Fatal(err)
	}

	list, err := a.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Agents) != 2 || len(list.Agents[0].Subscriptions) != 4 || !list.Agents[0].Subscriptions[0].Default || list.Agents[0].Subscriptions[0].ID != subs.DefaultID {
		t.Fatalf("list: %+v", list.Agents)
	}
	if err := a.Remove(ctx, third.ID); err != nil {
		t.Fatal(err)
	}

	name := func(s string) *string { return &s }
	got, err := a.Update(ctx, work.ID, api.SubscriptionPatch{Label: name("Work")})
	if err != nil || got.Label != "Work" {
		t.Fatalf("rename: %+v %v", got, err)
	}
	if _, err := a.Update(ctx, "nope", api.SubscriptionPatch{Label: name("x")}); !errors.Is(err, api.ErrSubscriptionNotFound) {
		t.Fatalf("rename unknown: %v", err)
	}

	if err := a.Remove(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("directory still there: %v", err)
	}
	if err := a.Remove(ctx, work.ID); !errors.Is(err, api.ErrSubscriptionNotFound) {
		t.Fatalf("remove twice: %v", err)
	}
}

// The list carries the plan each sign-in's .claude.json names, as a
// suggestion beside the plan the user stated, which it never changes.
func TestSubscriptionsListSuggestsThePlan(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	ctx := context.Background()
	work, err := a.Add(ctx, "claude", "Work")
	if err != nil {
		t.Fatal(err)
	}
	body := `{"oauthAccount":{"emailAddress":"w@example.com","organizationType":"claude_team","seatTier":"team_tier_1"}}`
	if err := os.WriteFile(filepath.Join(subs.Dir(d.opt.DataDir, work.ID), ".claude.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := a.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got api.Subscription
	for _, s := range list.Agents[0].Subscriptions {
		if s.ID == work.ID {
			got = s
		}
		if s.Default && s.SuggestedPlan != "" {
			t.Errorf("own sign-in with no .claude.json suggests %q", s.SuggestedPlan)
		}
	}
	if got.SuggestedPlan != "Team Premium" || got.Plan != nil || got.Account != "w@example.com" {
		t.Fatalf("work: %+v", got)
	}
}

func TestResolveSubscription(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	ctx := context.Background()
	cx, err := a.Add(ctx, "codex", "Team")
	if err != nil {
		t.Fatal(err)
	}
	sr := agents.SpawnRequest{Agent: "codex", Subscription: cx.ID}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.ConfigDir != subs.Dir(d.opt.DataDir, cx.ID) {
		t.Fatalf("codex: %+v %v", sr, err)
	}
	// A Codex subscription does not start Claude Code.
	sr = agents.SpawnRequest{Subscription: cx.ID}
	if err := d.resolveSubscription(&sr, nil); err == nil {
		t.Fatal("a codex subscription started claude")
	}
	// The request cannot name a directory: ConfigDir is not a JSON field.
	sr = agents.SpawnRequest{Subscription: "default", ConfigDir: "/etc"}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.ConfigDir != "" || sr.Subscription != "" {
		t.Fatalf("default: %+v %v", sr, err)
	}
	// A continued session keeps the subscription it ran on, whatever was asked.
	sr = agents.SpawnRequest{Agent: "codex", Resume: "x"}
	if err := d.resolveSubscription(&sr, &store.Session{Agent: "codex", Subscription: cx.ID}); err != nil || sr.Subscription != cx.ID {
		t.Fatalf("resume: %+v %v", sr, err)
	}
	if err := d.resolveSubscription(&agents.SpawnRequest{Resume: "x"}, &store.Session{Subscription: "gone1"}); err == nil {
		t.Fatal("a session on a removed subscription was continued")
	}
}

// Make default, a renamed own sign-in and a plan per subscription — the
// tester's two complaints (2026-10-12): the default could not be changed
// without signing it in again, and one plan stood for every account.
func TestSubscriptionsMakeDefaultAndPlans(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	ctx := context.Background()
	work, err := a.Add(ctx, "claude", "Work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Add(ctx, "claude", "Personal"); err != nil {
		t.Fatal(err)
	}
	preferred := func() []string {
		list, err := a.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, g := range list.Agents {
			for _, s := range g.Subscriptions {
				if s.Preferred {
					out = append(out, g.Agent+":"+s.Label)
				}
			}
		}
		return out
	}
	if got := preferred(); len(got) != 2 || got[0] != "claude:Own sign-in" || got[1] != "codex:Own sign-in" {
		t.Fatalf("before: %v", got)
	}

	// No subscription asked for: the own sign-in, as before.
	sr := agents.SpawnRequest{}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.ConfigDir != "" {
		t.Fatalf("own: %+v %v", sr, err)
	}

	got, err := a.Update(ctx, work.ID, api.SubscriptionPatch{MakeDefault: true})
	if err != nil || !got.Preferred {
		t.Fatalf("make default: %+v %v", got, err)
	}
	if got := preferred(); len(got) != 2 || got[0] != "claude:Work" {
		t.Fatalf("after: %v", got)
	}
	// Saved, so a restart keeps it.
	if saved, err := config.Load(d.opt.DataDir); err != nil || saved.DefaultSubscription["claude"] != work.ID {
		t.Fatalf("saved: %+v %v", saved.DefaultSubscription, err)
	}
	// Now a request that names none runs on Work; "default" is still the
	// own sign-in; Codex is untouched; a continued session keeps its own.
	sr = agents.SpawnRequest{}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.Subscription != work.ID || sr.ConfigDir != subs.Dir(d.opt.DataDir, work.ID) {
		t.Fatalf("default work: %+v %v", sr, err)
	}
	sr = agents.SpawnRequest{Subscription: subs.DefaultID}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.ConfigDir != "" || sr.Subscription != "" {
		t.Fatalf("own asked for: %+v %v", sr, err)
	}
	sr = agents.SpawnRequest{Agent: "codex"}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.ConfigDir != "" {
		t.Fatalf("codex: %+v %v", sr, err)
	}
	sr = agents.SpawnRequest{Resume: "x"}
	if err := d.resolveSubscription(&sr, &store.Session{}); err != nil || sr.ConfigDir != "" {
		t.Fatalf("resume on own: %+v %v", sr, err)
	}
	// Gemini has no subscriptions and is not given one.
	sr = agents.SpawnRequest{Agent: "gemini"}
	if err := d.resolveSubscription(&sr, nil); err != nil || sr.ConfigDir != "" || sr.Subscription != "" {
		t.Fatalf("gemini: %+v %v", sr, err)
	}

	// The own sign-in can be renamed, and made the default again.
	name := func(s string) *string { return &s }
	own, err := a.Update(ctx, subs.DefaultID, api.SubscriptionPatch{Agent: "claude", Label: name("Home")})
	if err != nil || own.Label != "Home" || !own.Default || own.Preferred {
		t.Fatalf("rename own: %+v %v", own, err)
	}
	if _, err := a.Update(ctx, subs.DefaultID, api.SubscriptionPatch{Label: name("x")}); err == nil {
		t.Fatal("the own sign-in was renamed without saying whose")
	}
	if _, err := a.Update(ctx, work.ID, api.SubscriptionPatch{Label: name("home")}); err == nil {
		t.Fatal("Work took the own sign-in's name")
	}
	if _, err := a.Update(ctx, work.ID, api.SubscriptionPatch{Label: name("personal")}); err == nil {
		t.Fatal("Work took Personal's name")
	}

	// A plan per subscription; nil clears it; the own one's is the main plan.
	got, err = a.Update(ctx, work.ID, api.SubscriptionPatch{SetPlan: true, Plan: &api.SubscriptionPlan{Kind: "flat", Label: "Max 20×", USDPerMonth: 200}})
	if err != nil || got.Plan == nil || got.Plan.USDPerMonth != 200 || got.Plan.Label != "Max 20×" {
		t.Fatalf("plan: %+v %v", got, err)
	}
	if _, err := a.Update(ctx, subs.DefaultID, api.SubscriptionPatch{Agent: "claude", SetPlan: true, Plan: &api.SubscriptionPlan{Kind: "flat"}}); err == nil {
		t.Fatal("the own sign-in got a second plan")
	}
	got, err = a.Update(ctx, work.ID, api.SubscriptionPatch{SetPlan: true})
	if err != nil || got.Plan != nil {
		t.Fatalf("clear plan: %+v %v", got, err)
	}
	// The own Codex sign-in keeps a plan of its own: a Claude plan says
	// nothing about what Codex costs. Saved, listed, and cleared by nil.
	cdx, err := a.Update(ctx, subs.DefaultID, api.SubscriptionPatch{Agent: "codex", SetPlan: true, Plan: &api.SubscriptionPlan{Kind: "flat", Label: "ChatGPT Plus", USDPerMonth: 20}})
	if err != nil || cdx.Agent != "codex" || !cdx.Default || cdx.Plan == nil || cdx.Plan.Label != "ChatGPT Plus" || cdx.Plan.USDPerMonth != 20 {
		t.Fatalf("own codex plan: %+v %v", cdx, err)
	}
	if saved, err := config.Load(d.opt.DataDir); err != nil || saved.OwnPlanFor("codex") == nil || saved.OwnPlanFor("codex").Label != "ChatGPT Plus" {
		t.Fatalf("own codex plan not saved: %+v %v", saved.OwnPlans, err)
	}
	if d.config().PlanKind != "" {
		t.Fatalf("the own Codex plan moved the main plan: %q", d.config().PlanKind)
	}
	cdx, err = a.Update(ctx, subs.DefaultID, api.SubscriptionPatch{Agent: "codex", SetPlan: true})
	if err != nil || cdx.Plan != nil || d.config().OwnPlans != nil {
		t.Fatalf("clear own codex plan: %+v %v %v", cdx, err, d.config().OwnPlans)
	}

	// Removing the default hands it back to the own sign-in.
	if _, err := a.Update(ctx, work.ID, api.SubscriptionPatch{MakeDefault: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.Remove(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	if got := preferred(); len(got) != 2 || got[0] != "claude:Home" {
		t.Fatalf("after remove: %v", got)
	}
	if d.config().DefaultSubscription != nil {
		t.Fatalf("default kept for a removed subscription: %v", d.config().DefaultSubscription)
	}
}

// The plan figures price the own Codex sign-in by its own plan when one is
// stated, and never by the Claude main plan.
func TestPlanShareOwnCodexPlan(t *testing.T) {
	cfg := config.Defaults()
	cfg.PlanKind, cfg.PlanLabel, cfg.PlanUSDPerMonth = "flat", "Ultra", 200
	codexOwn := func(c config.Config) planShareSignInPlan {
		for _, s := range planShareSignIns(c) {
			if s.Agent == subs.AgentCodex && s.Subscription == "" {
				return planShareSignInPlan{s.Plan.Kind, s.Plan.Label, s.Plan.USDPerMonth}
			}
		}
		t.Fatal("no own Codex sign-in")
		return planShareSignInPlan{}
	}
	if got := codexOwn(cfg); got.kind != "" {
		t.Fatalf("own Codex took a plan it was never given: %+v", got)
	}
	cfg.OwnPlans = map[string]*config.Plan{"codex": {Kind: "flat", Label: "ChatGPT Plus", USDPerMonth: 20}}
	if got := codexOwn(cfg); got != (planShareSignInPlan{"flat", "ChatGPT Plus", 20}) {
		t.Fatalf("own Codex plan: %+v", got)
	}
	// A Claude entry in own_plans is never read: the main plan is Claude's.
	cfg.OwnPlans["claude"] = &config.Plan{Kind: "metered"}
	if p := cfg.OwnPlanFor("claude"); p != nil {
		t.Fatalf("own Claude plan read from own_plans: %+v", p)
	}
}

type planShareSignInPlan struct {
	kind, label string
	usd         float64
}

// Adding a Claude Code subscription offers it the caprock MCP entry (the
// registrar decides whether the user's own has it); a Codex one is not.
func TestSubscriptionAddOffersCaprockMCP(t *testing.T) {
	d := subsDaemon(t)
	var got []mcpreg.Profile
	d.subMCP = func(p mcpreg.Profile) { got = append(got, p) }
	a := &subsAdapter{d: d}
	ctx := context.Background()
	work, err := a.Add(ctx, "claude", "Work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Add(ctx, "codex", "Team"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != work.ID || got[0].Label != "Work" || got[0].Dir != subs.Dir(d.opt.DataDir, work.ID) {
		t.Fatalf("offered %+v", got)
	}
	if ps := d.claudeProfiles(); len(ps) != 1 || ps[0].ID != work.ID {
		t.Fatalf("claudeProfiles = %+v", ps)
	}
}
