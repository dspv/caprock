package mcpreg

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const exe = "/opt/homebrew/bin/caprock"

// fixture is a Registrar over a temp HOME where the named agents are
// "installed" (Find answers a path) and nothing touches the real home.
func fixture(t *testing.T, installed ...string) (*Registrar, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	have := map[string]bool{}
	for _, a := range installed {
		have[a] = true
	}
	return &Registrar{
		Exe:       func() string { return exe },
		Env:       os.Environ,
		CachedEnv: func() []string { return nil },
		Find: func(name string) string {
			if have[name] {
				return filepath.Join(home, "bin", name)
			}
			return ""
		},
		Home: func() (string, error) { return home, nil },
	}, home
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func states(g *Registrar) map[string]string {
	out := map[string]string{}
	for _, s := range g.Statuses() {
		out[s.Agent] = s.State
	}
	return out
}

func TestStatusNotInstalledAndNotConnected(t *testing.T) {
	g, _ := fixture(t, Claude)
	got := states(g)
	if got[Claude] != NotConnected || got[Codex] != NotInstalled {
		t.Fatalf("states = %v", got)
	}
}

func TestStatusReadsClaudeUserScope(t *testing.T) {
	g, home := fixture(t, Claude)
	cfg := filepath.Join(home, ".claude.json")
	// A project-scoped caprock is not the user scope Connect writes.
	write(t, cfg, `{"numStartups": 3, "projects": {"/x": {"mcpServers": {"caprock": {"command": "caprock", "args": ["mcp"]}}}}}`)
	if s := g.Status(Claude); s.State != NotConnected || s.Config != cfg {
		t.Fatalf("project scope only: %+v", s)
	}
	write(t, cfg, `{"mcpServers": {"caprock": {"type": "stdio", "command": "`+exe+`", "args": ["mcp"], "env": {}}}}`)
	if s := g.Status(Claude); s.State != Connected || s.Command != exe+" mcp" {
		t.Fatalf("user scope: %+v", s)
	}
	write(t, cfg, `{"mcpServers": {"caprock": {"command": "/old/place/caprock", "args": ["mcp"]}}}`)
	if s := g.Status(Claude); s.State != Different || s.Command != "/old/place/caprock mcp" {
		t.Fatalf("stale path: %+v", s)
	}
	write(t, cfg, `{"mcpServers": {"caprock": {"command": "caprock", "args": ["mcp"]}}}`)
	if s := g.Status(Claude); s.State != Connected {
		t.Fatalf("the copy-and-paste command counts as connected: %+v", s)
	}
	write(t, cfg, `{not json`)
	if s := g.Status(Claude); s.State != NotConnected {
		t.Fatalf("broken file: %+v", s)
	}
}

func TestStatusHonoursConfigDirOverrides(t *testing.T) {
	g, home := fixture(t, Claude, Codex)
	alt := filepath.Join(home, "alt")
	g.CachedEnv = func() []string { return []string{"CLAUDE_CONFIG_DIR=" + alt, "CODEX_HOME=" + alt} }
	write(t, filepath.Join(alt, ".claude.json"), `{"mcpServers": {"caprock": {"command": "`+exe+`", "args": ["mcp"]}}}`)
	write(t, filepath.Join(alt, "config.toml"), "[mcp_servers.caprock]\ncommand = \""+exe+"\"\nargs = [\"mcp\"]\n")
	if got := states(g); got[Claude] != Connected || got[Codex] != Connected {
		t.Fatalf("states = %v", got)
	}
}

func TestStatusReadsCodexConfig(t *testing.T) {
	g, home := fixture(t, Codex)
	cfg := filepath.Join(home, ".codex", "config.toml")
	for _, c := range []struct {
		body, want, cmd string
	}{
		{"model = \"gpt-5\"\n\n[mcp_servers.other]\ncommand = \"x\"\n", NotConnected, ""},
		{"[mcp_servers.caprock]\ncommand = \"" + exe + "\"\nargs = [\"mcp\"]\n", Connected, exe + " mcp"},
		{"[mcp_servers.\"caprock\"]\r\ncommand = '" + exe + "'\r\nargs = [ 'mcp' ]\r\n\r\n[mcp_servers.caprock.env]\r\nX = \"1\"\r\n", Connected, exe + " mcp"},
		{"[mcp_servers.caprock]\ncommand = \"/gone/caprock\"\nargs = [\"mcp\"]\n", Different, "/gone/caprock mcp"},
		{"[mcp_servers.caprock]\ncommand = \"" + exe + "\"\nargs = [\"serve\"]\n", Different, exe + " serve"},
		{"[mcp_servers.caprock]\n# command = \"" + exe + "\"\n[profiles.x]\ncommand = \"" + exe + "\"\nargs = [\"mcp\"]\n", Different, ""},
	} {
		write(t, cfg, c.body)
		s := g.Status(Codex)
		if s.State != c.want || s.Command != c.cmd {
			t.Errorf("%q: %+v, want %s %q", c.body, s, c.want, c.cmd)
		}
	}
}

func TestTomlStrings(t *testing.T) {
	got := tomlStrings(`["mcp", 'b', "c\"d"] # trailing`)
	if strings.Join(got, "|") != `mcp|b|c"d` {
		t.Fatalf("got %q", got)
	}
	if s, _, _ := tomlString(`"C:\\Program Files\\caprock.exe"`); s != `C:\Program Files\caprock.exe` {
		t.Fatalf("escaped path: %q", s)
	}
}

func TestStable(t *testing.T) {
	for p, want := range map[string]bool{
		"/opt/homebrew/bin/caprock":                                                          true,
		"/Users/a/Library/Application Support/caprock/bin/caprock":                           true,
		"/private/var/folders/x/T/AppTranslocation/ABC/d/Caprock.app/Contents/MacOS/caprock": false,
		"/Volumes/Caprock/Caprock.app/Contents/MacOS/caprock":                                false,
		"/var/folders/x/T/go-build123/b001/exe/caprock":                                      false,
	} {
		if Stable(p) != want {
			t.Errorf("Stable(%s) = %v", p, !want)
		}
	}
}

// fakeCLI puts a fake `claude` and `codex` on PATH in a temp dir: each
// appends its argv to <dir>/<name>.argv, and `mcp add` / `mcp remove` write or
// clear the registration in the config under home, as the real CLIs would.
// Never the real binaries, never the real home.
func fakeCLI(t *testing.T, home string) (string, *Registrar) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLIs are shell scripts")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" >> "` + dir + `/$(basename "$0").argv"
echo "${CLAUDE_CONFIG_DIR:-default}" >> "` + dir + `/$(basename "$0").dirs"
if [ -n "$FAKE_FAIL" ]; then echo "Error: $FAKE_FAIL" >&2; exit 1; fi
if [ -n "$FAKE_FAIL_IN" ] && [ "$CLAUDE_CONFIG_DIR" = "$FAKE_FAIL_IN" ]; then echo "Error: profile broken" >&2; exit 1; fi
cfg="${CLAUDE_CONFIG_DIR:-$HOME}/.claude.json"
case "$(basename "$0") $1 $2" in
  "claude mcp add") mkdir -p "$(dirname "$cfg")"; printf '{"mcpServers":{"caprock":{"command":"%s","args":["mcp"]}}}' "$7" > "$cfg" ;;
  "claude mcp remove") printf '{"mcpServers":{}}' > "$cfg" ;;
  "codex mcp add") mkdir -p "$HOME/.codex"; printf '[mcp_servers.caprock]\ncommand = "%s"\nargs = ["mcp"]\n' "$5" > "$HOME/.codex/config.toml" ;;
  "codex mcp remove") printf '' > "$HOME/.codex/config.toml" ;;
  "gemini mcp add") mkdir -p "$HOME/.gemini"; printf '{"mcpServers":{"caprock":{"command":"%s","args":["mcp"]}}}' "$6" > "$HOME/.gemini/settings.json" ;;
  "gemini mcp remove") printf '{"mcpServers":{}}' > "$HOME/.gemini/settings.json" ;;
  "grok mcp add") mkdir -p "$HOME/.grok"; printf '[mcp_servers.caprock]\ncommand = "%s"\nargs = ["mcp"]\n' "$5" > "$HOME/.grok/config.toml" ;;
  "grok mcp remove") printf '' > "$HOME/.grok/config.toml" ;;
