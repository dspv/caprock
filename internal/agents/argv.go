package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// launchInput is what every agent's argv is built from. The fields are the
// dialog's choices in Caprock's own vocabulary — Claude Code's permission-mode
// names — and each builder translates them into its CLI's, or leaves them off
// where the CLI has no counterpart.
type launchInput struct {
	// SessionID is the fresh id Caprock records a new session under.
	SessionID string
	Cwd       string
	Model     string
	Mode      string
	// Effort is the reasoning effort to start at, already checked against
	// the agent's own levels (effortFor); "" leaves the agent's default.
	Effort string
	// Resume is the stored session being continued; NativeResume is the
	// agent's own id for it, which differs only for a Codex or OpenCode
	// session Caprock started (sessions.native_id).
	Resume       string
	NativeResume string
	Fork         bool
	// Port is the loopback port OpenCode's own server is told to listen on,
	// so Caprock can learn the session id it creates. 0 for everyone else.
	Port int
	// Prompt is the first message, sent as the session starts — a relay's
	// brief, which the user has read and approved. Only for a new session.
	Prompt string
	// AddDirs are directories outside the working directory that the session
	// is allowed to read without being asked: the places Caprock itself
	// writes files the user then refers to (a pasted screenshot, a quick
	// chat's own folder). Without them a user who has
	// `permissions.blockReadsOutsideWorkingDirectories` on is asked about
	// Caprock's own files.
	AddDirs []string
	// RepoDirs are the other member repositories of the multi-repo project
	// the session starts in (ADR-055): Claude Code and Codex get each as
	// --add-dir, Gemini CLI as --include-directories; OpenCode and Grok
	// have no such flag and start in the project's folder without them.
	RepoDirs []string
	// SystemPrompt is the project's instructions for every agent in it:
	// appended to Claude Code's own system prompt, and Codex's
	// developer_instructions; "" for none.
	SystemPrompt string
	// AllowBypass adds --allow-dangerously-skip-permissions to a Claude Code
	// start in any other mode, so Shift+Tab reaches bypass in that session
	// (ADR-054). Set only when the one-time bypass warning was accepted in
	// the settings the session reads: the flag opens the session on that
	// warning otherwise, exactly as --dangerously-skip-permissions does
	// (read in 2.1.296), and its default answer is "No, exit".
	AllowBypass bool
	Extra       []string
	// OpenCodeMajor is the major version of the OpenCode about to start
	// (opencode.go); 0 when unknown, which builds OpenCode 1's command line.
	OpenCodeMajor int
	// OpenRouter is a Codex or OpenCode session on the user's OpenRouter key
	// (ADR-125): the provider for this run only, the key in the environment
	// (provider.go). Model is already in OpenRouter's spelling.
	OpenRouter bool
	// Now is the clock a new OpenCode 2 session id is stamped from; zero
	// means the wall clock.
	Now time.Time
	// MCP is the caprock binary this run registers as its `caprock` MCP
	// server, through the CLI's own per-launch mechanism, so 2nd Brain's
	// tools are there without a line in the user's config (ADR-115); ""
	// registers nothing — Memory between sessions off, a scheduled job, or
	// the user's own config already starts it.
	MCP string
	// PreambleFile is a file holding the 2nd Brain preamble, for a CLI that
	// takes instructions as a file rather than as text (OpenCode's
	// `instructions`); "" for none.
	PreambleFile string
}

// now is in.Now, or the wall clock.
func (in launchInput) now() time.Time {
	if in.Now.IsZero() {
		return time.Now()
	}
	return in.Now
}

// launch is one agent's start: its arguments, the environment it adds, and
// the id Caprock records the session under.
type launch struct {
	args      []string
	env       []string
	sessionID string
	// nativeID is the agent's own id for a new session, when Caprock can name
	// it at the start (OpenCode 2's --session creates the session under the
	// id it is given); "" when the agent names it later or not at all.
	nativeID string
	// typed is a first message to type into the TUI once it is ready rather
	// than pass on the command line (OpenCode 2, see opencodeV2Launch).
	typed string
}

// builders is the table ADR-026 asked for once a third CLI arrived: one
// function per agent, each written from that CLI's own --help (the flags and
// the versions they were read from are in .ai/16-opencode.md and
// .ai/19-codex.md), and none sharing a guess about another's spelling.
var builders = map[string]func(launchInput) (launch, error){
	AgentClaude:   claudeLaunch,
	AgentGemini:   geminiLaunch,
	AgentCodex:    codexLaunch,
	AgentOpenCode: opencodeLaunch,
	AgentGrok:     grokLaunch,
	AgentHermes:   hermesLaunch,
	AgentCursor:   cursorLaunch,
}

