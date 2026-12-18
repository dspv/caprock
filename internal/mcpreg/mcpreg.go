// Package mcpreg tells whether `caprock mcp` is registered with the user's
// coding agents, and registers or removes it when the user clicks Connect or
// Disconnect (ADR-078).
//
// Nothing here ever runs on its own. Status is a read of the agent's own
// config file; Connect and Disconnect run the agent's own CLI — `claude mcp
// add -s user …`, `codex mcp add …`, `gemini mcp add -s user …`, `grok mcp
// add …` — so the agent writes its config the way it always does, and a
// format change on its side cannot be corrupted by a writer on ours. Cursor
// has no `mcp add` (cursor.com/docs/cli/mcp, read 2026-11-29: list,
// list-tools, login, enable, disable), so its Connect merges one entry into
// the documented ~/.cursor/mcp.json, keeping every other key in its order
// (ADR-115). OpenClaw's is `openclaw mcp add … --no-probe`: without the flag
// it starts the server once before saving, and refuses to while its gateway
// runs (docs.openclaw.ai/cli/mcp/registry; tried on 2026.6.35, 2026-12-18).
//
// Why the status reads the file instead of asking `claude mcp get caprock`:
// that command starts Node (about a second) and then health-checks the server
// by starting it, so every look at the Second Brain screen would launch a
// `caprock mcp` child under Claude Code. The user-scope servers are a
// documented top-level key of `~/.claude.json` (`mcpServers`), and Codex's are
// a documented table of `~/.codex/config.toml` (`[mcp_servers.<name>]`). Both
// reads are tolerant: a file that cannot be read or parsed reads as "not
// connected", never as an error on screen.
package mcpreg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/probe"
)

// The agents Caprock can register itself with.
const (
	Claude = "claude"
	Codex  = "codex"
	Gemini = "gemini"
	Grok   = "grok"
	Cursor = "cursor"
	// OpenClaw is the OpenClaw gateway's CLI, `openclaw`.
	OpenClaw = "openclaw"
)

// Agents is the order the screens list them in.
var Agents = []string{Claude, Codex, Gemini, Grok, Cursor, OpenClaw}

// Name is the name the screens use for each agent.
var Name = map[string]string{Claude: "Claude Code", Codex: "Codex", Gemini: "Gemini CLI", Grok: "Grok Build", Cursor: "Cursor", OpenClaw: "OpenClaw"}

// ServerName is the name Caprock registers under.
const ServerName = "caprock"

// The states of one agent's registration.
const (
	NotInstalled = "not_installed" // the agent's CLI is not on this machine
	NotConnected = "not_connected" // installed; no caprock server registered
	Connected    = "connected"     // registered, starting this caprock
	Different    = "different"     // registered, but starting another command (a stale path)
)