esac
`
	for _, name := range []string{"claude", "codex", "gemini", "grok"} {
		write(t, filepath.Join(dir, name), script)
		if err := os.Chmod(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	g := &Registrar{
		Exe:       func() string { return exe },
		Env:       func() []string { return append(os.Environ(), "HOME="+home) },
		CachedEnv: func() []string { return nil },
		Find: func(name string) string {
			p, _ := exec.LookPath(name)
			return p
		},
		Home: func() (string, error) { return home, nil },
	}
	return dir, g
}

func argv(t *testing.T, dir, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name+".argv"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestConnectAndDisconnectRunTheAgentsCLI(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	ctx := context.Background()

	st, err := g.Connect(ctx, Claude)
	if err != nil || st.State != Connected {
		t.Fatalf("connect claude: %+v %v", st, err)
	}
	st, err = g.Connect(ctx, Codex)
	if err != nil || st.State != Connected {
		t.Fatalf("connect codex: %+v %v", st, err)
	}
	// Connected already: nothing runs.
	if _, err := g.Connect(ctx, Claude); err != nil {
		t.Fatal(err)
	}
	if st, err = g.Disconnect(ctx, Claude); err != nil || st.State != NotConnected {
		t.Fatalf("disconnect claude: %+v %v", st, err)
	}
	if st, err = g.Disconnect(ctx, Codex); err != nil || st.State != NotConnected {
		t.Fatalf("disconnect codex: %+v %v", st, err)
	}
	// Not connected: nothing runs.
	if _, err := g.Disconnect(ctx, Codex); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(argv(t, dir, "claude"), "\n"), "mcp add -s user caprock -- "+exe+" mcp\nmcp remove -s user caprock"; got != want {
		t.Errorf("claude argv:\n%s\nwant:\n%s", got, want)
	}
	if got, want := strings.Join(argv(t, dir, "codex"), "\n"), "mcp add caprock -- "+exe+" mcp\nmcp remove caprock"; got != want {
		t.Errorf("codex argv:\n%s\nwant:\n%s", got, want)
	}
}

func TestConnectReplacesAStalePath(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"caprock":{"command":"/old/caprock","args":["mcp"]}}}`)
	st, err := g.Connect(context.Background(), Claude)
	if err != nil || st.State != Connected {
		t.Fatalf("%+v %v", st, err)
	}
	if got := argv(t, dir, "claude"); len(got) != 2 || got[0] != "mcp remove -s user caprock" || !strings.HasPrefix(got[1], "mcp add -s user caprock -- ") {
		t.Fatalf("argv = %q", got)
	}
}