//nolint:unparam // one signature for every builder; Claude Code's has nothing to refuse
func claudeLaunch(in launchInput) (launch, error) {
	l := launch{sessionID: in.SessionID}
	switch {
	case in.Resume != "" && in.Fork:
		// A branch: the original keeps running under its own id, and this
		// process gets a fresh one. Both flags are required together —
		// Claude Code refuses --session-id with --resume otherwise.
		l.args, _ = resumeArgs(AgentClaude, in.Resume, true)
		l.args = append(l.args, "--session-id", in.SessionID)
	case in.Resume != "":
		// Continuing the same conversation, which already has an id.
		l.args, _ = resumeArgs(AgentClaude, in.Resume, false)
		l.sessionID = in.Resume
	default:
		l.args = []string{"--session-id", in.SessionID}
	}
	if in.Model != "" {
		l.args = append(l.args, "--model", in.Model)
	}
	// `--effort <level>`: this session only, over the effortLevel setting,
	// and not persisted (code.claude.com/docs/en/cli-reference, 2026-11-23).
	if in.Effort != "" {
		l.args = append(l.args, "--effort", in.Effort)
	}
	// "Bypass · never asks" is spawned as `--dangerously-skip-permissions`,
	// the flag the orchestrator has always used for its own unattended
	// workers. Claude Code maps it to the same mode as `--permission-mode
	// bypassPermissions` (read in 2.1.292: `dangerouslySkipPermissions ?
	// "bypassPermissions" : permissionMode`); one spelling for both paths
	// keeps the first-run warning and its consent (ADR-041) on one flag. The
	// two are not combined.
	//
	// Neither lifts `permissions.blockReadsOutsideWorkingDirectories`, an
	// opt-in perimeter that asks in every mode — the owner's prompt flood of
	// 2026-10-07 was that setting, not the mode. AddDirs below answers it for
	// the directories Caprock itself writes.
	switch in.Mode {
	case "":
	case "bypassPermissions":
		l.args = append(l.args, "--dangerously-skip-permissions")
	default:
		l.args = append(l.args, "--permission-mode", in.Mode)
	}
	if in.AllowBypass && in.Mode != "bypassPermissions" {
		l.args = append(l.args, "--allow-dangerously-skip-permissions")
	}
	// `--add-dir <directories...>` is variadic (read in 2.1.296's --help and
	// its option parser): after `--add-dir a`, every following word up to the
	// next option is another directory — a first message passed as the
	// positional prompt included. `--add-dir=a` takes exactly one value and
	// ends there, so each directory is spelled that way.
	for _, d := range append(append([]string(nil), in.AddDirs...), in.RepoDirs...) {
		l.args = append(l.args, "--add-dir="+d)
	}
	// Appended, not --system-prompt: Claude Code keeps its own and the
	// project's instructions come after it, on a resume as well as a start.
	if in.SystemPrompt != "" {
		l.args = append(l.args, "--append-system-prompt", in.SystemPrompt)
	}
	// `--mcp-config <configs...>`: "Load MCP servers from JSON files or
	// strings (space-separated)" (code.claude.com/docs/en/cli-reference,
	// read 2026-11-29). Variadic like --add-dir, so the = form, one value.
	// It adds to the user's servers; --strict-mcp-config is never passed.
	if in.MCP != "" {
		l.args = append(l.args, "--mcp-config="+mcpServersJSON(in.MCP))
	}
	l.args = append(l.args, in.Extra...)
	// `claude [options] [prompt]`: a positional prompt starts the interactive
	// session with it already sent.
	if p := promptArg(in); p != "" {
		l.args = append(l.args, p)
	}
	return l, nil
}

func geminiLaunch(in launchInput) (launch, error) {
	if in.Resume != "" {
		return launch{}, errors.New("caprock does not continue Gemini sessions; start a new one")
	}
	// Gemini CLI refuses to start in a directory it has not been told to
	// trust, and in a PTY nobody is watching that is an invisible hang rather
	// than an error. Caprock only ever launches a directory the user picked in
	// the dialog, which is the same consent the prompt asks for.
	l := launch{sessionID: in.SessionID, args: []string{"--skip-trust", "--session-id", in.SessionID}}
	if in.Model != "" {
		l.args = append(l.args, "-m", in.Model)
	}
	// Gemini spells the permission modes differently and accepts only its own
	// four; an unmapped mode is left off rather than guessed at.
	if mode := geminiApprovalMode(in.Mode); mode != "" {
		l.args = append(l.args, "--approval-mode", mode)
	}
	// `--include-directories`: "Additional directories to include in the
	// workspace" (an array option, so the = form, one value each).
	for _, d := range in.RepoDirs {
		l.args = append(l.args, "--include-directories="+d)
	}
	l.args = append(l.args, in.Extra...)
	// -i/--prompt-interactive: "Execute the provided prompt and continue in
	// interactive mode" (-p would run headless and exit).
	if p := promptArg(in); p != "" {
		l.args = append(l.args, "--prompt-interactive", p)
	}
	return l, nil
}