// Status is one agent's registration as the screens show it.
type Status struct {
	Agent string `json:"agent"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Command is the command line the agent's config starts, when caprock is
	// registered: what "Update path" replaces.
	Command string `json:"command,omitempty"`
	// Config is the file the status was read from.
	Config string `json:"config,omitempty"`
	// Subscriptions is, for Claude Code, each added subscription's own
	// registration (ADR-048): Connect and Disconnect follow them.
	Subscriptions []SubStatus `json:"subscriptions,omitempty"`
}

// Profile is one added Claude Code subscription: its config directory,
// <data dir>/profiles/<id> (ADR-048).
type Profile struct {
	ID    string
	Label string
	Dir   string
}

// SubStatus is whether one subscription's Claude Code starts this caprock:
// NotConnected, Connected or Different, read from <dir>/.claude.json.
type SubStatus struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	State string `json:"state"`
}

// ErrUnknownAgent is a Connect or Disconnect for an agent not in Agents.
var ErrUnknownAgent = errors.New("unknown agent: want claude, codex, gemini, grok, cursor or openclaw")

// ErrNotInstalled is a Connect for an agent whose CLI is not on this machine.
var ErrNotInstalled = errors.New("not installed on this machine")

// ErrNoStablePath is a Connect from a binary whose path will not last: a
// macOS translocated app, a disk image, or a `go run` build.
var ErrNoStablePath = errors.New("this caprock runs from a temporary location; install it (or move the app to Applications) and try again")

// CLIError is a failed run of the agent's CLI, carrying what it printed.
type CLIError struct {
	Agent  string
	Output string
	Err    error
}

func (e *CLIError) Error() string {
	msg := strings.TrimSpace(e.Output)
	if msg == "" {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("%s: %s", Name[e.Agent], msg)
}

func (e *CLIError) Unwrap() error { return e.Err }

// Registrar reads and changes the registrations. Fill every func field.
type Registrar struct {
	// Exe is the caprock binary to register, in the form that survives an
	// upgrade.
	Exe func() string
	// Env is the environment the agents' CLIs run with: the user's login
	// shell's (internal/userenv), since the daemon's own PATH under launchd
	// has neither claude nor node.
	Env func() []string
	// CachedEnv is the same environment if already resolved, for the status
	// read, which must never wait for a shell profile. May return nil.
	CachedEnv func() []string
	// Find resolves an agent's CLI to an absolute path, "" when absent.
	Find func(name string) string
	// Home is the user's home directory.
	Home func() (string, error)
	// Profiles lists the added Claude Code subscriptions, whose config
	// directories Connect and Disconnect for Claude Code change too. May be
	// nil.
	Profiles func() []Profile
	// Timeout bounds one CLI run; 0 is a minute.
	Timeout time.Duration

	mu    sync.Mutex // one change at a time
	cache sync.Map   // config path -> cachedRead
}

type cachedRead struct {
	mod  time.Time
	size int64
	srv  *server
}

// server is one registered caprock entry: the command and its arguments.
type server struct {
	command string
	args    []string
}

// Executable is the path Connect registers, with an error when it would not
// last.
func (g *Registrar) Executable() (string, error) {
	exe := g.Exe()
	if exe == "" {
		return "", errors.New("cannot tell where this caprock runs from")
	}
	if !Stable(exe) {
		return exe, ErrNoStablePath
	}
	return exe, nil
}

// Stable reports whether exe is a path worth writing into an agent's config:
// not a macOS App Translocation mount, an app on a disk image, or a `go run`
// build, each of which is gone by the next reboot or sooner. The desktop app's
// daemon runs from its own copy in the data directory (ADR-040), which is.
func Stable(exe string) bool {
	p := filepath.ToSlash(exe)
	switch {
	case strings.Contains(p, "/AppTranslocation/"),
		strings.HasPrefix(p, "/Volumes/") && strings.Contains(p, ".app/"),
		strings.Contains(p, "/go-build"):
		return false
	}
	return true
}

// Statuses reports every agent's registration.
func (g *Registrar) Statuses() []Status {
	out := make([]Status, 0, len(Agents))
	for _, a := range Agents {
		out = append(out, g.Status(a))
	}
	return out
}

// Status reports one agent's registration.
func (g *Registrar) Status(agent string) Status {
	st := Status{Agent: agent, Name: Name[agent]}
	if !g.installed(agent) {
		st.State = NotInstalled
		return st
	}
	path := g.configPath(agent)
	st.Config = path
	if agent == Claude {
		st.Subscriptions = g.subStatuses()
	}
	srv := g.read(agent, path)
	if srv == nil {
		st.State = NotConnected
		return st
	}
	st.Command = strings.TrimSpace(strings.Join(append([]string{srv.command}, srv.args...), " "))
	if g.matches(srv) {
		st.State = Connected
	} else {
		st.State = Different
	}
	return st
}

// matches reports whether a registered server starts this caprock's MCP
// server. A bare `caprock` (the copy-and-paste command from Settings) counts:
// it starts whatever caprock is on the agent's PATH, which is the user's call.
// So does an absolute path that resolves to this same binary through a link.
func (g *Registrar) matches(s *server) bool {
	if len(s.args) != 1 || s.args[0] != "mcp" || s.command == "" {
		return false
	}
	cmd, exe := s.command, g.Exe()
	if cmd == exe {
		return true
	}
	if !strings.ContainsAny(cmd, `/\`) {
		return strings.TrimSuffix(strings.ToLower(cmd), ".exe") == "caprock"
	}
	if exe == "" {
		return false
	}
	a, errA := filepath.EvalSymlinks(cmd)
	b, errB := filepath.EvalSymlinks(exe)
	return errA == nil && errB == nil && a == b
}

// installed reports whether the agent is on this machine: its CLI for every
// agent, and for Cursor its CLI (`cursor-agent`) or its ~/.cursor folder,
// whose mcp.json the editor and the CLI both read.
func (g *Registrar) installed(agent string) bool {
	if agent != Cursor {
		return g.Find(agent) != ""
	}
	if g.Find("cursor-agent") != "" {
		return true
	}
	home, err := g.Home()
	if err != nil || home == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(home, ".cursor"))
	return err == nil && fi.IsDir()
}

// configPath is where the agent keeps its user-scope MCP servers, honouring
// the override each agent documents (CLAUDE_CONFIG_DIR, CODEX_HOME) as the
// user's shell sets it, since that is the environment Connect runs the CLI in.
//
//   - Gemini CLI: ~/.gemini/settings.json, `mcpServers` (`gemini mcp add -s
//     user` writes there; geminicli.com/docs/tools/mcp-server).
//   - Grok Build: ~/.grok/config.toml, [mcp_servers.<name>]
//     (docs.x.ai/build/features/mcp-servers).
//   - Cursor: ~/.cursor/mcp.json, `mcpServers` (cursor.com/docs/cli/mcp).
//   - OpenClaw: ~/.openclaw/openclaw.json, JSON5, `mcp.servers`; moved by
//     OPENCLAW_CONFIG_PATH, else OPENCLAW_STATE_DIR, else OPENCLAW_HOME
//     (docs.openclaw.ai/help/environment).
func (g *Registrar) configPath(agent string) string {
	home, _ := g.Home()
	env := g.CachedEnv()
	switch agent {
	case Gemini:
		return filepath.Join(home, ".gemini", "settings.json")
	case Grok:
		return filepath.Join(home, ".grok", "config.toml")
	case Cursor:
		return filepath.Join(home, ".cursor", "mcp.json")
	case OpenClaw:
		if p := envValue(env, "OPENCLAW_CONFIG_PATH"); p != "" {
			return underHome(home, p)
		}
		if d := envValue(env, "OPENCLAW_STATE_DIR"); d != "" {
			return filepath.Join(underHome(home, d), "openclaw.json")
		}
		if d := envValue(env, "OPENCLAW_HOME"); d != "" {
			home = underHome(home, d)
		}
		return filepath.Join(home, ".openclaw", "openclaw.json")
	case Claude:
		if d := envValue(env, "CLAUDE_CONFIG_DIR"); d != "" {
			return filepath.Join(d, ".claude.json")
		}
		return filepath.Join(home, ".claude.json")
	case Codex:
		if d := envValue(env, "CODEX_HOME"); d != "" {
			return filepath.Join(d, "config.toml")
		}
		return filepath.Join(home, ".codex", "config.toml")
	}
	return ""
}

// underHome is p with a leading ~ read as home, as OpenClaw reads its paths.
func underHome(home, p string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}

// envValue is key's value in env, falling back to the daemon's own.
func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return strings.TrimSpace(v)
		}
	}
	return strings.TrimSpace(os.Getenv(key))
}