func TestConnectShowsTheCLIsError(t *testing.T) {
	home := t.TempDir()
	_, g := fakeCLI(t, home)
	g.Env = func() []string { return append(os.Environ(), "HOME="+home, "FAKE_FAIL=not logged in") }
	st, err := g.Connect(context.Background(), Codex)
	var cli *CLIError
	if !errors.As(err, &cli) || !strings.Contains(err.Error(), "Error: not logged in") || !strings.HasPrefix(err.Error(), "Codex: ") {
		t.Fatalf("err = %v", err)
	}
	if st.State != NotConnected {
		t.Fatalf("state after a failure: %+v", st)
	}
}

func TestConnectRefusesWhatCannotBeDone(t *testing.T) {
	g, _ := fixture(t, Claude)
	if _, err := g.Connect(context.Background(), Codex); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("not installed: %v", err)
	}
	if _, err := g.Connect(context.Background(), "hermes"); !errors.Is(err, ErrUnknownAgent) {
		t.Errorf("unknown: %v", err)
	}
	g.Exe = func() string {
		return "/private/var/folders/x/T/AppTranslocation/A/d/Caprock.app/Contents/MacOS/caprock"
	}
	if _, err := g.Connect(context.Background(), Claude); !errors.Is(err, ErrNoStablePath) {
		t.Errorf("translocated: %v", err)
	}
}

