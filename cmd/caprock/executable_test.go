package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/hooks"
)

// Homebrew keeps each version in a folder of its own and deletes the old one
// on upgrade. What is stored for later (the status line, the login item) must
// be the link that outlives it.
func TestStoredPathsSurviveABrewUpgrade(t *testing.T) {
	prefix := t.TempDir()
	keg := filepath.Join(prefix, "Cellar", "caprock", "1.0.0", "bin", "caprock")
	link := filepath.Join(prefix, "bin", "caprock")
	for _, p := range []string{keg, link} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CAPROCK_DATA_DIR", t.TempDir())
	old := executablePath
	t.Cleanup(func() { executablePath = old })

	for _, tc := range []struct{ name, exe, want string }{
		{"homebrew keg", keg, link},
		{"homebrew link", link, link},
		{"any other install", filepath.Join(prefix, "apps", "caprock"), filepath.Join(prefix, "apps", "caprock")},
		{"keg that was never linked", filepath.Join(prefix, "other", "Cellar", "caprock", "1.0.0", "bin", "caprock"), filepath.Join(prefix, "other", "Cellar", "caprock", "1.0.0", "bin", "caprock")},
	} {
		executablePath = func() (string, error) { return tc.exe, nil }
		if got, want := statuslineCommandStr(), hooks.ShellCommand(tc.want)+" statusline"; got != want {
			t.Errorf("%s: status line = %s, want %s", tc.name, got, want)
		}
		p, _, err := servicePlan(0, "")
		if err != nil {
			t.Fatal(err)
		}
		if p.Exe != tc.want {
			t.Errorf("%s: login item runs %s, want %s", tc.name, p.Exe, tc.want)
		}
	}
}
