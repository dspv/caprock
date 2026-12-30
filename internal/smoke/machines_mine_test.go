//go:build smoke

package smoke

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/telegram/telegramtest"
)

// box is one real daemon in its own home and data directory.
type mineBox struct {
	name, base string
	data       string
	env        []string
	p          *proc
}

// mineView is what the test reads of a daemon's computers.
type mineView struct {
	reaches []string // ids it lists as the user's own
	allowed int      // computers allowed on it
}

func (b mineBox) view(t *testing.T) mineView {
	t.Helper()
	var list struct {
		Machines []struct {
			ID   string `json:"id"`
			Mine bool   `json:"mine"`
		} `json:"machines"`
	}
	getJSONAt(t, b.base+"/v1/machines", &list)
	v := mineView{}
	for _, m := range list.Machines {
		if m.Mine {
			v.reaches = append(v.reaches, m.ID)
		}
	}
	var st struct {
		Devices []struct {
			Kind    string `json:"kind"`
			Pending bool   `json:"pending"`
		} `json:"devices"`
	}
	getJSONAt(t, b.base+"/v1/pair/state", &st)
	for _, d := range st.Devices {
		if d.Kind == "machine" && !d.Pending {
			v.allowed++
		}
	}
	return v
}

// *My computers* (ADR-067, amended 2026-12-29) on three real daemons: the
// laptop links the PC and the mini, as today, and ticks both as its own. Each
// then reaches both others with nobody touching the PC or the mini; ticking
// again changes nothing; a fourth, linked and not ticked, is reached by
// nobody but the laptop and reaches nobody; and the mini removed on the
// laptop is gone from the PC too, both ways.
func TestMyComputersReachEachOther(t *testing.T) {
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	caprock := filepath.Join(bin, "caprock"+exe)
	goBuild(t, caprock, "./cmd/caprock")
	relayURL := "ws://" + startRelay(t, "127.0.0.1:0").addr
	bot := telegramtest.New("7777:SMOKE-mine-token", "mine_bot")
	defer bot.Close()
	start := func(name string) mineBox {
		home, data := filepath.Join(root, name+"-home"), filepath.Join(root, name+"-data")
		for _, d := range []string{home, data} {
			if err := os.MkdirAll(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		port := freePort(t)
		env := append(daemonEnv(bin, home, data), "CAPROCK_SECRET_STORE=file", "CAPROCK_TELEGRAM_API="+bot.URL())
		b := mineBox{name: name, data: data, base: "http://127.0.0.1:" + strconv.Itoa(port), env: env, p: startBinary(t, caprock, env, port, data, name)}
		post(t, b.base+"/v1/pair/remote", `{"on":true,"relay":"`+relayURL+`"}`)
		waitRemoteOnline(t, b.base, b.p)
		return b
	}
	laptop, pc, mini, stand := start("laptop"), start("pc"), start("mini"), start("stand")
	linkFrom := func(a, b mineBox) string {
		out := runCLI(t, caprock, b.env, "pair", "--computer", "--no-wait")
		for _, f := range strings.Fields(out) {
			if !strings.Contains(f, "#/pair?") {
				continue
			}
			var st machineStatus
			if code := callJSON(t, "POST", a.base+"/v1/machines", `{"link":`+strconv.Quote(strings.Trim(f, "'"))+`}`, &st); code != 200 {
				t.Fatalf("linking %s: %d\n%s", b.name, code, a.p.log())
			}
			var ps struct {
				Devices []struct {
					ID      string `json:"id"`
					Pending bool   `json:"pending"`
				} `json:"devices"`
			}
			getJSONAt(t, b.base+"/v1/pair/state", &ps)
			for _, d := range ps.Devices {
				if d.Pending {
					post(t, b.base+"/v1/pair/devices/"+d.ID+"/allow", `{}`)
				}
			}
			return st.ID
		}
		t.Fatalf("%s printed no link:\n%s", b.name, out)
		return ""
	}
	link := func(b mineBox) string { return linkFrom(laptop, b) }
	pcID, miniID, standID := link(pc), link(mini), link(stand)
	// The PC already reaches the laptop, linked by hand: it has to learn that
	// the laptop is the user's own as well.
	linkFrom(pc, laptop)

	type answer struct {
		Links []struct {
			From         string `json:"from"`
			ToName       string `json:"to_name"`
			State, Error string
		} `json:"links"`
	}
	mine := func(want string) {
		t.Helper()
		var got answer
		code := callJSON(t, "POST", laptop.base+"/v1/machines/mine", `{"machines":["`+pcID+`","`+miniID+`"]}`, &got)
		if code != 200 || len(got.Links) != 4 {
			t.Fatalf("my computers: %d %+v\n%s", code, got, laptop.p.log())
		}
		for _, l := range got.Links {
			wantHere := want
			if l.From == pcID && l.ToName == "this computer" {
				wantHere = "already" // linked by hand above
			}
			if l.State != wantHere {
				t.Fatalf("a pair is %q (%s), want %q\nlaptop:\n%s\npc:\n%s\nmini:\n%s", l.State, l.Error, want, laptop.p.log(), pc.p.log(), mini.p.log())
			}
		}
	}
	mine("linked")
	mine("already")
	for _, b := range []mineBox{laptop, pc, mini} {
		if v := b.view(t); len(v.reaches) != 2 || v.allowed != 2 {
			t.Fatalf("%s reaches %v and lets %d in, want two and two", b.name, v.reaches, v.allowed)
		}
	}
	// Not only listed: the PC reads the mini through its own link.
	if code := callJSON(t, "GET", pc.base+"/v1/m/"+miniID+"/v1/sessions", "", nil); code != 200 {
		t.Fatalf("the PC reads the mini: %d\n%s", code, pc.p.log())
	}
	phoneReachesThemAll(t, laptop, pc, mini, pcID, miniID)
	agentsReachEachOther(t, laptop, pc, stand, pcID, standID)
	aFileGoesThroughThePCsBot(t, laptop, pc, bot, pcID, standID)
	if v := stand.view(t); len(v.reaches) != 0 || v.allowed != 1 {
		t.Fatalf("a computer nobody ticked reaches %v and lets %d in", v.reaches, v.allowed)
	}
	if v := pc.view(t); slices.Contains(v.reaches, standID) {
		t.Fatal("the PC reaches a computer nobody ticked")
	}

	var gone struct {
		Removed bool     `json:"removed"`
		Missed  []string `json:"missed"`
	}
	if code := callJSON(t, "DELETE", laptop.base+"/v1/machines/mine/"+miniID, "", &gone); code != 200 || !gone.Removed || len(gone.Missed) != 0 {
		t.Fatalf("removing the mini: %d %+v", code, gone)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		l, p, m := laptop.view(t), pc.view(t), mini.view(t)
		if len(l.reaches) == 1 && l.allowed == 1 && len(p.reaches) == 1 && p.allowed == 1 && m.allowed == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after the mini was removed: laptop %+v, pc %+v, mini %+v", l, p, m)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// phones is how many phones b lists.
func (b mineBox) phones(t *testing.T) (n int, id string) {
	t.Helper()
	var st struct {
		Devices []struct{ ID, Kind string } `json:"devices"`
	}
	getJSONAt(t, b.base+"/v1/pair/state", &st)
	for _, d := range st.Devices {
		if d.Kind != "machine" {
			n, id = n+1, d.ID
		}
	}
	return n, id
}

// A phone paired with the laptop reaches the PC and the mini once the user
// ticks it there, over channels of its own and with nothing scanned; before
// the tick it learns only how many there are; and the tick taken away removes
// it from both.
func phoneReachesThemAll(t *testing.T, laptop, pc, mini mineBox, pcID, miniID string) {
	t.Helper()
	phone, err := peers.Open(peers.Options{Dir: t.TempDir(), Name: "iPhone"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(phone.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	post(t, laptop.base+"/v1/pair/code", `{"role":"controller"}`)
	var st struct {
		Remote struct {
			Link string `json:"link"`
		} `json:"remote"`
	}
	getJSONAt(t, laptop.base+"/v1/pair/state", &st)
	home, err := phone.Pair(ctx, st.Remote.Link)
	if err != nil {
		t.Fatalf("pairing the phone with the laptop: %v", err)
	}
	type list struct {
		Allowed   bool                          `json:"allowed"`
		More      int                           `json:"more"`
		Computers []struct{ ID, Status string } `json:"computers"`
	}
	var before list
	if code := doJSON(t, phone, home.ID, "GET", "/v1/computers/mine", "", &before); code != 200 || before.Allowed || before.More != 2 || len(before.Computers) != 0 {
		t.Fatalf("a phone nobody ticked reads %d %+v", code, before)
	}
	if code := doJSON(t, phone, home.ID, "POST", "/v1/computers/mine/"+pcID+"/phone", "{}", nil); code != 403 {
		t.Fatalf("a phone nobody ticked got a link: %d", code)
	}
	_, id := laptop.phones(t)
	if code := callJSON(t, "PUT", laptop.base+"/v1/pair/devices/"+id+"/computers", `{"on":true}`, nil); code != 200 {
		t.Fatalf("the tick: %d", code)
	}
	var after list
	if code := doJSON(t, phone, home.ID, "GET", "/v1/computers/mine", "", &after); code != 200 || !after.Allowed || len(after.Computers) != 2 {
		t.Fatalf("a ticked phone reads %d %+v", code, after)
	}
	for _, far := range []string{pcID, miniID} {
		// Asked twice, as a phone that lost the first answer would.
		for range 2 {
			var got struct {
				Link string `json:"link"`
			}
			if code := doJSON(t, phone, home.ID, "POST", "/v1/computers/mine/"+far+"/phone", "{}", &got); code != 200 {
				t.Fatalf("a link to %s: %d\n%s", far, code, laptop.p.log())
			}
			if _, err := phone.Pair(ctx, got.Link); err != nil {
				t.Fatalf("pairing with %s: %v", far, err)
			}
		}
		if code := doJSON(t, phone, far, "GET", "/v1/sessions", "", nil); code != 200 {
			t.Fatalf("the phone reads %s: %d", far, code)
		}
	}
	for _, b := range []mineBox{pc, mini} {
		if n, _ := b.phones(t); n != 1 {
			t.Fatalf("%s lists %d phones, want one", b.name, n)
		}
	}
	var off struct {
		Missed []string `json:"missed"`
	}
	if code := callJSON(t, "PUT", laptop.base+"/v1/pair/devices/"+id+"/computers", `{"on":false}`, &off); code != 200 || len(off.Missed) != 0 {
		t.Fatalf("the tick taken away: %d %+v", code, off)
	}
	for _, b := range []mineBox{pc, mini} {
		if n, _ := b.phones(t); n != 0 {
			t.Fatalf("%s still lists the phone", b.name)
		}
	}
	if n, _ := laptop.phones(t); n != 1 {
		t.Fatal("the laptop lost its own phone")
	}
}

// agentsReachEachOther has a session on the laptop message one on the PC and
// be answered, through the relay, and checks what stays closed.
func agentsReachEachOther(t *testing.T, laptop, pc, stand mineBox, pcID, standID string) {
	t.Helper()
	const asker, builder = "aaaa1111-asker", "bbbb2222-builder"
	begin := func(b mineBox, id string) {
		body, _ := json.Marshal(map[string]string{"session_id": id, "hook_event_name": "SessionStart", "source": "startup", "cwd": t.TempDir()})
		postHook(t, b.base, b.data, string(body))
	}
	begin(laptop, asker)
	begin(pc, builder)

	type message struct {
		From         string `json:"from"`
		FromComputer string `json:"from_computer"`
		Text         string `json:"text"`
	}
	tell := func(b mineBox, from, to, text string) (int, string) {
		var out struct {
			Error string `json:"error"`
		}
		code := callJSON(t, "POST", b.base+"/v1/neighbours/tell", `{"from":`+strconv.Quote(from)+`,"to":`+strconv.Quote(to)+`,"text":`+strconv.Quote(text)+`}`, &out)
		return code, out.Error
	}
	inbox := func(b mineBox, id string) []message {
		var out struct {
			Messages []message `json:"messages"`
		}
		if code := callJSON(t, "POST", b.base+"/v1/neighbours/inbox", `{"session":"`+id+`"}`, &out); code != 200 {
			t.Fatalf("%s inbox: %d\n%s", b.name, code, b.p.log())
		}
		return out.Messages
	}
	if code, why := tell(laptop, asker, builder, "the API moved to /v2"); code != 200 {
		t.Fatalf("a message to the PC: %d %s\n%s\n%s", code, why, laptop.p.log(), pc.p.log())
	}
	got := inbox(pc, builder)
	if len(got) != 1 || got[0].From != asker || got[0].FromComputer == "" || got[0].Text != "the API moved to /v2" {
		t.Fatalf("the PC's session has %+v", got)
	}
	if code, why := tell(pc, builder, got[0].From, "seen"); code != 200 {
		t.Fatalf("the answer: %d %s\n%s", code, why, pc.p.log())
	}
	if got := inbox(laptop, asker); len(got) != 1 || got[0].Text != "seen" {
		t.Fatalf("the asker has %+v", got)
	}

	// Not started by Caprock there: refused at once, nothing for the user to approve.
	if code := callJSON(t, "POST", laptop.base+"/v1/handovers", `{"from":"`+asker+`","to":"`+builder+`","task":"Run the tests."}`, nil); code != 409 {
		t.Fatalf("a hand-over to a session Caprock did not start there: %d, want 409", code)
	}
	// Linked but not ticked: nothing goes to it or comes from it, neither a
	// name in the list, nor a message, nor a task.
	const away = "cccc3333-away"
	begin(stand, away)
	var view struct {
		Computers []struct {
			ID       string `json:"id"`
			Sessions []struct {
				ID string `json:"session_id"`
			} `json:"sessions"`
		} `json:"computers"`
	}
	getJSONAt(t, laptop.base+"/v1/neighbours?scope=computers&session="+asker, &view)
	if len(view.Computers) != 2 {
		t.Fatalf("the laptop asks %+v, want the PC and the mini", view.Computers)
	}
	for _, c := range view.Computers {
		if c.ID == standID {
			t.Fatal("the laptop asked a computer nobody ticked who is live on it")
		}
	}
	view.Computers = nil
	getJSONAt(t, stand.base+"/v1/neighbours?scope=computers&session="+away, &view)
	if len(view.Computers) != 0 {
		t.Fatalf("a computer nobody ticked sees %+v", view.Computers)
	}
	for _, c := range []struct {
		from     mineBox
		id, goal string
	}{{laptop, asker, away}, {stand, away, asker}} {
		if code, why := tell(c.from, c.id, c.goal, "hello"); code != 404 {
			t.Fatalf("a message from %s: %d %s, want 404", c.from.name, code, why)
		}
		if code := callJSON(t, "POST", c.from.base+"/v1/handovers", `{"from":"`+c.id+`","to":"`+c.goal+`","task":"Run the tests."}`, nil); code != 404 {
			t.Fatalf("a hand-over from %s: %d, want 404", c.from.name, code)
		}
	}
	if got := inbox(stand, away); len(got) != 0 {
		t.Fatalf("a computer nobody ticked received %+v", got)
	}
	// A computer nobody ticked answers nothing, and no local client states
	// an approval through the proxy.
	if code := callJSON(t, "GET", laptop.base+"/v1/m/"+standID+"/v1/computers/sessions", "", nil); code != 403 {
		t.Fatalf("%s said who is live on it: %d, want 403", stand.name, code)
	}
	for _, p := range []string{"handovers", "tell"} {
		if code := callJSON(t, "POST", laptop.base+"/v1/m/"+pcID+"/v1/computers/"+p, `{}`, nil); code != 403 {
			t.Fatalf("%s through the proxy: %d, want 403", p, code)
		}
	}
}

// aFileGoesThroughThePCsBot sends a file made on the laptop to the chat paired
// on the PC, the largest one taken, whole; a computer that does not have the
// laptop as its user's own refuses it.
func aFileGoesThroughThePCsBot(t *testing.T, laptop, pc mineBox, bot *telegramtest.Bot, pcID, standID string) {
	t.Helper()
	file := bytes.Repeat([]byte("%PDF-1.7 \x00\xff"), (10<<20)/12)
	send := func(machine string) (int, string) {
		body, _ := json.Marshal(map[string]any{"name": "Überblick.pdf", "data": base64.StdEncoding.EncodeToString(file), "caption": "the report", "machine": machine})
		var out struct {
			Error string `json:"error"`
		}
		code := callJSON(t, "POST", laptop.base+"/v1/telegram/document", string(body), &out)
		return code, out.Error
	}
	if code, why := send(pcID); code != 409 {
		t.Fatalf("no bot on the PC yet: %d %s", code, why)
	}
	if code := callJSON(t, "PUT", pc.base+"/v1/telegram/token", `{"token":"`+bot.Token+`"}`, nil); code != 200 {
		t.Fatalf("the PC's bot: %d", code)
	}
	var st struct {
		ChatSet bool `json:"chat_set"`
		Pairing struct {
			Code string `json:"code"`
		} `json:"pairing"`
	}
	callJSON(t, "POST", pc.base+"/v1/telegram/pair", "", &st)
	bot.Say(4242, "Owner", "/start "+st.Pairing.Code)
	for deadline := time.Now().Add(20 * time.Second); !st.ChatSet; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the chat was not paired\n%s", pc.p.log())
		}
		getJSONAt(t, pc.base+"/v1/telegram", &st)
	}
	if code, why := send(""); code != 409 {
		t.Fatalf("no computer named and none sent through: %d %s", code, why)
	}
	if code, why := send(standID); code != 409 || !strings.Contains(why, "My computers") {
		t.Fatalf("a computer that does not have the laptop as its own: %d %s", code, why)
	}
	if code, why := send(pcID); code != 200 {
		t.Fatalf("through the PC: %d %s\n%s\n%s", code, why, laptop.p.log(), pc.p.log())
	}
	n := 0
	for _, s := range bot.Sent() {
		if s.Method == "sendDocument" {
			n++
			if s.ChatID != "4242" || s.FileName != "Überblick.pdf" || !strings.HasPrefix(s.Text, "🖥 ") || !strings.HasSuffix(s.Text, "\nthe report") || !bytes.Equal(s.Document, file) {
				t.Fatalf("the chat got %q with %q, %d bytes of %d, in %s", s.FileName, s.Text, len(s.Document), len(file), s.ChatID)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d files reached the chat, want one", n)
	}
}