// Gemini CLI and Grok Build are connected through their own `mcp add`, in
// the spellings their docs give (ADR-115).
func TestConnectGeminiAndGrokRunTheirCLIs(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	ctx := context.Background()
	for _, a := range []string{Gemini, Grok} {
		if st, err := g.Connect(ctx, a); err != nil || st.State != Connected {
			t.Fatalf("connect %s: %+v %v", a, st, err)
		}
		if st, err := g.Disconnect(ctx, a); err != nil || st.State != NotConnected {
			t.Fatalf("disconnect %s: %+v %v", a, st, err)
		}
	}
	if got, want := strings.Join(argv(t, dir, "gemini"), "\n"), "mcp add -s user caprock "+exe+" mcp\nmcp remove -s user caprock"; got != want {
		t.Errorf("gemini argv:\n%s\nwant:\n%s", got, want)
	}
	if got, want := strings.Join(argv(t, dir, "grok"), "\n"), "mcp add caprock -- "+exe+" mcp\nmcp remove caprock"; got != want {
		t.Errorf("grok argv:\n%s\nwant:\n%s", got, want)
	}
}

// Cursor has no `mcp add`: Connect merges one entry into ~/.cursor/mcp.json
// and keeps every other server and key in its order; Disconnect takes the
// entry out and nothing else.
func TestConnectCursorMergesItsMcpJSON(t *testing.T) {
	g, home := fixture(t)
	ctx := context.Background()
	if st := g.Status(Cursor); st.State != NotInstalled {
		t.Fatalf("no ~/.cursor: %+v", st)
	}
	path := filepath.Join(home, ".cursor", "mcp.json")
	orig := `{"zeta": 1, "mcpServers": {"other": {"command": "npx", "args": ["-y", "x"]}}, "alpha": true}`
	write(t, path, orig)
	st, err := g.Connect(ctx, Cursor)
	if err != nil || st.State != Connected {
		t.Fatalf("connect: %+v %v", st, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if !strings.Contains(got, `"other"`) || strings.Index(got, `"zeta"`) > strings.Index(got, `"alpha"`) || !strings.Contains(got, exe) {
		t.Fatalf("merged file:\n%s", got)
	}
	if bk, _ := os.ReadFile(path + ".caprock-backup"); string(bk) != orig {
		t.Errorf("backup = %q", bk)
	}
	if st, err := g.Disconnect(ctx, Cursor); err != nil || st.State != NotConnected {
		t.Fatalf("disconnect: %+v %v", st, err)
	}
	b, _ = os.ReadFile(path)
	if strings.Contains(string(b), "caprock") || !strings.Contains(string(b), `"other"`) {
		t.Fatalf("after disconnect:\n%s", b)
	}
	write(t, path, `[1, 2]`)
	if _, err := g.Connect(ctx, Cursor); err == nil {
		t.Error("a file that is not an object was rewritten")
	}
}

// Starts tells a launch whether the agent's own config already runs a
// caprock server — Claude Code's plugin included — in the default
// configuration or a subscription's.
func TestStartsSeesTheUsersOwnRegistration(t *testing.T) {
	g, home := fixture(t)
	if g.Starts(Claude, "") || g.Starts(Codex, "") || g.Starts(Gemini, "") {
		t.Fatal("nothing registered, yet Starts")
	}
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"enabledPlugins": {"caprock@caprock": true}}`)
	if !g.Starts(Claude, "") {
		t.Error("the plugin is not seen")
	}
	prof := t.TempDir()
	if g.Starts(Claude, prof) {
		t.Error("a profile without it reads the default's")
	}
	write(t, filepath.Join(prof, ".claude.json"), `{"mcpServers": {"caprock": {"command": "caprock", "args": ["mcp"]}}}`)
	if !g.Starts(Claude, prof) {
		t.Error("a profile's registration is not seen")
	}
	write(t, filepath.Join(home, ".gemini", "settings.json"), `{"mcpServers": {"caprock": {"command": "/x/caprock", "args": ["mcp"]}}}`)
	if !g.Starts(Gemini, "") {
		t.Error("Gemini's settings are not read")
	}
}

// profilesFixture gives the fake-CLI Registrar two Claude Code subscriptions
// whose directories exist and one whose directory was removed.
func profilesFixture(t *testing.T, g *Registrar) (work, home2 Profile) {
	t.Helper()
	root := t.TempDir()
	work = Profile{ID: "a1", Label: "Work", Dir: filepath.Join(root, "a1")}
	home2 = Profile{ID: "b2", Label: "Home", Dir: filepath.Join(root, "b2")}
	gone := Profile{ID: "c3", Label: "Gone", Dir: filepath.Join(root, "c3")}
	for _, p := range []Profile{work, home2} {
		write(t, filepath.Join(p.Dir, "settings.json"), `{"hooks": {}}`)
	}
	g.Profiles = func() []Profile { return []Profile{work, home2, gone} }
	return work, home2
}

// dirs is the CLAUDE_CONFIG_DIR of each fake `claude` run, "default" when
// unset.
func dirs(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "claude.dirs"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func subStates(st Status) map[string]string {
	out := map[string]string{}
	for _, s := range st.Subscriptions {
		out[s.Label] = s.State
	}
	return out
}

// Connect for Claude Code gives each added subscription the same entry, by
// the same CLI with CLAUDE_CONFIG_DIR pointing at its directory; Disconnect
// takes it out of every one. A removed subscription's directory is not made
// again.
func TestConnectFollowsClaudeSubscriptions(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	work, home2 := profilesFixture(t, g)
	ctx := context.Background()

	st := g.Status(Claude)
	if got := subStates(st); len(got) != 2 || got["Work"] != NotConnected || got["Home"] != NotConnected {
		t.Fatalf("before: %+v", st.Subscriptions)
	}
	st, err := g.Connect(ctx, Claude)
	if err != nil || st.State != Connected {
		t.Fatalf("connect: %+v %v", st, err)
	}
	if got := subStates(st); got["Work"] != Connected || got["Home"] != Connected {
		t.Fatalf("after connect: %+v", st.Subscriptions)
	}
	if got, want := strings.Join(dirs(t, dir), "\n"), "default\n"+work.Dir+"\n"+home2.Dir; got != want {
		t.Errorf("config dirs:\n%s\nwant:\n%s", got, want)
	}
	if exists(filepath.Join(filepath.Dir(work.Dir), "c3")) {
		t.Error("a removed subscription's directory was made again")
	}
	// Only the caprock entry lands in a profile: the CLI wrote it, and the
	// user's own config was never read into it.
	b, _ := os.ReadFile(filepath.Join(work.Dir, ".claude.json"))
	if !strings.Contains(string(b), `"caprock"`) {
		t.Fatalf("profile config: %s", b)
	}
	st, err = g.Disconnect(ctx, Claude)
	if err != nil || st.State != NotConnected {
		t.Fatalf("disconnect: %+v %v", st, err)
	}
	if got := subStates(st); got["Work"] != NotConnected || got["Home"] != NotConnected {
		t.Fatalf("after disconnect: %+v", st.Subscriptions)
	}
	if n := len(argv(t, dir, "claude")); n != 6 {
		t.Errorf("claude ran %d times, want 6: %q", n, argv(t, dir, "claude"))
	}
}

// Already connected on the user's own sign-in, Connect still brings a
// subscription that lacks the entry (or has a stale one) up to date, and
// runs nothing for the user's own.
func TestConnectWhenConnectedCatchesSubscriptionsUp(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	work, home2 := profilesFixture(t, g)
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"caprock":{"command":"`+exe+`","args":["mcp"]}}}`)
	write(t, filepath.Join(home2.Dir, ".claude.json"), `{"mcpServers":{"caprock":{"command":"/old/caprock","args":["mcp"]}}}`)
	st, err := g.Connect(context.Background(), Claude)
	if err != nil || st.State != Connected || subStates(st)["Home"] != Connected || subStates(st)["Work"] != Connected {
		t.Fatalf("%+v %v", st, err)
	}
	if got, want := strings.Join(dirs(t, dir), "\n"), work.Dir+"\n"+home2.Dir+"\n"+home2.Dir; got != want {
		t.Errorf("config dirs:\n%s\nwant:\n%s", got, want)
	}
	// Everything connected: nothing runs.
	before := len(argv(t, dir, "claude"))
	if _, err := g.Connect(context.Background(), Claude); err != nil || len(argv(t, dir, "claude")) != before {
		t.Fatalf("a second connect ran the CLI: %v", err)
	}
}

