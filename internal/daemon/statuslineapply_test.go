package daemon

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/config"
)

// Full is the mode before anything was registered, so saving Full again is no
// change; statusline_apply registers the line all the same, and never over
// one the user set.
func TestStatuslineApplyRegistersWithoutAModeChange(t *testing.T) {
	for _, tc := range []struct{ name, before, was, after string }{
		{"none", "", "none", "ours"},
		{"the user's own", `{"statusLine":{"type":"command","command":"ccusage statusline"}}`, "other", "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			if tc.before != "" {
				sp := filepath.Join(home, ".claude", "settings.json")
				if err := os.MkdirAll(filepath.Dir(sp), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(sp, []byte(tc.before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			d := &Daemon{log: slog.New(slog.NewTextHandler(io.Discard, nil)), opt: Options{Config: config.Defaults(), DataDir: t.TempDir()}}
			a := &settingsAdapter{d: d}
			in := a.Get()
			if in.StatuslineState != tc.was {
				t.Fatalf("state %q before, want %q", in.StatuslineState, tc.was)
			}
			if err := a.Set(in); err != nil {
				t.Fatal(err)
			}
			if got := a.Get().StatuslineState; got != tc.was {
				t.Fatalf("state %q after an ordinary save, want %q", got, tc.was)
			}
			in.StatuslineApply = true
			if err := a.Set(in); err != nil {
				t.Fatal(err)
			}
			if got := a.Get().StatuslineState; got != tc.after {
				t.Fatalf("state %q after Turn on, want %q", got, tc.after)
			}
		})
	}
}
