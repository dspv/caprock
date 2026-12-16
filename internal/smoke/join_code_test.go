//go:build smoke

package smoke

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
)

// ADR-108 amended 2026-12-15 end to end: a new computer shows a short code,
// the computer the user works on types it, and the two are linked. Two real
// daemons, each in its own home and data directory, on its own port, and a
// relay in this test on loopback (relaysrv — never the hosted one); both
// have that relay chosen and access from anywhere off, as after an install.
// Checked, in order:
//
//   - the new computer shows a code at the relay (POST /v1/machines/join-code);
//   - a code with the right nameplate and a wrong password is refused on the
//     computer it was typed on (403), no key is made there, and the new
//     computer counts one wrong try and keeps waiting;
//   - the right code links them: the computer that typed it made a join key,
//     the new one joined with it by itself (access from anywhere on there,
//     the first computer allowed and bound to its key), and the first one
//     reaches it with no Allow pressed;
//   - neither the code nor its password is in either daemon's log or any file
//     under either computer's home or data directory.
func TestTwoDaemonsLinkWithACode(t *testing.T) {
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	bin := filepath.Join(root, "bin")
	nHome, nData := filepath.Join(root, "new-home"), filepath.Join(root, "new-data")
	mHome, mData := filepath.Join(root, "main-home"), filepath.Join(root, "main-data")
	for _, d := range []string{bin, nHome, nData, mHome, mData} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	caprock := filepath.Join(bin, "caprock"+exe)
	goBuild(t, caprock, "./cmd/caprock")
	t.Cleanup(func() {
		killHolders(t, nData)
		killHolders(t, mData)
		if runtime.GOOS == "windows" {
			time.Sleep(2 * time.Second)
		}
	})

	relay := startRelay(t, "127.0.0.1:0")
	relayURL := "ws://" + relay.addr
	nPort, mPort := freePort(t), freePort(t)
	nBase := "http://127.0.0.1:" + strconv.Itoa(nPort)
	mBase := "http://127.0.0.1:" + strconv.Itoa(mPort)
	nEnv := freshMachineEnv(t, bin, nHome, nData)
	mEnv := freshMachineEnv(t, bin, mHome, mData)
	newer := startBinary(t, caprock, nEnv, nPort, nData, "new")
	main := startBinary(t, caprock, mEnv, mPort, mData, "main")
	logs := func() string { return "\nnew log:\n" + newer.log() + "\nmain log:\n" + main.log() }

	for _, base := range []string{nBase, mBase} {
		post(t, base+"/v1/pair/remote", `{"on":false,"relay":"`+relayURL+`"}`)
	}

	// The new computer shows a code, and waits at the relay: from the first
	// open's *I use Caprock on another computer*, so it joins (ChooseHost).
	type codeState struct {
		State       string `json:"state"`
		Code        string `json:"code"`
		RelayStatus string `json:"relay_status"`
		Wrong       int    `json:"wrong"`
		From        string `json:"from"`
		Error       string `json:"error"`
		Joined      *struct {
			ControllerName string `json:"controller_name"`
		} `json:"joined"`
	}
	var shown codeState
	if code := callJSON(t, "POST", nBase+"/v1/machines/join-code", `{"join":true}`, &shown); code != 200 || shown.State != "waiting" || shown.Code == "" {
		t.Fatalf("show a code: %d %+v%s", code, shown, logs())
	}
	waitCodeState := func(what string, ok func(codeState) bool) codeState {
		t.Helper()
		var st codeState
		deadline := time.Now().Add(90 * time.Second)
		for {
			st = codeState{}
			getJSONAt(t, nBase+"/v1/machines/join-code", &st)
			if ok(st) {
				return st
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: the code stands %+v%s", what, st, logs())
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	waitCodeState("reaching the relay", func(s codeState) bool { return s.State == "waiting" && s.RelayStatus == "online" })

	// A wrong password under the right nameplate: refused where it was typed.
	c, err := remote.ParseJoinCode(shown.Code)
	if err != nil {
		t.Fatal(err)
	}
	wrongPw := []byte(c.Password)
	if wrongPw[0] == 'A' {
		wrongPw[0] = 'B'
	} else {
		wrongPw[0] = 'A'
	}
	wrong := remote.JoinCode{Nameplate: c.Nameplate, Password: string(wrongPw)}.String()
	var refused struct {
		Error string `json:"error"`
	}
	if code := callJSON(t, "POST", mBase+"/v1/machines/add-by-code", `{"code":"`+wrong+`"}`, &refused); code != 403 || !strings.Contains(refused.Error, "did not match") {
		t.Fatalf("a wrong code: %d %+v%s", code, refused, logs())
	}
	var key struct {
		State string `json:"state"`
	}
	getJSONAt(t, mBase+"/v1/machines/join-key", &key)
	if key.State != "none" {
		t.Fatalf("a wrong code made a key: %+v", key)
	}
	waitCodeState("counting the wrong try", func(s codeState) bool { return s.State == "waiting" && s.Wrong == 1 })

	// The right code, typed the way a person might.
	var added struct {
		Name  string `json:"name"`
		State string `json:"state"`
	}
	if code := callJSON(t, "POST", mBase+"/v1/machines/add-by-code", `{"code":"`+strings.ToLower(strings.ReplaceAll(shown.Code, "-", " "))+`"}`, &added); code != 200 || added.Name == "" {
		t.Fatalf("the right code: %d %+v%s", code, added, logs())
	}
	joined := waitCodeState("joining", func(s codeState) bool { return s.State == "joined" || s.State == "failed" })
	if joined.State != "joined" || joined.Joined == nil || joined.Joined.ControllerName == "" || joined.From == "" || joined.Code != "" {
		t.Fatalf("after the right code: %+v%s", joined, logs())
	}

	// The new computer: access from anywhere on, the first computer allowed
	// and bound to its key.
	var here struct {
		Devices []struct {
			Kind    string `json:"kind"`
			Pending bool   `json:"pending"`
			Bound   bool   `json:"bound"`
		} `json:"devices"`
		Remote struct {
			Enabled bool `json:"enabled"`
		} `json:"remote"`
	}
	getJSONAt(t, nBase+"/v1/pair/state", &here)
	if !here.Remote.Enabled || len(here.Devices) != 1 || here.Devices[0].Kind != "machine" || here.Devices[0].Pending || !here.Devices[0].Bound {
		t.Fatalf("the new computer after the code: %+v%s", here, logs())
	}
	var list struct {
		Machines []machineStatus `json:"machines"`
	}
	if code := callJSON(t, "GET", mBase+"/v1/machines?check=1", "", &list); code != 200 || len(list.Machines) != 1 || list.Machines[0].Status != "online" {
		t.Fatalf("machines after the code: %d %+v%s", code, list, logs())
	}
	getJSONAt(t, mBase+"/v1/machines/join-key", &key)
	if key.State != "joined" {
		t.Fatalf("the key the code carried: %+v", key)
	}

	// The code and its password: in no log and no file.
	secrets := []string{shown.Code, strings.ReplaceAll(shown.Code, "-", ""), c.Password, string(wrongPw)}
	for _, s := range secrets {
		if strings.Contains(main.log(), s) || strings.Contains(newer.log(), s) {
			t.Fatalf("a daemon logged the code or its password %q", s)
		}
	}
	for _, dir := range []string{mHome, mData, nHome, nData} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // a file that vanished mid-walk holds nothing
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil //nolint:nilerr // a file held open (Windows) or vanished holds nothing we can read
			}
			for _, s := range secrets[:2] {
				if strings.Contains(string(raw), s) {
					t.Errorf("%s holds the code", p)
				}
			}
			return nil
		})
	}
	relay.stop()
	main.stop(t, true)
	newer.stop(t, true)
}