// Disconnect clears a subscription's entry even when the user's own Claude
// Code has none.
func TestDisconnectClearsSubscriptionsAlone(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	work, _ := profilesFixture(t, g)
	write(t, filepath.Join(work.Dir, ".claude.json"), `{"mcpServers":{"caprock":{"command":"`+exe+`","args":["mcp"]}}}`)
	st, err := g.Disconnect(context.Background(), Claude)
	if err != nil || subStates(st)["Work"] != NotConnected {
		t.Fatalf("%+v %v", st, err)
	}
	if got := dirs(t, dir); len(got) != 1 || got[0] != work.Dir {
		t.Fatalf("dirs = %q", got)
	}
}

// A subscription whose CLI run fails is named in the error, which keeps
// the CLI's output; the user's own sign-in is connected all the same.
func TestConnectNamesTheSubscriptionThatFailed(t *testing.T) {
	home := t.TempDir()
	_, g := fakeCLI(t, home)
	work, _ := profilesFixture(t, g)
	g.Env = func() []string { return append(os.Environ(), "HOME="+home, "FAKE_FAIL_IN="+work.Dir) }
	st, err := g.Connect(context.Background(), Claude)
	var cli *CLIError
	if !errors.As(err, &cli) || !strings.Contains(err.Error(), "subscription Work") || !strings.Contains(err.Error(), "profile broken") {
		t.Fatalf("err = %v", err)
	}
	if st.State != Connected || subStates(st)["Work"] != NotConnected || subStates(st)["Home"] != Connected {
		t.Fatalf("status: %+v", st)
	}
}

