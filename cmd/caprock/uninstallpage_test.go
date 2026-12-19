package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/service"
)

// uninstallSandbox points the home, the data dir and the service label away
// from the real ones, and stands in for the terminal a test does not have.
func uninstallSandbox(t *testing.T, terminal bool) (dataDir string) {
	t.Helper()
	home, dataDir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir reads this one on Windows
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv(config.EnvDataDir, dataDir)
	// A label nothing is registered under: launchd and systemd are per user,
	// not per HOME.
	t.Setenv(service.EnvLabel, "dev.caprock.test-uninstall")
	if terminal {
		saved := isTerminal
		isTerminal = func(io.Writer) bool { return true }
		t.Cleanup(func() { isTerminal = saved })
	}
	return dataDir
}

func runUninstall(t *testing.T, group string) (string, error) {
	t.Helper()
	root := newRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs([]string{group, "uninstall"})
	err := root.Execute()
	return out.String(), err
}

// installSomething leaves what `<group> uninstall` removes.
func installSomething(t *testing.T, group, dataDir string) {
	t.Helper()
	switch group {
	case "hooks":
		sp, err := hooks.DefaultSettingsPath()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := hooks.Install(sp, hooks.ShimCommand(dataDir)); err != nil {
			t.Fatal(err)
		}
	case "service":
		p, _, err := servicePlan(0, "")
		if err != nil {
			t.Fatal(err)
		}
		if !p.Supported() {
			t.Skip("autostart is not supported here")
		}
		if _, err := p.Write(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUninstallNamesThePageLast(t *testing.T) {
	for _, group := range []string{"hooks", "service"} {
		t.Run(group, func(t *testing.T) {
			dataDir := uninstallSandbox(t, true)
			installSomething(t, group, dataDir)
			out, err := runUninstall(t, group)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(out, "\n"+uninstallPageLine+"\n") {
				t.Errorf("the page is not the last line:\n%s", out)
			}
			if n := strings.Count(out, uninstallPageLine); n != 1 {
				t.Errorf("the page is named %d times:\n%s", n, out)
			}
		})
	}
}

func TestUninstallPiped(t *testing.T) {
	for _, group := range []string{"hooks", "service"} {
		t.Run(group, func(t *testing.T) {
			dataDir := uninstallSandbox(t, false)
			installSomething(t, group, dataDir)
			out, err := runUninstall(t, group)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "caprock.dev") {
				t.Errorf("piped output names the page:\n%s", out)
			}
		})
	}
}

func TestUninstallWithNothingToRemove(t *testing.T) {
	for _, group := range []string{"hooks", "service"} {
		t.Run(group, func(t *testing.T) {
			uninstallSandbox(t, true)
			out, err := runUninstall(t, group)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "nothing to remove") || strings.Contains(out, "caprock.dev") {
				t.Errorf("want `nothing to remove` and no page:\n%s", out)
			}
		})
	}
}

func TestUninstallThatFailsNamesNoPage(t *testing.T) {
	t.Run("hooks", func(t *testing.T) {
		uninstallSandbox(t, true)
		sp, err := hooks.DefaultSettingsPath()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(sp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sp, []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := runUninstall(t, "hooks")
		if err == nil || strings.Contains(out, "caprock.dev") {
			t.Errorf("want an error and no page, got %v:\n%s", err, out)
		}
	})
	t.Run("service", func(t *testing.T) {
		uninstallSandbox(t, true)
		p, _, err := servicePlan(0, "")
		if err != nil {
			t.Fatal(err)
		}
		if !p.Supported() {
			t.Skip("autostart is not supported here")
		}
		path, err := p.Path()
		if err != nil {
			t.Fatal(err)
		}
		// A directory with something in it, where the file goes, cannot be
		// removed on any OS.
		if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := runUninstall(t, "service")
		if err == nil || strings.Contains(out, "caprock.dev") {
			t.Errorf("want an error and no page, got %v:\n%s", err, out)
		}
	})
}