// read returns the caprock entry in the agent's config at path, or nil. The
// parse is cached on the file's size and modification time: ~/.claude.json
// grows to megabytes, and this runs every time the Second Brain screen opens.
func (g *Registrar) read(agent, path string) *server {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return nil
	}
	if c, ok := g.cache.Load(path); ok {
		if c := c.(cachedRead); c.mod.Equal(fi.ModTime()) && c.size == fi.Size() {
			return c.srv
		}
	}
	b, err := os.ReadFile(path) //nolint:gosec // the agent's own config, at the path it documents
	if err != nil {
		return nil
	}
	var srv *server
	switch agent {
	case Codex, Grok:
		srv = parseCodex(b)
	case OpenClaw:
		srv = parseOpenClaw(b)
	default:
		srv = parseClaude(b)
	}
	g.cache.Store(path, cachedRead{mod: fi.ModTime(), size: fi.Size(), srv: srv})
	return srv
}

// parseClaude finds mcpServers.caprock at the top level of .claude.json: the
// user scope. Gemini CLI's settings.json and Cursor's mcp.json keep their
// servers under the same key in the same shape. Project-scoped entries (under "projects") are not read: Connect
// registers for the user, and that is what the status is about.
func parseClaude(b []byte) *server {
	var cfg struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal(b, &cfg) != nil {
		return nil
	}
	s, ok := cfg.MCPServers[ServerName]
	if !ok {
		return nil
	}
	return &server{command: s.Command, args: s.Args}
}

