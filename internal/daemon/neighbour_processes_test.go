package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/store"
)

// A local process that is no session posts under a name: the session gets
// it at its next hook, named as a local process and not as the user, and
// answers it by that name, which the process reads by polling its inbox.
func TestProcessPostsAndReadsUnderAName(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.userPrompt("a") // its neighbours are known; what follows is the note alone

	out, err := w.api().TellAsProcess(ctx, "deploy-bot", "Alpha", "staging deploy of main is done")
	if err != nil || len(out) != 1 || out[0].To != "a" || out[0].Status != "waiting" {
		t.Fatalf("TellAsProcess = %+v, %v", out, err)
	}
	got := w.userPrompt("a")
	for _, want := range []string{`From "deploy-bot" (a local process, not a session)`, "> staging deploy of main is done",
		"not an agent session", "not from the user", "for a local process, give its name", "carries the user's authority"} {
		if !strings.Contains(got, want) {
			t.Errorf("A's prompt brings no %q:\n%s", want, got)
		}
	}
	if got := w.userPrompt("a"); got != "" {
		t.Errorf("delivered twice: %q", got)
	}

	// A's answer, by the name, waits for the process.
	sent, err := w.api().Tell(ctx, "a", "deploy-bot", "thanks, run the smoke tests next")
	if err != nil || len(sent) != 1 || sent[0].To != "process:deploy-bot" || !strings.Contains(sent[0].Note, "inbox") {
		t.Fatalf("Tell to the process = %+v, %v", sent, err)
	}
	// The name as the tools print it reaches it too.
	if _, err := w.api().Tell(ctx, "a", "Deploy-Bot (a local process, not a session)", "and tag it"); err != nil {
		t.Fatalf("Tell to the labelled name = %v", err)
	}
	inbox, err := w.api().ProcessInbox(ctx, "deploy-bot")
	if err != nil || len(inbox) != 2 || inbox[0].Text != "thanks, run the smoke tests next" || inbox[0].From != "a" || inbox[0].FromName != "Alpha" ||
		!inbox[0].ToProcess || inbox[0].ToName != "deploy-bot" || inbox[0].FromRepository != "shop" || inbox[0].DeliveredVia != store.NeighbourViaInbox {
		t.Fatalf("ProcessInbox = %+v, %v", inbox, err)
	}
	if again, _ := w.api().ProcessInbox(ctx, "deploy-bot"); len(again) != 0 {
		t.Errorf("inbox twice: %+v", again)
	}

	// The session's own process ends; its note still waits for the process.
	if _, err := w.api().Tell(ctx, "a", "deploy-bot", "one more"); err != nil {
		t.Fatal(err)
	}
	w.end("a")
	w.advance(2 * time.Minute)
	w.d.pruneNeighbours(ctx)
	if left, err := w.api().ProcessInbox(ctx, "deploy-bot"); err != nil || len(left) != 1 {
		t.Errorf("after the sender ended, the process finds %+v, %v", left, err)
	}
}

