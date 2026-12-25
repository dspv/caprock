//go:build smoke && servercontainer

package smoke

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Only install Caprock, change nothing else (ADR-133), on a real Linux with
// systemd in a container: `make server-container-test` with
// CAPROCK_SERVER_VIA=light, and ci.yml's server-container job. The machine is
// one already in use: somebody logs in over ssh with a key, as an ordinary
// user without sudo, under a name in their ~/.ssh/config, and a second person
// has an account there. The command is the one Caprock types.
//
//  1. The others not trusted: it stops, names them, installs nothing.
//  2. Trusted: Caprock runs for that user alone, joins, is still there after
//     the ssh session ended, and is listed as set up by hand.
//  3. Nothing else changed: /etc, /usr and the packages are as they were, and
//     the home folder has Caprock's own files only.
//  4. Again on the same machine: the Caprock there is used as it is.
func TestTheLightScriptOnALinuxMachine(t *testing.T) {
	if os.Getenv("CAPROCK_SERVER_VIA") != "light" {
		t.Skip("CAPROCK_SERVER_VIA is not light")
	}
	docker, err := exec.LookPath("docker")
	if err != nil {
		t.Skip("no docker")
	}
	image := os.Getenv("CAPROCK_SERVER_IMAGE")
	if image == "" {
		image = "ubuntu:24.04"
	}
	const version = "0.0.0-lighttest"
	root := t.TempDir()
	bin, rel := filepath.Join(root, "bin"), filepath.Join(root, "release", "v"+version)
	mHome, mData := filepath.Join(root, "main-home"), filepath.Join(root, "main-data")
	tools := filepath.Join(root, "ssh")
	for _, d := range []string{bin, rel, mHome, mData, tools} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	build := func(goos, out, pkg string) {
		cmd := exec.Command("go", "build", "-ldflags", "-X github.com/dspv/caprock/internal/version.Version="+version, "-o", out, pkg)
		cmd.Dir = "../.."
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", pkg, err, b)
		}
	}
	caprock := filepath.Join(bin, "caprock")
	build(runtime.GOOS, caprock, "./cmd/caprock")
	linux := filepath.Join(root, "linux")
	for _, p := range []string{"caprock", "caprock-hook", "caprock-pty-host"} {
		build("linux", filepath.Join(linux, p), "./cmd/"+p)
	}
	archive := fmt.Sprintf("caprock_%s_linux_%s.tar.gz", version, runtime.GOARCH)
	sum := writeArchive(t, filepath.Join(rel, archive), linux, "caprock", "caprock-hook", "caprock-pty-host")
	other := map[string]string{"amd64": "arm64", "arm64": "amd64"}[runtime.GOARCH]
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(rel, "checksums.txt"), sum+"  "+archive+"\n"+strings.Repeat("0", 64)+fmt.Sprintf("  caprock_%s_linux_%s.tar.gz\n", version, other), 0o600)

	files := listenAll(t)
	go func() { _ = http.Serve(files, http.FileServer(http.Dir(filepath.Join(root, "release")))) }()
	relay := startRelay(t, "0.0.0.0:0")
	_, relayPort, _ := net.SplitHostPort(relay.addr)
	_, filePort, _ := net.SplitHostPort(files.Addr().String())
	mPort := freePort(t)
	mBase := "http://127.0.0.1:" + strconv.Itoa(mPort)
	mEnv := append(daemonEnv(bin, mHome, mData), "CAPROCK_TEST_RELEASE_BASE=http://127.0.0.1:"+filePort)
	main := startBinary(t, caprock, mEnv, mPort, mData, "main")
	post(t, mBase+"/v1/pair/remote", `{"on":false,"relay":"ws://127.0.0.1:`+relayPort+`"}`)

	// The machine as somebody already uses it: sshd, curl, polkit where the
	// distribution's servers have it, dev (who logs in, no sudo) and ada.
	name := fmt.Sprintf("caprock-lighttest-%d", time.Now().UnixNano())
	run := func(timeout time.Duration, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		b, err := exec.CommandContext(ctx, docker, args...).CombinedOutput() //nolint:gosec // the test's own argv
		return string(b), err
	}
	boot := "if command -v apt-get >/dev/null; then " + aptRetry(
		"apt-get update && apt-get install -y --no-install-recommends systemd systemd-sysv dbus dbus-user-session libpam-systemd polkitd socat ca-certificates curl openssh-server") + "; " +
		"else dnf -y install systemd systemd-pam dbus socat procps-ng openssh-server shadow-utils && systemctl --root=/ unmask systemd-logind.service; fi && " +
		// The Red Hat images' shadow file has mode 0000, which PAM's helper
		// cannot read in a container: an ordinary user's login is refused.
		"useradd -m -s /bin/bash dev && useradd -m -s /bin/bash ada && usermod -p '*' dev && chmod 600 /etc/shadow && mkdir -p /run/sshd && exec /sbin/init"
	if out, err := run(10*time.Minute, "run", "-d", "--name", name, "--privileged", "--cgroupns=host",
		"-v", "/sys/fs/cgroup:/sys/fs/cgroup:rw", "--tmpfs", "/run", "--tmpfs", "/run/lock",
		"--add-host=host.docker.internal:host-gateway", "-p", "127.0.0.1::22", image, "sh", "-c", boot); err != nil {
		t.Fatalf("docker run: %v\n%s", err, out)
	}
	t.Cleanup(func() { _, _ = run(time.Minute, "rm", "-f", name) })
	for deadline := time.Now().Add(10 * time.Minute); ; time.Sleep(2 * time.Second) {
		out, _ := run(30*time.Second, "exec", name, "systemctl", "is-system-running")
		if s := strings.TrimSpace(out); s == "running" || s == "degraded" {
			break
		}
		if time.Now().After(deadline) {
			logs, _ := run(time.Minute, "logs", name)
			t.Fatalf("systemd never came up in the container: %q\n%s", out, logs)
		}
	}
	for _, port := range []string{relayPort, filePort} {
		if out, err := run(time.Minute, "exec", "-d", name, "socat",
			"TCP-LISTEN:"+port+",bind=127.0.0.1,fork,reuseaddr", "TCP:host.docker.internal:"+port); err != nil {
			t.Fatalf("socat: %v\n%s", err, out)
		}
	}
	inside := func(cmd string) string {
		t.Helper()
		out, err := run(2*time.Minute, "exec", name, "sh", "-c", cmd)
		if err != nil {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
		return strings.TrimSpace(out)
	}

	// The laptop's ssh: a key, and the machine under a name of the user's own.
	key := filepath.Join(tools, "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	inside("mkdir -p /home/dev/.ssh && echo '" + strings.TrimSpace(string(pub)) + "' >/home/dev/.ssh/authorized_keys && chown -R dev:dev /home/dev/.ssh && chmod 700 /home/dev/.ssh && chmod 600 /home/dev/.ssh/authorized_keys && " +
		"{ systemctl enable --now ssh.service 2>/dev/null || systemctl enable --now sshd.service; }")
	p, err := run(time.Minute, "port", name, "22/tcp")
	if err != nil {
		t.Fatalf("docker port: %v\n%s", err, p)
	}
	_, sshPort, _ := strings.Cut(strings.Fields(p)[0], ":")
	realSSH, err := exec.LookPath("ssh")
	if err != nil {
		t.Fatal("no ssh client on this machine")
	}
	write(filepath.Join(tools, "config"), "Host work_box\n  HostName 127.0.0.1\n  Port "+sshPort+"\n  User dev\n  IdentityFile "+key+
		"\n  IdentitiesOnly yes\n  StrictHostKeyChecking no\n  UserKnownHostsFile /dev/null\n  LogLevel ERROR\n", 0o600)
	write(filepath.Join(tools, "ssh"), "#!/bin/sh\nexec "+realSSH+" -F "+filepath.Join(tools, "config")+" \"$@\"\n", 0o700)
	typed := func(command string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		c := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // Caprock's own command, under test
		c.Env = append(os.Environ(), "PATH="+tools+":"+os.Getenv("PATH"))
		b, err := c.CombinedOutput()
		return string(b), err
	}
	// sshd has just been started: its first moments refuse a login.
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(3 * time.Second) {
		out, err := typed("ssh work_box true")
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			why, _ := run(time.Minute, "exec", name, "sh", "-c", "journalctl --no-pager -n 40 -u ssh -u sshd; ls -la /run/nologin")
			t.Fatalf("ssh as dev before anything: %v\n%s\n%s", err, out, why)
		}
	}
	setUp := func(body string) string {
		t.Helper()
		var made struct {
			Command string `json:"command"`
			Light   bool   `json:"light"`
		}
		if code := callJSON(t, "POST", mBase+"/v1/machines/server-ssh", body, &made); code != 200 || !made.Light {
			t.Fatalf("server-ssh %s: %d %+v\n%s", body, code, made, main.log())
		}
		if !strings.HasPrefix(made.Command, "ssh work_box 'sh -s' < '") || strings.Contains(made.Command, "cj1-") {
			t.Fatalf("the typed command: %s", made.Command)
		}
		return made.Command
	}
	// What the system and the home folder hold, to compare with afterwards.
	system := "{ find /etc /usr /opt /home/ada /root -xdev -type f ! -path '/usr/local/share/ca*' -printf '%p %s %T@ %m\\n' 2>/dev/null; dpkg -l 2>/dev/null || rpm -qa; } | sort | sha256sum"
	home := "cd /home/dev && find . -type f | sort"
	systemBefore, homeBefore := inside(system), inside(home)

	// 1. Ada can log in here, and nobody said she is trusted.
	out, err := typed(setUp(`{"address":"work_box","light":true}`))
	if err == nil || !strings.Contains(out, "other people can log in here:") || !strings.Contains(out, "ada") || !strings.Contains(out, "Nothing was installed") {
		t.Fatalf("with another account and no word on it: %v\n%s", err, out)
	}
	if got := inside(home); got != homeBefore {
		t.Fatalf("it stopped, and left something behind:\n%s", got)
	}

	// 2. Trusted.
	out, err = typed(setUp(`{"address":"work_box","light":true,"trust_others":true}`))
	if err != nil {
		t.Fatalf("the script over ssh failed: %v\n%s\nmain log:\n%s", err, out, main.log())
	}
	t.Logf("the script said:\n%s", out)
	for _, want := range []string{"You said you trust them", "SHA-256: good", "caprock " + version, "Joined.", "Nothing else on this machine was changed", "To remove it from here:"} {
		if !strings.Contains(out, want) {
			t.Errorf("the script did not print %q:\n%s", want, out)
		}
	}
	type byHandMachine struct {
		machineStatus
		ByHand bool `json:"by_hand"`
	}
	online := func(when string) {
		t.Helper()
		var list struct {
			Machines []byHandMachine `json:"machines"`
		}
		if code := callJSON(t, "GET", mBase+"/v1/machines?check=1", "", &list); code != 200 || len(list.Machines) != 1 || list.Machines[0].Status != "online" || !list.Machines[0].ByHand {
			t.Fatalf("%s: %d %+v\nmain log:\n%s", when, code, list, main.log())
		}
	}
	online("after the script")
	if who := inside("ps -eo user:20,args | grep '[c]aprock' | grep -v socat"); !strings.Contains(who, "dev") || strings.Contains(who, "root") {
		t.Errorf("Caprock runs as:\n%s", who)
	}
	// The ssh session has ended; systemd stops a user's services 10 s after
	// the last one unless they linger (UserStopDelaySec).
	time.Sleep(15 * time.Second)
	online("after the ssh session ended")

	// 3. Nothing else.
	if got := inside(system); got != systemBefore {
		t.Error("something outside the user's home folder changed")
	}
	for _, f := range strings.Split(inside(home), "\n") {
		if strings.Contains("\n"+homeBefore+"\n", "\n"+f+"\n") {
			continue
		}
		ours := false
		for _, p := range []string{"./.local/bin/caprock", "./.config/caprock/", "./.config/systemd/user/", "./.claude/settings.json"} {
			ours = ours || strings.HasPrefix(f, p)
		}
		if !ours {
			t.Errorf("left in the home folder: %s", f)
		}
	}

	// 4. Again: the one there is used.
	out, err = typed(setUp(`{"address":"work_box","light":true,"trust_others":true}`))
	if err != nil || !strings.Contains(out, "already runs here") || strings.Contains(out, "SHA-256") {
		t.Fatalf("a second time: %v\n%s\nmain log:\n%s", err, out, main.log())
	}
	online("after the second time")

	// Root is refused on the machine too, when a name in the config hides it.
	inside("mkdir -p /root/.ssh && cp /home/dev/.ssh/authorized_keys /root/.ssh/ && chown -R root:root /root/.ssh && chmod 700 /root/.ssh")
	cfg, err := os.ReadFile(filepath.Join(tools, "config"))
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(tools, "config"), strings.Replace(string(cfg), "User dev", "User root", 1), 0o600)
	if out, err := typed(setUp(`{"address":"work_box","light":true,"trust_others":true}`)); err == nil || !strings.Contains(out, "agents should not run as root") {
		t.Fatalf("as root: %v\n%s", err, out)
	}
	relay.stop()
	main.stop(t, true)
}