// parseOpenClaw finds mcp.servers.caprock in OpenClaw's JSON5 config. An
// entry switched off there (`enabled: false`) is not a connection.
func parseOpenClaw(b []byte) *server {
	var cfg struct {
		MCP struct {
			Servers map[string]struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
				Enabled *bool    `json:"enabled"`
			} `json:"servers"`
		} `json:"mcp"`
	}
	if json.Unmarshal(json5ToJSON(b), &cfg) != nil {
		return nil
	}
	s, ok := cfg.MCP.Servers[ServerName]
	if !ok || (s.Enabled != nil && !*s.Enabled) {
		return nil
	}
	return &server{command: s.Command, args: s.Args}
}

// parseCodex finds the [mcp_servers.caprock] table in Codex's config.toml and
// its command and args. A full TOML parser would be a new dependency for two
// keys; this reads the shape `codex mcp add` writes and the one Settings tells
// people to paste: a table header, then `command = "…"` and `args = [ … ]` on
// one line each. A table it cannot read still counts as registered: its
// command reads as "", so the screen offers "Update path".
func parseCodex(b []byte) *server {
	var srv *server
	in := false
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			in = isCaprockTable(line)
			if in && srv == nil {
				srv = &server{}
			}
			continue
		}
		if !in {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.Trim(strings.TrimSpace(key), `"'`) {
		case "command":
			if s, _, ok := tomlString(strings.TrimSpace(val)); ok {
				srv.command = s
			}
		case "args":
			srv.args = tomlStrings(strings.TrimSpace(val))
		}
	}
	return srv
}

// isCaprockTable reports whether a header line opens [mcp_servers.caprock]
// (quoted or not, with or without spaces), not a sub-table such as
// [mcp_servers.caprock.env].
func isCaprockTable(line string) bool {
	if strings.HasPrefix(line, "[[") {
		return false
	}
	end := strings.Index(line, "]")
	if end < 0 {
		return false
	}
	parts := strings.Split(line[1:end], ".")
	if len(parts) != 2 {
		return false
	}
	for i := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(parts[i]), `"'`)
	}
	return parts[0] == "mcp_servers" && parts[1] == ServerName
}

// tomlString reads one basic ("…", with escapes) or literal ('…') string at
// the start of v, and returns it with the rest of v after its closing quote.
func tomlString(v string) (string, string, bool) {
	if v == "" {
		return "", "", false
	}
	switch v[0] {
	case '\'':
		end := strings.IndexByte(v[1:], '\'')
		if end < 0 {
			return "", "", false
		}
		return v[1 : 1+end], v[2+end:], true
	case '"':
		var sb strings.Builder
		for i := 1; i < len(v); i++ {
			c := v[i]
			switch {
			case c == '"':
				return sb.String(), v[i+1:], true
			case c == '\\' && i+1 < len(v):
				i++
				switch v[i] {
				case 'n':
					sb.WriteByte('\n')
				case 't':
					sb.WriteByte('\t')
				default:
					sb.WriteByte(v[i]) // \\ and \" and anything else, as written
				}
			default:
				sb.WriteByte(c)
			}
		}
	}
	return "", "", false
}

// tomlStrings reads a one-line array of strings: ["mcp"] or ['mcp', "x"].
func tomlStrings(v string) []string {
	if !strings.HasPrefix(v, "[") {
		return nil
	}
	v = strings.TrimSpace(v[1:])
	var out []string
	for v != "" && v[0] != ']' {
		s, rest, ok := tomlString(v)
		if !ok {
			return out
		}
		out = append(out, s)
		v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), ","))
	}
	return out
}