// A new subscription is connected only when the user's own Claude Code is.
func TestConnectSubscriptionFollowsTheUsersOwn(t *testing.T) {
	home := t.TempDir()
	dir, g := fakeCLI(t, home)
	work, _ := profilesFixture(t, g)
	ctx := context.Background()
	if did, err := g.ConnectSubscription(ctx, work); did || err != nil || argv(t, dir, "claude") != nil {
		t.Fatalf("not connected on the user's own, yet: %v %v", did, err)
	}
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"caprock":{"command":"`+exe+`","args":["mcp"]}}}`)
	if did, err := g.ConnectSubscription(ctx, work); !did || err != nil {
		t.Fatalf("connect: %v %v", did, err)
	}
	if got := dirs(t, dir); len(got) != 1 || got[0] != work.Dir {
		t.Fatalf("dirs = %q", got)
	}
	if did, err := g.ConnectSubscription(ctx, work); did || err != nil {
		t.Fatalf("already connected ran again: %v %v", did, err)
	}
}

func TestWithEnvReplaces(t *testing.T) {
	got := withEnv([]string{"A=1", "CLAUDE_CONFIG_DIR=/x", "B=2", "CLAUDE_CONFIG_DIR=/y"}, "CLAUDE_CONFIG_DIR", "/p")
	if strings.Join(got, " ") != "A=1 B=2 CLAUDE_CONFIG_DIR=/p" {
		t.Fatalf("got %q", got)
	}
}

// OpenClaw keeps its servers in a JSON5 file people edit by hand, moved by
// its own environment variables.
func TestStatusReadsOpenClawConfig(t *testing.T) {
	g, home := fixture(t, OpenClaw)
	for _, k := range []string{"OPENCLAW_CONFIG_PATH", "OPENCLAW_STATE_DIR", "OPENCLAW_HOME"} {
		t.Setenv(k, "")
	}
	cfg := filepath.Join(home, ".openclaw", "openclaw.json")
	if s := g.Status(OpenClaw); s.State != NotConnected || s.Config != cfg {
		t.Fatalf("no file: %+v", s)
	}
	for _, c := range []struct{ body, want string }{
		{`{"mcp": {"servers": {"caprock": {"command": "` + exe + `", "args": ["mcp"]}}}}`, Connected},
		{"// mine\n{ mcp: { servers: { /* ours */ caprock: { command: '" + exe + "', args: ['mcp',], }, }, }, port: 0x1F, }", Connected},
		{`{mcp: {servers: {caprock: {command: '/old/caprock', args: ['mcp']}}}}`, Different},
		{`{mcp: {servers: {caprock: {command: '` + exe + `', args: ['mcp'], enabled: false}}}}`, NotConnected},
		{`{mcp: {servers: {"docs": {command: 'uvx'}}}}`, NotConnected},
		{`{mcp: {servers: `, NotConnected},
	} {
		write(t, cfg, c.body)
		g.cache.Clear()
		if s := g.Status(OpenClaw); s.State != c.want {
			t.Errorf("%s: %+v, want %s", c.body, s, c.want)
		}
	}
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{"OPENCLAW_HOME=" + filepath.Join(home, "h")}, filepath.Join(home, "h", ".openclaw", "openclaw.json")},
		{[]string{"OPENCLAW_HOME=/x", "OPENCLAW_STATE_DIR=~/state"}, filepath.Join(home, "state", "openclaw.json")},
		{[]string{"OPENCLAW_STATE_DIR=/x", "OPENCLAW_CONFIG_PATH=" + filepath.Join(home, "c.json")}, filepath.Join(home, "c.json")},
	} {
		g.CachedEnv = func() []string { return c.env }
		if got := g.configPath(OpenClaw); got != c.want {
			t.Errorf("%v: %s, want %s", c.env, got, c.want)
		}
	}
}

// The argv OpenClaw 2026.6.35 takes (tried against the real CLI, 2026-12-18).
func TestOpenClawArgs(t *testing.T) {
	if got, want := strings.Join(AddArgs(OpenClaw, exe), " "), "mcp add caprock --command "+exe+" --arg mcp --no-probe"; got != want {
		t.Errorf("add: %s, want %s", got, want)
	}
	if got, want := strings.Join(RemoveArgs(OpenClaw), " "), "mcp unset caprock"; got != want {
		t.Errorf("remove: %s, want %s", got, want)
	}
}

func TestJSON5ToJSON(t *testing.T) {
	for in, want := range map[string]string{
		`{a: 1, 'b': "x\'y", $c: [true, null,],}`:       `{"a":1,"b":"x'y","$c":[true,null]}`,
		"{u: 'http://x/y', // c\n}":                     `{"u":"http://x/y"}`,
		`{n: .5, i: Infinity, "q": 'say "hi"'}`:         `{"n":null,"i":null,"q":"say \"hi\""}`,
		`{win: 'C:\\x\\caprock.exe', t: 'a\x41\u00e9'}`: `{"win":"C:\\x\\caprock.exe","t":"aAé"}`,
	} {
		if got := string(json5ToJSON([]byte(in))); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
	for _, in := range []string{"", "{", "/", "'open", "{a: 'x", "/* open"} {
		json5ToJSON([]byte(in)) // must end
	}
}
