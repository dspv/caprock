package daemon

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/loop"
	"github.com/dspv/caprock/internal/store"
)

// The owner clicked Install hooks on a preview, saw "Hooks installed ✓",
// reloaded, and the banner said all nine events were missing. The install
// had registered the fallback `"<exe>" hook` (no caprock-hook beside the
// binary) and /v1/status checked against the data-dir shim path, which
// recognises that fallback only when the executable is named caprock.
//
// This runs the real wiring under a test binary — whose name is not caprock,
// exactly the failing case — with HOME and USERPROFILE in a temp dir, so the
// user's own ~/.claude/settings.json is never touched: install through the
// API, then read /v1/status through the API, and nothing may be missing.
func TestInstallThenStatusAgreeThroughTheAPI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	d := &Daemon{
		store: st, log: log, bus: bus.New(), baseCtx: ctx,
		mgr:   agents.NewManager(st, t.TempDir(), "", log),
		opt:   Options{Config: config.Defaults(), DataDir: t.TempDir()},
		table: &cost.Table{}, det: loop.New(5, time.Minute),
		start: time.Now(),
	}
	tb, _ := cost.Embedded()
	srv := httptest.NewServer(api.New(api.Deps{Store: st, Bus: bus.New(), Table: tb, Version: "test", Now: time.Now,
		Status: d.status, InstallHooks: d.installHooks}))
	t.Cleanup(srv.Close)

	missing := func() []string {
		t.Helper()
		resp, err := http.Get(srv.URL + "/v1/status")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var s struct {
			Hooks struct {
				SettingsPath string   `json:"settings_path"`
				Missing      []string `json:"missing"`
			} `json:"hooks"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(home, ".claude", "settings.json"); s.Hooks.SettingsPath != want {
			t.Fatalf("status checked %q, not the temp home's %q", s.Hooks.SettingsPath, want)
		}
		return s.Hooks.Missing
	}

	if len(missing()) == 0 {
		t.Fatal("a fresh home reported no missing hooks")
	}
	resp, err := http.Post(srv.URL+"/v1/hooks/install", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("install answered %d", resp.StatusCode)
	}
	if m := missing(); len(m) != 0 {
		t.Fatalf("after install, /v1/status still reports missing: %v", m)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); err != nil {
		t.Fatalf("install wrote nothing to the temp home: %v", err)
	}
}

// Install hooks in the app is how the desktop app's user gets hooks into
// ~/.claude: it must add the status line too, or that sign-in never reports
// plan limits (the owner's Zen1, 2026-12-22). One the user set stays theirs,
// and Settings → Status line Off adds none.
func TestInstallHooksAddsTheStatusLine(t *testing.T) {
	for _, tc := range []struct {
		name, mode, before string
		want               string // "" means no statusLine
		ours               bool
	}{
		{name: "none set", mode: "", ours: true},
		{name: "the user's own", mode: "", before: `{"statusLine":{"type":"command","command":"ccusage statusline"}}`, want: "ccusage statusline"},
		{name: "off in Settings", mode: config.StatuslineOff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			sp := filepath.Join(home, ".claude", "settings.json")
			if tc.before != "" {
				if err := os.MkdirAll(filepath.Dir(sp), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(sp, []byte(tc.before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cfg := config.Defaults()
			cfg.StatuslineMode = tc.mode
			d := &Daemon{log: slog.New(slog.NewTextHandler(io.Discard, nil)), opt: Options{Config: cfg, DataDir: t.TempDir()}}
			if _, err := d.installHooks(context.Background()); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(sp)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				StatusLine *struct{ Command string } `json:"statusLine"`
			}
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.ours:
				if got.StatusLine == nil || !strings.HasSuffix(got.StatusLine.Command, " statusline") {
					t.Fatalf("statusLine = %+v, want Caprock's", got.StatusLine)
				}
			case tc.want != "":
				if got.StatusLine == nil || got.StatusLine.Command != tc.want {
					t.Fatalf("statusLine = %+v, want the user's %q kept", got.StatusLine, tc.want)
				}
			default:
				if got.StatusLine != nil {
					t.Fatalf("statusLine = %+v with the status line Off", got.StatusLine)
				}
			}
		})
	}
}