// Connect registers this caprock with the agent, for the user (every
// project). Already connected is a no-op; a registration that starts another
// command is removed first, then added again with this one. For Claude Code
// each added subscription not yet connected is then given the same entry in
// its own config directory (ADR-048) — that entry and nothing else from the
// user's config.
func (g *Registrar) Connect(ctx context.Context, agent string) (Status, error) {
	if _, ok := Name[agent]; !ok {
		return Status{}, ErrUnknownAgent
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.Status(agent)
	switch st.State {
	case NotInstalled:
		return st, fmt.Errorf("%s is %w", Name[agent], ErrNotInstalled)
	case Connected:
		if !subsBehind(st.Subscriptions) {
			return st, nil
		}
	}
	exe, err := g.Executable()
	if err != nil {
		return st, err
	}
	if agent == Cursor {
		if err := g.writeCursor(exe); err != nil {
			return g.Status(agent), err
		}
		return g.Status(agent), nil
	}
	if st.State != Connected {
		if st.State == Different {
			if err := g.run(ctx, agent, RemoveArgs(agent), ""); err != nil {
				return g.Status(agent), err
			}
		}
		if err := g.run(ctx, agent, AddArgs(agent, exe), ""); err != nil {
			return g.Status(agent), err
		}
	}
	if agent == Claude {
		var errs []error
		for _, p := range g.profiles() {
			if err := g.connectProfile(ctx, p, exe); err != nil {
				errs = append(errs, err)
			}
		}
		if err := errors.Join(errs...); err != nil {
			return g.Status(agent), err
		}
	}
	return g.Status(agent), nil
}

// ConnectSubscription gives one just-added Claude Code subscription the
// caprock entry when the user's own Claude Code has it connected, and does
// nothing otherwise. It reports whether it registered one. It runs on the
// user's click that added the subscription, never on its own.
func (g *Registrar) ConnectSubscription(ctx context.Context, p Profile) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Status(Claude).State != Connected {
		return false, nil
	}
	exe, err := g.Executable()
	if err != nil {
		return false, err
	}
	if g.profileState(p.Dir) == Connected {
		return false, nil
	}
	return true, g.connectProfile(ctx, p, exe)
}

// subsBehind reports whether a subscription does not start this caprock.
func subsBehind(list []SubStatus) bool {
	for _, s := range list {
		if s.State != Connected {
			return true
		}
	}
	return false
}

// profiles is the added Claude Code subscriptions whose directory exists:
// a removed one is not brought back by a registration.
func (g *Registrar) profiles() []Profile {
	if g.Profiles == nil {
		return nil
	}
	var out []Profile
	for _, p := range g.Profiles() {
		if p.Dir != "" && exists(p.Dir) {
			out = append(out, p)
		}
	}
	return out
}

func (g *Registrar) subStatuses() []SubStatus {
	var out []SubStatus
	for _, p := range g.profiles() {
		out = append(out, SubStatus{ID: p.ID, Label: p.Label, State: g.profileState(p.Dir)})
	}
	return out
}

// profileState reads a subscription's own user-scope registration.
func (g *Registrar) profileState(dir string) string {
	srv := g.read(Claude, filepath.Join(dir, ".claude.json"))
	switch {
	case srv == nil:
		return NotConnected
	case g.matches(srv):
		return Connected
	}
	return Different
}

// connectProfile runs `claude mcp add -s user caprock -- <exe> mcp` with
// CLAUDE_CONFIG_DIR set to the subscription's directory, removing a stale
// entry first.
func (g *Registrar) connectProfile(ctx context.Context, p Profile, exe string) error {
	st := g.profileState(p.Dir)
	if st == Connected {
		return nil
	}
	if st == Different {
		if err := g.run(ctx, Claude, RemoveArgs(Claude), p.Dir); err != nil {
			return fmt.Errorf("subscription %s: %w", p.Label, err)
		}
	}
	if err := g.run(ctx, Claude, AddArgs(Claude, exe), p.Dir); err != nil {
		return fmt.Errorf("subscription %s: %w", p.Label, err)
	}
	return nil
}