// codexLaunch starts the Codex TUI (codex-cli 0.160.0).
//
//   - `codex resume <id>` continues a thread; there is no flag that sets a new
//     thread's id, so a new session is linked to its rollout afterwards
//     (sessionlink).
//   - `--no-daemon` keeps the session in the process Caprock started rather
//     than in a shared background server it did not, so pause and kill act on
//     the work itself.
//   - `-c projects={"<cwd>"={trust_level="trusted"}}` answers the folder-trust
//     prompt for this run only. It is a per-invocation override: nothing is
//     written to ~/.codex/config.toml.
func codexLaunch(in launchInput) (launch, error) {
	l := launch{sessionID: in.SessionID}
	if in.Resume != "" {
		native := in.NativeResume
		if native == "" {
			native = in.Resume
		}
		args, err := resumeArgs(AgentCodex, native, in.Fork)
		if err != nil {
			return launch{}, err
		}
		l.args = args
		l.sessionID = in.Resume
	}
	l.args = append(l.args, "--no-daemon", "-c", codexTrust(in.Cwd))
	if in.OpenRouter {
		l.args = append(l.args, codexOpenRouterArgs()...)
	}
	// Codex's own key for instructions added to its system ones (codex-cli
	// 0.161.0: a rule set this way was followed, multi-line and quoted text
	// included). AGENTS.md in the repository still applies beside it.
	if in.SystemPrompt != "" {
		l.args = append(l.args, "-c", "developer_instructions="+tomlString(in.SystemPrompt))
	}
	// The caprock MCP server for this run only: `-c key=value` takes a
	// dotted path and a TOML value, and [mcp_servers.<id>] takes command
	// and args (developers.openai.com/codex/config-reference, read
	// 2026-11-29). Nothing is written to config.toml.
	if in.MCP != "" {
		l.args = append(l.args, "-c", "mcp_servers.caprock.command="+tomlString(in.MCP), "-c", `mcp_servers.caprock.args=["mcp"]`)
	}
	if in.Model != "" {
		l.args = append(l.args, "-m", in.Model)
	}
	// The config key for this run only, as the trust override above: nothing
	// is written to config.toml.
	if in.Effort != "" {
		l.args = append(l.args, "-c", "model_reasoning_effort="+tomlString(in.Effort))
	}
	l.args = append(l.args, codexPermissions(in.Mode)...)
	// `--add-dir <DIR>`: "Additional directories that should be writable
	// alongside the primary workspace" (codex-cli 0.161.0), one per flag.
	for _, d := range in.RepoDirs {
		l.args = append(l.args, "--add-dir", d)
	}
	l.args = append(l.args, in.Extra...)
	// `codex [OPTIONS] [PROMPT]`: the TUI opens with the prompt sent.
	if p := promptArg(in); p != "" {
		l.args = append(l.args, p)
	}
	return l, nil
}

// codexPermissions maps a Claude permission mode onto Codex's two axes, the
// sandbox (-s) and when to ask (-a). Modes with no honest counterpart are left
// off and the user's own config.toml decides.
func codexPermissions(mode string) []string {
	switch mode {
	case "acceptEdits":
		// Edits inside the workspace without asking; anything else asks the
		// person. Since Codex 0.180.0 an unset reviewer means a second model
		// answers here (openai/codex #68884), so the reviewer is named.
		return []string{"--sandbox", "workspace-write", "--ask-for-approval", "on-request", "-c", `approvals_reviewer="user"`}
	case "plan":
		// Reads, changes nothing.
		return []string{"--sandbox", "read-only", "--ask-for-approval", "on-request"}
	case "bypassPermissions":
		return []string{"--dangerously-bypass-approvals-and-sandbox"}
	default:
		return nil
	}
}