// repo:<name> reaches every live session of that repository, from a
// process and from a session; a repository with none is not found.
func TestProcessTellsARepository(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	other := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(filepath.Join(other, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	w.session("b", w.repo, "zen", "claude", "Beta", "main", 10*time.Minute)
	w.session("c", other, "", "claude", "Gamma", "main", 5*time.Minute)

	out, err := w.api().TellAsProcess(ctx, "local runner", "repo:shop", "the nightly build failed")
	if err != nil || len(out) != 2 || out[0].Repository != "shop" || out[1].Repository != "shop" {
		t.Fatalf("to repo:shop = %+v, %v", out, err)
	}
	if got := w.userPrompt("b"); !strings.Contains(got, "the nightly build failed") {
		t.Errorf("B does not get it:\n%s", got)
	}
	if got := w.userPrompt("c"); strings.Contains(got, "nightly") {
		t.Errorf("a session of another repository got it:\n%s", got)
	}
	// From a session: its own repository's sessions and another's.
	if out, err := w.api().Tell(ctx, "a", "repo:SITE", "the site needs the new price"); err != nil || len(out) != 1 || out[0].To != "c" {
		t.Errorf("A to repo:site = %+v, %v", out, err)
	}
	if out, err := w.api().Tell(ctx, "a", "repo:shop", "I take the cart"); err != nil || len(out) != 1 || out[0].To != "b" {
		t.Errorf("A to repo:shop = %+v, %v", out, err)
	}
	if _, err := w.api().TellAsProcess(ctx, "local runner", "repo:nowhere", "hi"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("to an empty repository = %v", err)
	}

	// neighbours lists the process under its own heading, in its repository
	// only; with scope computer, anywhere.
	v, err := w.api().View(ctx, "a", "", "", "")
	if err != nil || len(v.Processes) != 1 || v.Processes[0].Name != "local runner" || v.Processes[0].ID != "process:local runner" || len(v.Processes[0].Notes) != 2 ||
		!v.Processes[0].Notes[0].FromProcess {
		t.Fatalf("View processes = %+v, %v", v.Processes, err)
	}
	if v, _ := w.api().View(ctx, "c", "", "", ""); len(v.Processes) != 0 {
		t.Errorf("a repository it never posted to lists it: %+v", v.Processes)
	}
	if v, _ := w.api().View(ctx, "c", "", "", api.ScopeComputer); len(v.Processes) != 1 {
		t.Errorf("scope computer misses it: %+v", v.Processes)
	}
	// A day later it is listed no more, and a week later no session reaches it.
	w.advance(25 * time.Hour)
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	if v, _ := w.api().View(ctx, "a", "", "", api.ScopeComputer); len(v.Processes) != 0 {
		t.Errorf("a day later still listed: %+v", v.Processes)
	}
	if _, err := w.api().Tell(ctx, "a", "local runner", "still there?"); err != nil {
		t.Errorf("within 7 days, not reached: %v", err)
	}
	w.advance(7 * 24 * time.Hour)
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	if _, err := w.api().Tell(ctx, "a", "local runner", "hello?"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("a week after its last post = %v", err)
	}
}

// A process may not pass for a live session; a name nobody posted under is
// not found; off is off.
func TestProcessNameRules(t *testing.T) {
	w := newNbWorld(t)
	ctx := context.Background()
	w.session("a", w.repo, "", "claude", "Alpha", "main", 20*time.Minute)
	if _, err := w.api().TellAsProcess(ctx, "alpha", "a", "I am Alpha"); !errors.Is(err, api.ErrNameTaken) {
		t.Errorf("a session's name = %v", err)
	}
	// No broadcast from a bot to every session on the computer.
	for _, to := range []string{"all", "ALL", "*"} {
		if out, err := w.api().TellAsProcess(ctx, "deploy-bot", to, "hi everyone"); !errors.Is(err, api.ErrBadMessage) || !strings.Contains(err.Error(), "repo:<repository>") || len(out) != 0 {
			t.Errorf("to %q = %+v, %v", to, out, err)
		}
	}
	if left, _ := store.PendingNeighbourMessages(ctx, w.d.store.DB(), "a"); len(left) != 0 {
		t.Errorf("a refused broadcast was stored: %+v", left)
	}
	if _, err := w.api().Tell(ctx, "a", "ghost-bot", "hi"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("to a name that never posted = %v", err)
	}
	if got, err := w.api().ProcessInbox(ctx, "ghost-bot"); err != nil || len(got) != 0 {
		t.Errorf("an empty inbox = %+v, %v", got, err)
	}
	if _, err := w.api().TellAsProcess(ctx, "deploy-bot", "a", strings.Repeat("x", store.NeighbourMessageMax+1)); !errors.Is(err, api.ErrBadMessage) {
		t.Errorf("too long = %v", err)
	}
	off := false
	w.d.opt.Config.Neighbours = &off
	if _, err := w.api().TellAsProcess(ctx, "deploy-bot", "a", "hi"); !errors.Is(err, api.ErrNeighboursOff) {
		t.Errorf("off, tell = %v", err)
	}
	if _, err := w.api().ProcessInbox(ctx, "deploy-bot"); !errors.Is(err, api.ErrNeighboursOff) {
		t.Errorf("off, inbox = %v", err)
	}
}
