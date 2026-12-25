package serverscript

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func lightInput() LightInput {
	in := testInput()
	return LightInput{Version: in.Version, SHA256: in.SHA256, Signed: true, JoinKey: in.JoinKey}
}

func TestTheGoldenLightScript(t *testing.T) {
	got, err := RenderLight(lightInput())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "light.sh")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
		t.Error("light.sh differs from the golden copy: run `go test ./internal/serverscript -update` and review the diff")
	}
	if p, err := exec.LookPath("shellcheck"); err == nil {
		if out, err := exec.Command(p, "-s", "sh", path).CombinedOutput(); err != nil {
			t.Errorf("shellcheck: %v\n%s", err, out)
		}
	}
}

// Change nothing else: no root, no package, no system file, no SSH or
// firewall setting; and the key only on standard input.
func TestTheLightScriptChangesNothingElse(t *testing.T) {
	s, err := RenderLight(lightInput())
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"apt-get", "dnf ", "useradd", "usermod", "sshd_config", "ufw", "firewall", "/usr/local", ">/etc", "npm ", "claude.ai/install", "sudo"} {
		if strings.Contains(s, no) {
			t.Errorf("the light script has %q", no)
		}
	}
	if strings.Count(s, testKey) != 1 || !strings.Contains(s, `printf '%s\n' "$CAPROCK_JOIN_KEY" | caprock join;`) || strings.Count(s, "CAPROCK_JOIN_KEY") != 2 {
		t.Error("the key is not on standard input alone")
	}
	if !strings.Contains(s, "CAPROCK_TRUST_OTHERS=0\n") {
		t.Error("the others are trusted without being asked about")
	}
	in := lightInput()
	in.TrustOthers = true
	if s, _ = RenderLight(in); !strings.Contains(s, "CAPROCK_TRUST_OTHERS=1\n") {
		t.Error("the user's word on the others is not in the script")
	}
	in.JoinKey = "cj1-x'; id; '"
	if _, err := RenderLight(in); err == nil {
		t.Error("rendered a key that breaks out of its quotes")
	}
}

// Run where it must not go on, it says so and touches nothing.
func TestTheLightScriptStopsOffLinux(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the container test runs it on Linux")
	}
	s, err := RenderLight(lightInput())
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	cmd := exec.Command("sh", "-s")
	cmd.Stdin, cmd.Env = strings.NewReader(s), []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "only a Linux machine") {
		t.Fatalf("%v\n%s", err, out)
	}
	if left, _ := os.ReadDir(home); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