// Disconnect removes the caprock registration from the agent's user config.
// Not registered is a no-op. For Claude Code it is removed from every added
// subscription's directory too, whether or not the user's own has it.
func (g *Registrar) Disconnect(ctx context.Context, agent string) (Status, error) {
	if _, ok := Name[agent]; !ok {
		return Status{}, ErrUnknownAgent
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.Status(agent)
	if st.State == NotInstalled {
		return st, nil
	}
	if agent == Claude {
		var errs []error
		for _, p := range g.profiles() {
			if g.profileState(p.Dir) == NotConnected {
				continue
			}
			if err := g.run(ctx, Claude, RemoveArgs(Claude), p.Dir); err != nil {
				errs = append(errs, fmt.Errorf("subscription %s: %w", p.Label, err))
			}
		}
		if err := errors.Join(errs...); err != nil {
			return g.Status(agent), err
		}
	}
	if st.State == NotConnected {
		return g.Status(agent), nil
	}
	if agent == Cursor {
		if err := g.writeCursor(""); err != nil {
			return g.Status(agent), err
		}
		return g.Status(agent), nil
	}
	if err := g.run(ctx, agent, RemoveArgs(agent), ""); err != nil {
		return g.Status(agent), err
	}
	return g.Status(agent), nil
}

// AddArgs is the argv after the agent's CLI that registers exe. Gemini
// CLI's is `gemini mcp add [options] <name> <commandOrUrl> [args...]`, its
// scope "project" unless -s user; Grok's is Codex's spelling
// (docs.x.ai/build/features/mcp-servers: `grok mcp add filesystem -- npx …`).
func AddArgs(agent, exe string) []string {
	switch agent {
	case Claude:
		return []string{"mcp", "add", "-s", "user", ServerName, "--", exe, "mcp"}
	case Gemini:
		return []string{"mcp", "add", "-s", "user", ServerName, exe, "mcp"}
	case OpenClaw:
		return []string{"mcp", "add", ServerName, "--command", exe, "--arg", "mcp", "--no-probe"}
	}
	return []string{"mcp", "add", ServerName, "--", exe, "mcp"}
}

// RemoveArgs is the argv after the agent's CLI that removes the registration.
func RemoveArgs(agent string) []string {
	switch agent {
	case Claude, Gemini:
		return []string{"mcp", "remove", "-s", "user", ServerName}
	case OpenClaw:
		return []string{"mcp", "unset", ServerName}
	}
	return []string{"mcp", "remove", ServerName}
}

// Starts reports whether the agent's own user config already starts a
// caprock MCP server — registered by Connect, by hand, or for Claude Code
// by Caprock's plugin — read from configDir for a subscription's Claude
// Code or Codex (ADR-048), "" for the default. A session Caprock starts is
// then given no second one (ADR-115): the plugin's server has another name
// than `caprock`, and Claude Code would start both.
func (g *Registrar) Starts(agent, configDir string) bool {
	path := g.configPath(agent)
	settings := ""
	if configDir != "" {
		switch agent {
		case Claude:
			path, settings = filepath.Join(configDir, ".claude.json"), filepath.Join(configDir, "settings.json")
		case Codex:
			path = filepath.Join(configDir, "config.toml")
		}
	}
	if path != "" && g.read(agent, path) != nil {
		return true
	}
	if agent != Claude {
		return false
	}
	if settings == "" {
		dir := envValue(g.CachedEnv(), "CLAUDE_CONFIG_DIR")
		if dir == "" {
			home, _ := g.Home()
			dir = filepath.Join(home, ".claude")
		}
		settings = filepath.Join(dir, "settings.json")
	}
	return pluginEnabled(settings)
}

// pluginEnabled reports whether Claude Code's settings at path enable this
// repository's plugin, `caprock@caprock` (docs/mcp.md § Turn it on), in
// enabledPlugins.
func pluginEnabled(path string) bool {
	b, err := os.ReadFile(path) //nolint:gosec // Claude Code's own settings, at the path it documents
	if err != nil {
		return false
	}
	var cfg struct {
		EnabledPlugins map[string]any `json:"enabledPlugins"`
	}
	if json.Unmarshal(b, &cfg) != nil {
		return false
	}
	on, _ := cfg.EnabledPlugins["caprock@caprock"].(bool)
	return on
}

// run starts the agent's CLI with args in the user's environment, from their
// home directory (a user-scope change must not depend on where the daemon was
// started), with no input, and returns what it printed on failure. A
// configDir runs Claude Code on a subscription's directory: CLAUDE_CONFIG_DIR
// replaced, the rest of the environment as it is.
func (g *Registrar) run(ctx context.Context, agent string, args []string, configDir string) error {
	bin := g.Find(agent)
	if bin == "" {
		return fmt.Errorf("%s is %w", Name[agent], ErrNotInstalled)
	}
	timeout := g.Timeout
	if timeout <= 0 {
		timeout = time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := hidewin.CommandContext(ctx, bin, args...)
	cmd.Env = g.Env()
	if configDir != "" {
		cmd.Env = withEnv(cmd.Env, "CLAUDE_CONFIG_DIR", configDir)
	}
	// Caprock's own run, not a session of the user's: the hooks it fires
	// are dropped by the shim (internal/probe).
	cmd.Env = probe.Mark(cmd.Env)
	if home, err := g.Home(); err == nil && home != "" {
		cmd.Dir = home
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("did not finish in %s", timeout)
		}
		return &CLIError{Agent: agent, Output: clip(out.String()), Err: err}
	}
	// The CLI rewrote its config; the next read must not be served from the
	// cache even on a file system with a coarse modification time.
	g.cache.Clear()
	return nil
}

// withEnv is env with key set to value, every earlier setting of key dropped.
func withEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if k, _, ok := strings.Cut(kv, "="); ok && k == key {
			continue
		}
		out = append(out, kv)
	}
	return append(out, key+"="+value)
}

