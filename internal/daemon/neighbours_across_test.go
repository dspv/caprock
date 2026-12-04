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
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// Issue #1267: a project of several repositories has sessions that must
// coordinate from different checkouts on one computer. These sessions are
// named as a person would write them; the ids are long enough for a prefix.
const (
	idAlpha = "a1b2c3d4-alpha-shop"
	idBeta  = "b5e6f7a8-beta-shop"
	idSite  = "c9d0e1f2-site-copy"
	idClash = "d3e4f5a6-beta-site"
	idDocs1 = "eeee1111-docs-one"
	idDocs2 = "eeee2222-docs-two"
)

// acrossWorld is the neighbours' world with a second repository, "site",
// beside "shop": Alpha and Beta work in shop; Site copy, a second "Beta" and
// two sessions named "Docs" in site.
func acrossWorld(t *testing.T) (*nbWorld, string) {
	t.Helper()
	w := newNbWorld(t)
	site := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(filepath.Join(site, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.session(idAlpha, w.repo, "", "claude", "Alpha", "main", 30*time.Minute)
	w.session(idBeta, w.repo, "zen", "claude", "Beta", "main", 20*time.Minute)
	w.session(idSite, filepath.Join(site, "src"), "", "claude", "Site copy", "main", 25*time.Minute)
	w.session(idClash, site, "zen", "claude", "Beta", "main", 15*time.Minute)
	w.session(idDocs1, site, "", "claude", "Docs", "main", 10*time.Minute)
	w.session(idDocs2, site, "", "claude", "Docs", "main", 5*time.Minute)
	return w, site
}

// promptIn is what a UserPromptSubmit of session id, working in cwd, brings.
func (w *nbWorld) promptIn(id, cwd string) string {
	w.t.Helper()
	return recallOf(w.t, w.d.promptRecall(context.Background(), hookd.Payload{HookEventName: "UserPromptSubmit", SessionID: id, Cwd: cwd, Prompt: "carry on"}))
}

func (w *nbWorld) sentTo(id string) []store.NeighbourMessage {
	w.t.Helper()
	got, err := store.NeighbourMessagesOf(context.Background(), w.d.store.DB(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return got
}

// tell_session reaches a session in another checkout by its whole id, the
// start of one and its name; a session in the sender's checkout wins a
// name clash; a name that fits several sessions elsewhere names them and
// sends nothing; a part of a name reaches this checkout only.
func TestTellReachesAnotherCheckout(t *testing.T) {
	w, _ := acrossWorld(t)
	ctx := context.Background()
	for _, c := range []struct{ to, want string }{
		{idSite, idSite},
		{"c9d0e1", idSite},
		{"site COPY", idSite},
	} {
		out, err := w.api().Tell(ctx, idAlpha, c.to, "the API moved to /v2")
		if err != nil || len(out) != 1 || out[0].To != c.want || out[0].Repository != "site" || out[0].Status != "waiting" || !strings.Contains(out[0].Note, "repository site") {
			t.Fatalf("Tell to %q = %+v, %v", c.to, out, err)
		}
	}
	if got := w.sentTo(idSite); len(got) != 3 || got[0].Checkout != "" || got[0].From != idAlpha {
		t.Fatalf("stored = %+v, want three with no checkout", got)
	}

	// "Beta" is in shop and in site: shop's wins, and is told as a neighbour.
	out, err := w.api().Tell(ctx, idAlpha, "beta", "I take checkout.go")
	if err != nil || len(out) != 1 || out[0].To != idBeta || out[0].Repository != "" {
		t.Fatalf("a name clash = %+v, %v", out, err)
	}
	if got := w.sentTo(idBeta); len(got) != 1 || got[0].Checkout == "" {
		t.Errorf("a message inside one checkout lost it: %+v", got)
	}
	// From site, the same name means site's own.
	if out, err := w.api().Tell(ctx, idSite, "Beta", "hi"); err != nil || out[0].To != idClash {
		t.Errorf("from site, Beta = %+v, %v", out, err)
	}

	// Two "Docs" elsewhere, and two ids starting "eeee": candidates, nothing sent.
	for _, to := range []string{"Docs", "eeee"} {
		_, err := w.api().Tell(ctx, idAlpha, to, "which of you?")
		if !errors.Is(err, api.ErrAmbiguousSession) {
			t.Fatalf("Tell to %q = %v, want ambiguous", to, err)
		}
		for _, want := range []string{shortSession(idDocs1), shortSession(idDocs2), "repository site", `"Docs"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the answer for %q does not name %q: %v", to, want, err)
			}
		}
	}
	if len(w.sentTo(idDocs1))+len(w.sentTo(idDocs2)) != 0 {
		t.Error("an ambiguous tell sent something")
	}
	// A part of a name does not reach another repository.
	if _, err := w.api().Tell(ctx, idAlpha, "Site", "hi"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("a part of a name elsewhere = %v", err)
	}
}

// "all" is every neighbour in the sender's checkout and never more: a
// session alone in its checkout reaches nobody by it, however many run
// elsewhere.
func TestTellAllStaysInTheCheckout(t *testing.T) {
	w, _ := acrossWorld(t)
	ctx := context.Background()
	out, err := w.api().Tell(ctx, idAlpha, "all", "standup: I am on checkout")
	if err != nil || len(out) != 1 || out[0].To != idBeta {
		t.Fatalf("all from shop = %+v, %v", out, err)
	}
	solo := filepath.Join(t.TempDir(), "solo")
	if err := os.MkdirAll(filepath.Join(solo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.session("f0f0f0f0-solo", solo, "", "claude", "Solo", "main", time.Minute)
	if _, err := w.api().Tell(ctx, "f0f0f0f0-solo", "all", "anyone?"); !errors.Is(err, api.ErrNotANeighbour) {
		t.Errorf("all from a lone session = %v", err)
	}
	for _, id := range []string{idSite, idClash, idDocs1, idDocs2} {
		if got := w.sentTo(id); len(got) != 0 {
			t.Errorf("all reached %s: %+v", id, got)
		}
	}
}

// A message across checkouts names where it came from — the sender's name,
// whole session id and repository — at the recipient's hook, and a reply to
// that id reaches the sender the same way. The recipient, alone in its
// checkout, is given no awareness block for it, before or after.
func TestAcrossMessageNamesItsOriginAndTheReplyReturns(t *testing.T) {
	w, _ := acrossWorld(t)
	ctx := context.Background()
	// Every session in site has neighbours there; a third repository holds
	// a session with none.
	docs := filepath.Join(t.TempDir(), "handbook")
	if err := os.MkdirAll(filepath.Join(docs, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	const idBook = "abab0000-handbook"
	w.session(idBook, docs, "", "claude", "Handbook", "main", time.Minute)
	if got := w.promptIn(idBook, docs); got != "" {
		t.Fatalf("a session with no neighbour in its checkout is told: %q", got)
	}

	if _, err := w.api().Tell(ctx, idAlpha, idBook, "please document the /v2 API"); err != nil {
		t.Fatal(err)
	}
	got := w.promptIn(idBook, docs)
	for _, want := range []string{`From "Alpha" (session ` + idAlpha + `; Claude Code on own sign-in; repository shop)`, "another repository", "not from the user",
		"please document the /v2 API", "give to its session id"} {
		if !strings.Contains(got, want) {
			t.Errorf("the handed-over message has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "are working in this repository right now") {
		t.Errorf("a session with no neighbour got an awareness block:\n%s", got)
	}
	if again := w.promptIn(idBook, docs); again != "" {
		t.Errorf("delivered twice: %q", again)
	}

	// The reply, to the id the message gave, reaches Alpha after a tool call.
	out, err := w.api().Tell(ctx, idBook, idAlpha, "done, see handbook/api.md")
	if err != nil || out[0].To != idAlpha || out[0].Repository != "shop" {
		t.Fatalf("reply = %+v, %v", out, err)
	}
	reply := w.tool("PostToolUse", idAlpha, "", "Bash", "")
	if !strings.Contains(reply, "done, see handbook/api.md") || !strings.Contains(reply, "repository handbook") || !strings.Contains(reply, idBook) {
		t.Errorf("Alpha's tool call does not carry the reply: %q", reply)
	}

	// Shop's notes are shop's: Alpha's own view holds its messages with
	// handbook, each side's repository named; Beta's holds none of them.
	v, err := w.api().View(ctx, idAlpha, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Notes) != 2 || v.Notes[0].Text != "done, see handbook/api.md" || v.Notes[0].FromRepository != "handbook" || v.Notes[0].ToRepository != "shop" {
		t.Errorf("Alpha's notes = %+v", v.Notes)
	}
	if v, _ := w.api().View(ctx, idBeta, "", "", ""); len(v.Notes) != 0 {
		t.Errorf("Beta sees another session's messages to another repository: %+v", v.Notes)
	}
	if v, _ := w.api().View(ctx, idAlpha, "", "handbook", ""); len(v.Notes) != 1 {
		t.Errorf("a query keeps %d notes, want 1: %+v", len(v.Notes), v.Notes)
	}
}

// An agent whose hooks take no context reads a message from another
// checkout with inbox, its repository named.
func TestAcrossMessageThroughTheInbox(t *testing.T) {
	w, site := acrossWorld(t)
	ctx := context.Background()
	w.session("cdcd0000-codex-site", site, "", "codex", "Codex in site", "main", time.Minute)
	out, err := w.api().Tell(ctx, idAlpha, "Codex in site", "rebuild the docs")
	if err != nil || out[0].Repository != "site" || !strings.Contains(out[0].Note, "inbox") {
		t.Fatalf("Tell = %+v, %v", out, err)
	}
	got, err := w.api().Inbox(ctx, "cdcd0000-codex-site")
	if err != nil || len(got) != 1 || got[0].FromName != "Alpha" || got[0].FromRepository != "shop" || got[0].ToRepository != "site" {
		t.Fatalf("Inbox = %+v, %v", got, err)
	}
	if got, _ := w.api().Inbox(ctx, "cdcd0000-codex-site"); len(got) != 0 {
		t.Errorf("inbox twice: %+v", got)
	}
}

// A session Caprock started in another checkout, at its prompt, has the
// message typed in, marked as coming from another repository and naming
// the sender's whole id; one the user started never is (rule 7).
func TestAcrossWakeOnlyCaprockStarted(t *testing.T) {
	w, _ := acrossWorld(t)
	ctx := context.Background()
	fw := &fakeWaker{typed: true}
	w.d.neigh.wake = fw
	if out, err := w.api().Tell(ctx, idAlpha, idSite, "ping"); err != nil || out[0].Status != "waiting" || len(fw.calls) != 0 {
		t.Fatalf("a session the user started was woken: %+v %v %v", out, err, fw.calls)
	}
	if err := store.MarkOwned(ctx, w.d.store.DB(), idSite, "", "claude", 0); err != nil {
		t.Fatal(err)
	}
	w.d.forgetLive()
	out, err := w.api().Tell(ctx, idAlpha, idSite, "pong")
	if err != nil || out[0].Status != "delivered" || len(fw.calls) != 1 {
		t.Fatalf("an idle session Caprock started was not woken: %+v %v %v", out, err, fw.calls)
	}
	for _, want := range []string{idSite + "|" + viaNeighbourElsewhere + "|", "repository shop", idAlpha, "pong"} {
		if !strings.Contains(fw.calls[0], want) {
			t.Errorf("typed %q, without %q", fw.calls[0], want)
		}
	}
}

// The hook path keeps its bound: whether a message waits is asked of the
// counts held in memory, which a tell across checkouts keeps as one inside
// a checkout does. A row written behind the daemon's back (as no tell ever
// is) is not seen at a tool call with nothing counted — the hook did not
// ask the database — and a counted message from elsewhere is.
func TestAcrossWaitingIsCountedInMemory(t *testing.T) {
	w, _ := acrossWorld(t)
	ctx := context.Background()
	if got := w.tool("PostToolUse", idSite, "", "Bash", ""); got != "" {
		t.Fatalf("nothing waits, yet: %q", got) // and the counts are now held
	}
	if _, err := store.AddNeighbourMessage(ctx, w.d.store.DB(), store.NeighbourMessage{Ts: w.clock().UnixMilli(), From: idAlpha, To: idSite, Text: "behind its back"}); err != nil {
		t.Fatal(err)
	}
	if got := w.tool("PostToolUse", idSite, "", "Bash", ""); got != "" {
		t.Fatalf("a tool call with nothing counted read the database: %q", got)
	}
	if _, err := w.api().Tell(ctx, idAlpha, idSite, "counted"); err != nil {
		t.Fatal(err)
	}
	if got := w.tool("PostToolUse", idSite, "", "Bash", ""); !strings.Contains(got, "counted") || !strings.Contains(got, "repository shop") {
		t.Errorf("a counted message from another checkout was not handed over: %q", got)
	}
}

// neighbours lists this checkout by default, exactly as before; with scope
// "computer" it adds every live session of the other checkouts, each with
// its repository, never this session or its own neighbours.
func TestNeighboursViewWithTheComputerScope(t *testing.T) {
	w, site := acrossWorld(t)
	ctx := context.Background()
	v, err := w.api().View(ctx, idAlpha, "", "", "")
	if err != nil || len(v.Neighbours) != 1 || v.Neighbours[0].SessionID != idBeta || v.Elsewhere != nil || v.Neighbours[0].Repository != "" {
		t.Fatalf("default view = %+v, %v", v, err)
	}
	w.prompt(idSite, "copy for the pricing page")
	v, err = w.api().View(ctx, idAlpha, "", "", api.ScopeComputer)
	if err != nil || len(v.Neighbours) != 1 {
		t.Fatalf("computer view = %+v, %v", v, err)
	}
	ids := map[string]api.Neighbour{}
	for _, n := range v.Elsewhere {
		ids[n.SessionID] = n
		if n.Repository != "site" || n.Checkout != store.CheckoutOf(site) {
			t.Errorf("%s names %q at %q", n.SessionID, n.Repository, n.Checkout)
		}
	}
	if len(v.Elsewhere) != 4 || ids[idSite].Doing != "copy for the pricing page" || ids[idSite].Name != "Site copy" {
		t.Errorf("elsewhere = %+v", v.Elsewhere)
	}
	for _, not := range []string{idAlpha, idBeta} {
		if _, ok := ids[not]; ok {
			t.Errorf("elsewhere lists %s of this checkout", not)
		}
	}
}

// repoName splits a checkout written with "/" on every OS, a drive's
// included.
func TestRepoName(t *testing.T) {
	for in, want := range map[string]string{"/Users/me/dev/site": "site", "C:/Users/me/dev/shop": "shop", "": ""} {
		if got := repoName(in); got != want {
			t.Errorf("repoName(%q) = %q, want %q", in, got, want)
		}
	}
}
