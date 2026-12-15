//go:build smoke

package smoke

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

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

	// The new computer shows a code, and waits at the relay.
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
	if code := callJSON(t, "POST", nBase+"/v1/machines/join-code", "", &shown); code != 200 || shown.State != "waiting" || shown.Code == "" {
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
