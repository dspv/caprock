package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A Nix store path is written down as the profile link to the same file, and
// kept when no profile leads to it.
func TestProfileLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Nix does not run on Windows, and symlinks need a privilege there")
	}
	root := t.TempDir()
	bin := func(dir string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "bin", "caprock")
		if err := os.WriteFile(exe, []byte(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		return exe
	}
	oldExe := bin(filepath.Join(root, "store", "aaa-caprock-1"))
	newExe := bin(filepath.Join(root, "store", "bbb-caprock-2"))
	profile := func(name, exe string) string {
		t.Helper()
		p := filepath.Join(root, name)
		// A profile is itself a link to the package's folder.
		if err := os.Symlink(filepath.Dir(filepath.Dir(exe)), p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stale, current := profile("stale", oldExe), profile("current", newExe)
	missing := filepath.Join(root, "missing")

	if got, want := profileLink(newExe, []string{missing, stale, current}), filepath.Join(current, "bin", "caprock"); got != want {
		t.Errorf("in a profile: %s, want %s", got, want)
	}
	if got := profileLink(newExe, []string{missing, stale}); got != newExe {
		t.Errorf("in no profile: %s, want its own path", got)
	}
	gone := filepath.Join(root, "store", "ccc-caprock-3", "bin", "caprock")
	if got := profileLink(gone, []string{current}); got != gone {
		t.Errorf("a deleted copy: %s, want its own path", got)
	}
}