// ADR-108 amended 2026-12-16 end to end: the same Connect screen on both,
// and the code typed the other way — the computer the user works on shows its
// code, the new one types it. Two real daemons as above. Checked, in order:
//
//   - both fresh, nobody said it joins: the computer showing the code hosts
//     (ChooseHost's rule 5). The new computer types the main one's code and
//     is handed its join key (direction "join"), joins with it by itself
//     (access from anywhere on there, the main one allowed and bound), and the
//     main one reaches it with no Allow pressed;
//   - the main one, now linking another, shows a code and a Caprock from
//     before 2026-12-16 (played here by the peers package with no standing)
//     types it: refused with a pointer to an update or a key, nothing joined,
//     the code still waiting with that sentence on its screen;
//   - the main one types a code shown by a Caprock from before (a code desk
//     here with no standing): it hosts, as before;
//   - neither code is in either daemon's log or any file.
func TestTwoDaemonsLinkWithACodeTypedTheOtherWay(t *testing.T) {
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	bin := filepath.Join(root, "bin")
	nHome, nData := filepath.Join(root, "new-home"), filepath.Join(root, "new-data")
	mHome, mData := filepath.Join(root, "main-home"), filepath.Join(root, "main-data")
	for _, d := range []string{bin, nHome, nData, mHome, mData} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	caprock := filepath.Join(bin, "caprock"+exe)
	goBuild(t, caprock, "./cmd/caprock")
	t.Cleanup(func() {
		killHolders(t, nData)
		killHolders(t, mData)
		if runtime.GOOS == "windows" {
			time.Sleep(2 * time.Second)
		}
	})

	relay := startRelay(t, "127.0.0.1:0")
	relayURL := "ws://" + relay.addr
	nPort, mPort := freePort(t), freePort(t)
	nBase := "http://127.0.0.1:" + strconv.Itoa(nPort)
	mBase := "http://127.0.0.1:" + strconv.Itoa(mPort)
	newer := startBinary(t, caprock, freshMachineEnv(t, bin, nHome, nData), nPort, nData, "new")
	main := startBinary(t, caprock, freshMachineEnv(t, bin, mHome, mData), mPort, mData, "main")
	logs := func() string { return "\nnew log:\n" + newer.log() + "\nmain log:\n" + main.log() }
	for _, base := range []string{nBase, mBase} {
		post(t, base+"/v1/pair/remote", `{"on":false,"relay":"`+relayURL+`"}`)
	}

	type codeState struct {
		State       string `json:"state"`
		Code        string `json:"code"`
		RelayStatus string `json:"relay_status"`
		Wrong       int    `json:"wrong"`
		From        string `json:"from"`
		Notice      string `json:"notice"`
		Error       string `json:"error"`
		Joined      *struct {
			ControllerName string `json:"controller_name"`
		} `json:"joined"`
	}
	waitAt := func(base, what string, ok func(codeState) bool) codeState {
		t.Helper()
		var st codeState
		deadline := time.Now().Add(90 * time.Second)
		for {
			st = codeState{}
			getJSONAt(t, base+"/v1/machines/join-code", &st)
			if ok(st) {
				return st
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: the code stands %+v%s", what, st, logs())
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	// Both show a code, as both Connect screens do on open.
	var mainShown, newShown codeState
	if code := callJSON(t, "POST", mBase+"/v1/machines/join-code", `{"tools":[],"sign_ins":false}`, &mainShown); code != 200 || mainShown.Code == "" {
		t.Fatalf("the main one's code: %d %+v%s", code, mainShown, logs())
	}
	if code := callJSON(t, "POST", nBase+"/v1/machines/join-code", `{}`, &newShown); code != 200 || newShown.Code == "" {
		t.Fatalf("the new one's code: %d %+v%s", code, newShown, logs())
	}
	waitAt(mBase, "the main one reaching the relay", func(s codeState) bool { return s.State == "waiting" && s.RelayStatus == "online" })

	// The new computer types the main one's code: the main one hosts.
	var added struct {
		Name      string `json:"name"`
		Direction string `json:"direction"`
	}
	if code := callJSON(t, "POST", nBase+"/v1/machines/add-by-code", `{"code":"`+mainShown.Code+`"}`, &added); code != 200 || added.Direction != "join" || added.Name == "" {
		t.Fatalf("typing the main one's code: %d %+v%s", code, added, logs())
	}
	hosted := waitAt(mBase, "the main one handing its key", func(s codeState) bool { return s.State == "hosted" })
	if hosted.From == "" || hosted.Code != "" {
		t.Fatalf("the main one after the code: %+v%s", hosted, logs())
	}
	joined := waitAt(nBase, "the new one joining", func(s codeState) bool { return s.State == "joined" || s.State == "failed" })
	if joined.State != "joined" || joined.Joined == nil || joined.Joined.ControllerName == "" || joined.Code != "" {
		t.Fatalf("the new one after the code: %+v%s", joined, logs())
	}
	var here struct {
		Devices []struct {
			Kind    string `json:"kind"`
			Pending bool   `json:"pending"`
			Bound   bool   `json:"bound"`
		} `json:"devices"`
		Remote struct {
			Enabled bool `json:"enabled"`
		} `json:"remote"`
	}
	getJSONAt(t, nBase+"/v1/pair/state", &here)
	if !here.Remote.Enabled || len(here.Devices) != 1 || here.Devices[0].Kind != "machine" || here.Devices[0].Pending || !here.Devices[0].Bound {
		t.Fatalf("the new computer after typing the code: %+v%s", here, logs())
	}
	var list struct {
		Machines []machineStatus `json:"machines"`
	}
	if code := callJSON(t, "GET", mBase+"/v1/machines?check=1", "", &list); code != 200 || len(list.Machines) != 1 || list.Machines[0].Status != "online" {
		t.Fatalf("the main one's machines: %d %+v%s", code, list, logs())
	}
	var key struct {
		State string `json:"state"`
	}
	getJSONAt(t, mBase+"/v1/machines/join-key", &key)
	if key.State != "joined" {
		t.Fatalf("the main one's key: %+v", key)
	}

	// The main one now links another. A code it shows, typed by a Caprock
	// from before: refused, pointing at an update or a key.
	var again codeState
	if code := callJSON(t, "POST", mBase+"/v1/machines/join-code", `{}`, &again); code != 200 || again.Code == "" {
		t.Fatalf("another code: %d %+v", code, again)
	}
	waitAt(mBase, "the main one waiting again", func(s codeState) bool { return s.State == "waiting" && s.RelayStatus == "online" })
	madeOld, withdrawnOld := 0, 0
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := peers.SendCode(ctx, again.Code, peers.CodeSendOptions{
		Relays: []string{relayURL},
		Name:   "Old Caprock",
		Key: func() (string, error) {
			madeOld++
			_, jk, err := remote.MakeJoinKey(relayURL)
			return jk.String(), err
		},
		Withdraw: func() { withdrawnOld++ },
	})
	if err == nil || !strings.Contains(err.Error(), "use a key") || withdrawnOld != 1 {
		t.Fatalf("an older Caprock typing a linked one's code: %v (made %d, withdrawn %d)%s", err, madeOld, withdrawnOld, logs())
	}
	if st := waitAt(mBase, "the notice", func(s codeState) bool { return s.Notice != "" }); st.State != "waiting" || st.Wrong != 0 {
		t.Fatalf("the main one after an older typing side: %+v", st)
	}

	// A code shown by a Caprock from before, typed on the main one: it hosts.
	got := make(chan string, 1)
	oldCtx, oldStop := context.WithCancel(context.Background())
	defer oldStop()
	desk := peers.NewCodeDesk(peers.CodeOptions{
		Relay: func() string { return relayURL },
		Name:  "Old Mac",
		Base:  oldCtx,
		Use: func(_ context.Context, key string) (peers.Joined, error) {
			got <- key
			return peers.Joined{ControllerName: "main"}, nil
		},
	})
	defer desk.Close()
	old, err := desk.New()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for desk.State().RelayStatus != "online" {
		if time.Now().After(deadline) {
			t.Fatal("the older code never reached the relay")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if code := callJSON(t, "POST", mBase+"/v1/machines/add-by-code", `{"code":"`+old.Code+`"}`, &added); code != 200 || added.Direction != "host" || added.Name != "Old Mac" {
		t.Fatalf("typing an older Caprock's code: %d %+v%s", code, added, logs())
	}
	select {
	case k := <-got:
		if !strings.HasPrefix(k, remote.JoinKeyPrefix) {
			t.Fatalf("the older one was handed %q", k)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the older one was handed no key")
	}

	// No code in any log or file.
	secrets := []string{mainShown.Code, strings.ReplaceAll(mainShown.Code, "-", ""), newShown.Code, again.Code}
	for _, s := range secrets {
		if strings.Contains(main.log(), s) || strings.Contains(newer.log(), s) {
			t.Fatalf("a daemon logged a code %q", s)
		}
	}
	for _, dir := range []string{mHome, mData, nHome, nData} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // a file that vanished mid-walk holds nothing
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil //nolint:nilerr // a file held open (Windows) or vanished holds nothing we can read
			}
			for _, s := range secrets {
				if strings.Contains(string(raw), s) {
					t.Errorf("%s holds a code", p)
				}
			}
			return nil
		})
	}
	relay.stop()
	main.stop(t, true)
	newer.stop(t, true)
}
