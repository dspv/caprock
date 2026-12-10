//go:build smoke

package smoke

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ADR-108 end to end, the check that a brand-new computer joins with one key
// (CI runs it as its own step on Windows, macOS and Linux). Two real daemons,
// each in its own home, data directory and, on Windows, its own
// %APPDATA%/%LOCALAPPDATA%, on its own port, and a relay in this test on
// loopback (relaysrv — never the hosted one). The new computer has no claude,
// no relay chosen and access from anywhere off: what an install leaves.
//
// The computer the user works on makes a key (`caprock machines key`, access
// from anywhere off there too); the new computer runs the real `caprock join
// <key>`. Checked, in order:
//
//   - text that is not a key is refused with a plain message, and changes
//     nothing on the new computer (access from anywhere stays off);
//   - the join succeeds, says what it did, and the first computer reaches the
//     new one with no Allow pressed;
//   - the key was made with a plan (ADR-108 amended 2026-12-10): the bypass
//     warning accepted, as `--accept-bypass` said, and a repository to clone
//     that cannot be reached. The first computer's daemon drives both there
//     by itself; `caprock join` waits, prints one line per step — the
//     acceptance done, the clone failed and why — and ends on "Done. You can
//     close this window"; the new computer's bypass consent is recorded, and
//     the first computer's page reads the same steps, over. No tool is
//     installed here: that would run winget or Homebrew on a CI runner (the
//     per-user installs are unit-tested in internal/userinstall);
//   - the key works once: a second `caprock join` with it fails, saying to
//     make a new one;
//   - a key with a mistyped secret is refused by the computer that made it;
//   - an expired key fails saying so. Expiry and Withdraw end a key the same
//     way — the rendezvous context ends and the host leaves the relay
//     (peers.JoinDesk.start) — so a withdrawn key stands in for one fifteen
//     minutes old;
//   - no key, nor the secret inside it, is in either daemon's log, in any
//     `caprock join` output, or in any file under either computer's home or
//     data directory.
func TestTwoDaemonsJoinWithAKey(t *testing.T) {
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

	// Every `caprock join` output, searched for keys at the end.
	var joinOut []string
	join := func(key string) (string, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, caprock, "join", key)
		cmd.Env = nEnv
		b, err := cmd.CombinedOutput()
		joinOut = append(joinOut, string(b))
		return string(b), err
	}
	mustFail := func(what, key string, wants ...string) {
		t.Helper()
		out, err := join(key)
		if err == nil || strings.Contains(out, "Joined.") {
			t.Fatalf("%s joined: %v\n%s%s", what, err, out, logs())
		}
		low := strings.ToLower(out)
		for _, w := range wants {
			if !strings.Contains(low, strings.ToLower(w)) {
				t.Fatalf("%s: `caprock join` did not say %q:\n%s%s", what, w, out, logs())
			}
		}
	}
	remoteOn := func() bool {
		t.Helper()
		var st struct {
			Remote struct {
				Enabled bool `json:"enabled"`
			} `json:"remote"`
		}
		getJSONAt(t, nBase+"/v1/pair/state", &st)
		return st.Remote.Enabled
	}

	// Not a key: refused before anything is switched on.
	mustFail("text that is not a key", "hello-not-a-key", "not a join key", "Settings → Computers")
	mustFail("a cut-off key", "cj1-AAAA", "not a join key")
	for _, out := range joinOut {
		if strings.Contains(out, "Joining") {
			t.Fatalf("`caprock join` said it was joining with text that is no key:\n%s", out)
		}
	}
	if remoteOn() {
		t.Fatalf("a refused key turned on access from anywhere on the new computer%s", logs())
	}

	// On the computer the user works on: its relay chosen, access from
	// anywhere left off; then a key, from the command line.
	post(t, mBase+"/v1/pair/remote", `{"on":false,"relay":"`+relayURL+`"}`)
	// A repository nobody can reach: its clone fails at once, on every OS,
	// with no network and no credential prompt.
	unreachable := "https://127.0.0.1:1/o/app.git"
	key := makeJoinKey(t, caprock, mEnv, "--accept-bypass", "--repo", unreachable)
	waitJoinDesk(t, mBase, main)
	var bypass struct {
		Accepted bool `json:"claude_bypass_accepted"`
	}
	getJSONAt(t, nBase+"/v1/status", &bypass)
	if bypass.Accepted {
		t.Fatal("the new computer starts with the bypass warning accepted")
	}

	// On the new computer: one command, which waits for the setup.
	joined, err := join(key)
	if err != nil {
		t.Fatalf("caprock join: %v\n%s%s", err, joined, logs())
	}
	for _, want := range []string{
		"Joined.", "can now start and watch agents on this computer",
		"What this did here:", "turned on access from anywhere, through " + relayURL, "allowed", "no secret or token came with the key",
		"To undo the link: `caprock machines revoke",
		"Setting this computer up from", "(2 steps)",
		"  [ok] Claude Code's bypass warning: Accepted, as you ticked when making the key\n",
		"  [failed] Clone app: ",
		"1 step(s) did not finish",
		"Done. You can close this window; the rest is on the main computer.",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("`caprock join` did not say %q:\n%s%s", want, joined, logs())
		}
	}
	// One line per step: git's several lines are said as its last.
	for _, l := range strings.Split(joined, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "fatal:") || strings.HasPrefix(strings.TrimSpace(l), "Cloning into") {
			t.Fatalf("a step's line ran over several:\n%s", joined)
		}
	}
	getJSONAt(t, nBase+"/v1/status", &bypass)
	if !bypass.Accepted {
		t.Fatalf("the ticked bypass warning was not accepted on the new computer%s", logs())
	}

	// The new computer: access from anywhere on, at the key's relay, and the
	// computer that made the key allowed there and bound to its key.
	var here struct {
		Devices []struct {
			Kind    string `json:"kind"`
			Pending bool   `json:"pending"`
			Bound   bool   `json:"bound"`
			Role    string `json:"role"`
		} `json:"devices"`
		Remote struct {
			Enabled bool   `json:"enabled"`
			Relay   string `json:"relay"`
		} `json:"remote"`
	}
	getJSONAt(t, nBase+"/v1/pair/state", &here)
	if !here.Remote.Enabled || here.Remote.Relay != relayURL || len(here.Devices) != 1 || here.Devices[0].Kind != "machine" || here.Devices[0].Pending || !here.Devices[0].Bound || here.Devices[0].Role != "controller" {
		t.Fatalf("the new computer after the join: %+v", here)
	}

	// The computer the user works on reaches it, with no Allow pressed, and
	// `caprock machines` there lists it.
	var list struct {
		Machines []machineStatus `json:"machines"`
	}
	if code := callJSON(t, "GET", mBase+"/v1/machines?check=1", "", &list); code != 200 || len(list.Machines) != 1 || list.Machines[0].Status != "online" || list.Machines[0].Role != "controller" {
		t.Fatalf("machines after the join: %d %+v%s", code, list, logs())
	}
	id := list.Machines[0].ID
	var after struct {
		State   string         `json:"state"`
		Machine *machineStatus `json:"machine"`
	}
	getJSONAt(t, mBase+"/v1/machines/join-key", &after)
	if after.State != "joined" || after.Machine == nil || after.Machine.ID != id {
		t.Fatalf("the key after the join: %+v", after)
	}
	if code := callJSON(t, "GET", mBase+"/v1/m/"+id+"/v1/sessions", "", nil); code != 200 {
		t.Fatalf("read the new computer's sessions: %d", code)
	}
	if ls := runCLI(t, caprock, mEnv, "machines"); !strings.Contains(ls, id) {
		t.Fatalf("`caprock machines` does not list the new computer %s:\n%s", id, ls)
	}
	// Its page here reads the same steps, over.
	var setup struct {
		Done  bool `json:"done"`
		Steps []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"steps"`
	}
	getJSONAt(t, mBase+"/v1/machines/"+id+"/join-setup", &setup)
	if !setup.Done || len(setup.Steps) != 2 || setup.Steps[0].ID != "bypass" || setup.Steps[0].State != "ok" || setup.Steps[1].State != "failed" {
		t.Fatalf("the first computer's view of the setup: %+v", setup)
	}

	// Single use: the spent key is refused, and the message says what to do.
	// Which words depends on whether the rendezvous has left the relay yet
	// (peers.ErrJoinGone) or still answers (JoinDesk.check); both are plain.
	mustFail("the spent key", key, "make a new")
	if out := joinOut[len(joinOut)-1]; !strings.Contains(out, "was used") && !strings.Contains(out, "no longer works") {
		t.Fatalf("the spent key's refusal does not say it was used:\n%s", out)
	}

	// A mistyped key: the right computer, the wrong secret. Its computer
	// refuses it, and the key stays open for the right one.
	key2 := makeJoinKey(t, caprock, mEnv)
	waitJoinDesk(t, mBase, main)
	typo := mistypeSecret(t, key2)
	mustFail("a mistyped key", typo, "did not accept the key", "not this computer's")

	// Expired (withdrawn: the same end, see above): refused, saying it expired.
	if code := callJSON(t, "DELETE", mBase+"/v1/machines/join-key", "", nil); code != 200 {
		t.Fatalf("withdraw the key: %d", code)
	}
	mustFail("an expired key", key2, "make a new")
	if out := joinOut[len(joinOut)-1]; !strings.Contains(out, "expired") && !strings.Contains(out, "no longer works") {
		t.Fatalf("the expired key's refusal does not say it expired:\n%s", out)
	}

	// Still one computer, still linked.
	if code := callJSON(t, "GET", mBase+"/v1/machines?check=1", "", &list); code != 200 || len(list.Machines) != 1 || list.Machines[0].Status != "online" {
		t.Fatalf("machines after the refused keys: %d %+v", code, list)
	}

	// No key in a log, an output or a file, on either computer.
	var secrets []string
	for _, k := range []string{key, key2, typo} {
		secrets = append(secrets, strings.TrimPrefix(k, "cj1-"), joinSecret(t, k))
	}
	for _, s := range secrets {
		if strings.Contains(main.log(), s) || strings.Contains(newer.log(), s) {
			t.Fatal("a daemon logged a key or its secret")
		}
		for _, out := range joinOut {
			if strings.Contains(out, s) {
				t.Fatalf("`caprock join` printed a key or its secret:\n%s", out)
			}
		}
	}
	for _, dir := range []string{mHome, mData, nHome, nData} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil //nolint:nilerr // a file that vanished mid-walk holds nothing
			}
			if d.IsDir() {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil //nolint:nilerr // a file held open (Windows) or vanished holds nothing we can read
			}
			for _, s := range secrets {
				if strings.Contains(string(raw), s) {
					t.Errorf("%s holds a key or its secret", p)
				}
			}
			return nil
		})
	}
	// What each `caprock join` said, for the CI log (checked above to hold
	// no key).
	for i, out := range joinOut {
		t.Logf("caprock join #%d said:\n%s", i+1, out)
	}
	relay.stop()
	main.stop(t, true)
	newer.stop(t, true)
}

// freshMachineEnv is daemonEnv for a computer Caprock was just installed on:
// on Windows its %APPDATA% and %LOCALAPPDATA% are under its own home too, so
// nothing either daemon or CLI writes there lands in the runner's profile,
// and the leak scan sees it.
func freshMachineEnv(t *testing.T, bin, home, data string) []string {
	t.Helper()
	roaming, local := filepath.Join(home, "AppData", "Roaming"), filepath.Join(home, "AppData", "Local")
	for _, d := range []string{roaming, local} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// os/exec keeps the last of a repeated name (ignoring case on Windows).
	return append(daemonEnv(bin, home, data), "APPDATA="+roaming, "LOCALAPPDATA="+local)
}

// makeJoinKey runs `caprock machines key` and returns the key it printed,
// checking it says how to use it and how to install Caprock on Windows.
func makeJoinKey(t *testing.T, caprock string, env []string, plan ...string) string {
	t.Helper()
	out := runCLI(t, caprock, env, append([]string{"machines", "key"}, plan...)...)
	key := ""
	for _, f := range strings.Fields(out) {
		if strings.HasPrefix(f, "cj1-") {
			key = f
		}
	}
	if key == "" || !strings.Contains(out, "caprock join "+key) || !strings.Contains(out, "https://caprock.dev/win.ps1") || !strings.Contains(out, "works once") {
		t.Fatalf("`caprock machines key` printed:\n%s", out)
	}
	return key
}

// waitJoinDesk waits for the open key's rendezvous to reach the relay.
func waitJoinDesk(t *testing.T, base string, p *proc) {
	t.Helper()
	var desk struct {
		State       string `json:"state"`
		RelayStatus string `json:"relay_status"`
	}
	deadline := time.Now().Add(30 * time.Second)
	for desk.State != "waiting" || desk.RelayStatus != "online" {
		if time.Now().After(deadline) {
			t.Fatalf("the key's rendezvous never reached the relay: %+v\nlog:\n%s", desk, p.log())
		}
		getJSONAt(t, base+"/v1/machines/join-key", &desk)
		time.Sleep(100 * time.Millisecond)
	}
}

// joinKeyBytes decodes a key (remote.ParseJoinKey's layout: version byte,
// host id, host key, then the secret).
func joinKeyBytes(t *testing.T, key string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(key, "cj1-"))
	if err != nil || len(b) < 1+32+32+16 {
		t.Fatalf("not a key: %q", key)
	}
	return b
}

// joinSecret is the secret inside a key, as the joining side sends it.
func joinSecret(t *testing.T, key string) string {
	t.Helper()
	return base64.RawURLEncoding.EncodeToString(joinKeyBytes(t, key)[65 : 65+16])
}

// mistypeSecret is key with one byte of its secret changed: it parses and
// finds the right computer, which must refuse it.
func mistypeSecret(t *testing.T, key string) string {
	t.Helper()
	b := joinKeyBytes(t, key)
	b[65] ^= 0x01
	return "cj1-" + base64.RawURLEncoding.EncodeToString(b)
}