// codexTrust is the -c value that marks the directory trusted for one run. The
// path is written as a TOML basic string, so a quote or a Windows backslash in
// it cannot end the key early. Both spellings are trusted when the directory
// is reached through a symlink (/tmp is /private/tmp on macOS), because Codex
// looks the folder up by the path it resolved.
func codexTrust(cwd string) string {
	paths := []string{cwd}
	if real, err := filepath.EvalSymlinks(cwd); err == nil && real != cwd {
		paths = append(paths, real)
	}
	parts := make([]string, 0, len(paths))
	for _, p := range paths {
		parts = append(parts, tomlString(p)+`={trust_level="trusted"}`)
	}
	return "projects={" + strings.Join(parts, ",") + "}"
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// opencodeLaunch starts the OpenCode TUI: OpenCode 2's when the binary says
// it is 2.x (opencodeV2Launch, opencode.go), otherwise OpenCode 1's
// (opencode 1.15.10), below.
//
//   - `--session <id>` continues a session; a new one gets its id from
//     OpenCode when the first message is sent, which Caprock learns from the
//     TUI's own server (`--port`, see sessionlink).
//   - `-m provider/model` is OpenCode's model syntax.
//   - Permissions: `plan` is OpenCode's built-in `plan` agent (`--agent plan`,
//     edits denied); `acceptEdits` sets OPENCODE_PERMISSION={"bash":"ask"} so
//     commands ask while edits go through. OpenCode's default already lets
//     its build agent use every tool, and an override cannot remove the asks
//     its config keeps for directories outside the project, so bypass is left
//     to the user's own config rather than claimed.
func opencodeLaunch(in launchInput) (launch, error) {
	if in.OpenCodeMajor >= 2 {
		return opencodeV2Launch(in)
	}
	l := launch{sessionID: in.SessionID}
	if in.Resume != "" {
		native := in.NativeResume
		if native == "" {
			native = in.Resume
		}
		args, err := resumeArgs(AgentOpenCode, native, in.Fork)
		if err != nil {
			return launch{}, err
		}
		l.args = args
		l.sessionID = in.Resume
	}
	if in.Port > 0 {
		l.args = append(l.args, "--port", strconv.Itoa(in.Port))
	}
	if in.Model != "" {
		l.args = append(l.args, "-m", in.Model)
	}
	switch in.Mode {
	case "plan":
		l.args = append(l.args, "--agent", "plan")
	case "acceptEdits":
		l.env = append(l.env, `OPENCODE_PERMISSION={"bash":"ask"}`)
	}
	// OPENCODE_CONFIG_CONTENT, "Inline json config content", merged over
	// the user's config (the repository's v1 config docs, read 2026-11-29).
	cfg := map[string]any{}
	opencodeBrain(cfg, in, 1)
	if in.OpenRouter {
		openCodeOpenRouter(cfg)
	}
	if len(cfg) > 0 {
		b, _ := json.Marshal(cfg)
		l.env = append(l.env, "OPENCODE_CONFIG_CONTENT="+string(b))
	}
	l.args = append(l.args, in.Extra...)
	// --prompt: "prompt to use", sent when the TUI opens.
	if p := promptArg(in); p != "" {
		l.args = append(l.args, "--prompt", p)
	}
	return l, nil
}

// mcpServersJSON is the {"mcpServers": …} object that starts exe's MCP
// server as `caprock`, the shape Claude Code's .mcp.json and --mcp-config
// take (and Cursor's mcp.json, Gemini CLI's settings).
func mcpServersJSON(exe string) string {
	b, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{
		"caprock": map[string]any{"command": exe, "args": []string{"mcp"}},
	}})
	return string(b)
}

// promptArg is the first message as one argument, or "" when there is none or
// the session is being resumed (a resume has its conversation already). A
// leading dash would be read as a flag by every one of these parsers, so such
// a prompt is given a leading space, which no agent minds.
func promptArg(in launchInput) string {
	p := strings.TrimRight(in.Prompt, " \t\r\n")
	if strings.TrimSpace(p) == "" || in.Resume != "" {
		return ""
	}
	if strings.HasPrefix(p, "-") {
		p = " " + p
	}
	return p
}

// flattenForBatch makes a prompt safe to pass through a Windows .cmd or .bat
// shim (how npm installs Claude Code, Codex and Gemini CLI there): cmd.exe ends
// the command line at a newline and expands %VAR%, so lines are joined and
// percent signs doubled. The brief survives as one paragraph.
func flattenForBatch(p string) string {
	p = strings.ReplaceAll(p, "\r\n", "\n")
	lines := strings.Split(p, "\n")
	kept := lines[:0]
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			kept = append(kept, t)
		}
	}
	return strings.ReplaceAll(strings.Join(kept, " / "), "%", "%%")
}

// freePort asks the kernel for a loopback port nobody holds. It is released
// before OpenCode binds it, so another process could take it in between; the
// cost of that is a session that is not linked, never a wrong link, because
// whatever answers on the port would have to speak OpenCode's event stream.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