// clip keeps the last part of a CLI's output: the error is at the end, and a
// Node stack trace above it is not for the screen.
func clip(s string) string {
	s = strings.TrimSpace(s)
	const most = 600
	if len(s) <= most {
		return s
	}
	return "…" + s[len(s)-most:]
}

// writeCursor sets mcpServers.caprock in Cursor's ~/.cursor/mcp.json to
// start exe, or removes it when exe is "". Every other key stays as it was,
// in its order; a file that is not a JSON object is left alone with an
// error. The first change saves the file as it was beside it
// (mcp.json.caprock-backup), once.
func (g *Registrar) writeCursor(exe string) error {
	path := g.configPath(Cursor)
	root := hooks.NewObject()
	b, err := os.ReadFile(path) //nolint:gosec // Cursor's own config, at the path it documents
	switch {
	case err == nil:
		v, perr := hooks.ParseOrdered(b)
		o, ok := v.(*hooks.Object)
		if perr != nil || !ok {
			return &CLIError{Agent: Cursor, Err: fmt.Errorf("%s is not a JSON object; fix it or add caprock by hand", path)}
		}
		root = o
		if bk := path + ".caprock-backup"; !exists(bk) {
			if err := os.WriteFile(bk, b, 0o600); err != nil {
				return err
			}
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	case exe == "":
		return nil
	}
	ms, _ := root.Get("mcpServers")
	servers, ok := ms.(*hooks.Object)
	if ms != nil && !ok {
		return &CLIError{Agent: Cursor, Err: fmt.Errorf("mcpServers in %s is not an object", path)}
	}
	if servers == nil {
		servers = hooks.NewObject()
	}
	if exe == "" {
		servers.Delete(ServerName)
	} else {
		srv := hooks.NewObject()
		srv.Set("command", exe)
		srv.Set("args", []any{"mcp"})
		servers.Set(ServerName, srv)
	}
	root.Set("mcpServers", servers)
	out, err := hooks.MarshalIndent(root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := config.WriteFileAtomic(path, out, mode); err != nil {
		return err
	}
	g.cache.Clear()
	return nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
