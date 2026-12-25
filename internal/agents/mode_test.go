package agents

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestCarriedModePassesOnlyWhatTheFlagAccepts(t *testing.T) {
	for in, want := range map[string]string{
		"bypassPermissions": "bypassPermissions",
		"acceptEdits":       "acceptEdits",
		"plan":              "plan",
		"auto":              "auto",
		"default":           "", // Claude Code's word for its own default: no flag starts it
		"":                  "",
		"somethingNew":      "",
	} {
		if got := CarriedMode(in); got != want {
			t.Errorf("CarriedMode(%q) = %q, want %q", in, got, want)
		}
	}
}

// One rule for every continuation (resume, relay, move): the session's own
// reported mode, "default" included, and the spawn preference only when it
// never reported one.
func TestContinueModeKeepsTheSessionsOwnMode(t *testing.T) {
	for _, tc := range []struct{ reported, spawn, want string }{
		{"default", "bypassPermissions", ""}, // it asked before, it asks after
		{"bypassPermissions", "plan", "bypassPermissions"},
		{"plan", "bypassPermissions", "plan"},
		{"acceptEdits", "", "acceptEdits"},
		{"", "bypassPermissions", "bypassPermissions"}, // never reported: the preference
		{"", "", ""},
		{"somethingNew", "bypassPermissions", ""}, // reported, but no flag takes it
	} {
		if got := ContinueMode(tc.reported, tc.spawn); got != tc.want {
			t.Errorf("ContinueMode(%q, %q) = %q, want %q", tc.reported, tc.spawn, got, tc.want)
		}
	}
}

// A carried mode reaches Claude Code's argv on a resume and on a fork alike.
//
// Bypass is the exception: it is spelled --dangerously-skip-permissions,
// because --permission-mode bypassPermissions leaves the session asking (see
// claudeLaunch). The owner's "never asks" has to actually never ask.
func TestResumeCarriesTheModeOntoTheCommandLine(t *testing.T) {
	for _, fork := range []bool{false, true} {
		l, err := claudeLaunch(launchInput{SessionID: "new", Resume: "old", Fork: fork, Mode: "acceptEdits"})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for i, a := range l.args {
			if a == "--permission-mode" && i+1 < len(l.args) && l.args[i+1] == "acceptEdits" {
				found = true
			}
		}
		if !found {
			t.Errorf("fork=%v: argv %v has no --permission-mode acceptEdits", fork, l.args)
		}
	}
}

// Bypass never asks, so it is the orchestrator's own flag rather than a mode
// that keeps prompting. The two are never combined: Claude Code takes one.
func TestBypassSkipsPermissionsOutright(t *testing.T) {
	for _, fork := range []bool{false, true} {
		l, err := claudeLaunch(launchInput{SessionID: "new", Resume: "old", Fork: fork, Mode: "bypassPermissions"})
		if err != nil {
			t.Fatal(err)
		}
		skip, mode := false, false
		for _, a := range l.args {
			switch a {
			case "--dangerously-skip-permissions":
				skip = true
			case "--permission-mode":
				mode = true
			}
		}
		if !skip || mode {
			t.Errorf("fork=%v: argv %v, want --dangerously-skip-permissions and no --permission-mode", fork, l.args)
		}
	}
}

// Caprock writes files the user then refers to by path — a pasted screenshot
// — outside every working directory. Naming them keeps a user who has the
// read block on from being asked about Caprock's own files.
func TestOwnDirectoriesAreAllowedToBeRead(t *testing.T) {
	l, err := claudeLaunch(launchInput{SessionID: "s", AddDirs: []string{"/data/paste", "/data/chats"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range l.args {
		if d, ok := strings.CutPrefix(a, "--add-dir="); ok {
			got = append(got, d)
		}
	}
	if len(got) != 2 || got[0] != "/data/paste" || got[1] != "/data/chats" {
		t.Errorf("argv %v, want --add-dir for each of /data/paste and /data/chats", l.args)
	}
}

// A project's instructions are appended to Claude Code's own system prompt,
// on a start and on a resume; none, no flag.
func TestProjectPromptIsAppended(t *testing.T) {
	for _, in := range []launchInput{
		{SessionID: "s", SystemPrompt: "Answer in British English."},
		{SessionID: "s", Resume: "old", SystemPrompt: "Answer in British English."},
	} {
		l, err := claudeLaunch(in)
		if err != nil {
			t.Fatal(err)
		}
		at := -1
		for i, a := range l.args {
			if a == "--append-system-prompt" {
				at = i
			}
		}
		if at < 0 || at+1 >= len(l.args) || l.args[at+1] != "Answer in British English." {
			t.Errorf("resume=%q: argv %v, want --append-system-prompt with the text", in.Resume, l.args)
		}
		for _, a := range l.args {
			if a == "--system-prompt" {
				t.Errorf("argv %v replaces Claude Code's own system prompt", l.args)
			}
		}
	}
	l, _ := claudeLaunch(launchInput{SessionID: "s"})
	for _, a := range l.args {
		if a == "--append-system-prompt" {
			t.Errorf("argv %v has a prompt flag with no prompt", l.args)
		}
	}
}

// Codex takes the project's instructions as a config override, quoted as TOML
// so quotes and newlines survive; codex-cli 0.161.0 followed such a rule.
func TestProjectPromptReachesCodex(t *testing.T) {
	text := "Rules:\n- Say \"hi\" first."
	want := `developer_instructions="Rules:\u000A- Say \"hi\" first."`
	for _, in := range []launchInput{
		{SessionID: "s", Cwd: t.TempDir(), SystemPrompt: text},
		{SessionID: "s", Cwd: t.TempDir(), Resume: "old", SystemPrompt: text},
	} {
		l, err := codexLaunch(in)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for i, a := range l.args {
			if a == want && i > 0 && l.args[i-1] == "-c" {
				found = true
			}
		}
		if !found {
			t.Errorf("resume=%q: argv %q, want -c %s", in.Resume, l.args, want)
		}
	}
	l, _ := codexLaunch(launchInput{SessionID: "s", Cwd: t.TempDir()})
	for _, a := range l.args {
		if strings.HasPrefix(a, "developer_instructions=") {
			t.Errorf("argv %v has instructions with none set", l.args)
		}
	}
}

// The Second Brain preamble follows the project's instructions in a Codex,
// Grok or Hermes session's own (developer_instructions, --rules,
// HERMES_EPHEMERAL_SYSTEM_PROMPT). Claude Code and Gemini CLI get it from
// their start hooks, so their command lines carry none; a scheduled job's
// session gets none either (ADR-115).
func TestPreambleReachesCodexGrokAndHermes(t *testing.T) {
	trustTestHome(t)
	const pre = "You are running in Caprock."
	for _, tc := range []struct {
		agent, project string
		auto           bool
		want           string
	}{
		{AgentCodex, "Use make.", false, "developer_instructions=" + tomlString("Use make.\n\n"+pre)},
		{AgentCodex, "", false, "developer_instructions=" + tomlString(pre)},
		{AgentGrok, "Use make.", false, "Use make.\n\n" + pre},
		{AgentHermes, "Use make.", false, hermesPromptEnv + "=Use make.\n\n" + pre},
		{AgentCodex, "", true, ""},
		{AgentClaude, "", false, ""},
		{AgentGemini, "", false, ""},
	} {
		m, _, f := newMgr(t)
		m.ProjectPrompt = func(string) string { return tc.project }
		m.Brain = func(string, string) BrainLaunch { return BrainLaunch{Preamble: pre} }
		if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Agent: tc.agent, Automation: tc.auto}); err != nil {
			t.Fatal(err)
		}
		args := append(append([]string(nil), f.lastSpec.Args...), f.lastSpec.Env...)
		has := false
		for _, a := range args {
			has = has || strings.Contains(a, pre)
		}
		switch {
		case tc.want == "" && has:
			t.Errorf("%s auto=%v: argv %q carries the preamble", tc.agent, tc.auto, args)
		case tc.want != "" && !slices.Contains(args, tc.want):
			t.Errorf("%s: argv/env %q, want %q", tc.agent, args, tc.want)
		}
		m.Shutdown()
	}
}

// The caprock MCP server reaches a session for that run alone, in each
// CLI's documented per-launch spelling (ADR-115); Gemini's travels in its
// settings file (Env), and a scheduled job's session gets none.
func TestMCPIsRegisteredPerLaunch(t *testing.T) {
	trustTestHome(t)
	const exe = "/opt/caprock/bin/caprock"
	for _, tc := range []struct {
		agent string
		want  []string
	}{
		{AgentClaude, []string{`--mcp-config={"mcpServers":{"caprock":{"args":["mcp"],"command":"/opt/caprock/bin/caprock"}}}`}},
		{AgentCodex, []string{`mcp_servers.caprock.command="/opt/caprock/bin/caprock"`, `mcp_servers.caprock.args=["mcp"]`}},
		{AgentGemini, []string{"GEMINI_CLI_SYSTEM_SETTINGS_PATH=/tmp/gemini.json"}},
	} {
		m, _, f := newMgr(t)
		m.Brain = func(agent, _ string) BrainLaunch {
			bl := BrainLaunch{Preamble: "p", MCP: exe}
			if agent == AgentGemini {
				bl = BrainLaunch{Preamble: "p", Env: []string{"GEMINI_CLI_SYSTEM_SETTINGS_PATH=/tmp/gemini.json"}}
			}
			return bl
		}
		if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Agent: tc.agent}); err != nil {
			t.Fatal(err)
		}
		all := append(append([]string(nil), f.lastSpec.Args...), f.lastSpec.Env...)
		for _, w := range tc.want {
			if !slices.Contains(all, w) {
				t.Errorf("%s: %q lacks %q", tc.agent, all, w)
			}
		}
		m.Shutdown()
		m, _, f = newMgr(t)
		m.Brain = func(string, string) BrainLaunch { return BrainLaunch{MCP: exe} }
		if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Agent: tc.agent, Automation: true}); err != nil {
			t.Fatal(err)
		}
		for _, a := range f.lastSpec.Args {
			if strings.Contains(a, exe) {
				t.Errorf("%s: a scheduled job's session got the server: %q", tc.agent, f.lastSpec.Args)
			}
		}
		m.Shutdown()
	}
}

// A project's Team (ADR-131) follows its instructions in the system prompt
// of a Claude Code or Codex session, and a team's session is given the
// caprock MCP server when 2nd Brain gave it none, so its lead can call
// start_teammate; outside a team neither changes.
func TestProjectTeamReachesTheSession(t *testing.T) {
	trustTestHome(t)
	const exe = "/opt/caprock/bin/caprock"
	for _, tc := range []struct {
		agent, team string
		want        []string
		none        string
	}{
		{AgentClaude, "Team: Codex scrapes.", []string{"--append-system-prompt", "Use make.\n\nTeam: Codex scrapes.", `--mcp-config={"mcpServers":{"caprock":{"args":["mcp"],"command":"/opt/caprock/bin/caprock"}}}`}, ""},
		{AgentCodex, "Team: Claude deploys.", []string{"developer_instructions=" + tomlString("Use make.\n\nTeam: Claude deploys."), `mcp_servers.caprock.command="/opt/caprock/bin/caprock"`}, ""},
		{AgentClaude, "", []string{"Use make."}, "--mcp-config"},
	} {
		m, _, f := newMgr(t)
		m.ProjectPrompt = func(string) string { return "Use make." }
		var asked string
		m.ProjectTeam = func(_, agent string) string { asked = agent; return tc.team }
		m.TeamMCP = func(string, string) string { return exe }
		if _, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Agent: tc.agent}); err != nil {
			t.Fatal(err)
		}
		if asked != tc.agent {
			t.Errorf("roster asked for %q, want %q", asked, tc.agent)
		}
		for _, w := range tc.want {
			if !slices.Contains(f.lastSpec.Args, w) {
				t.Errorf("%s: argv %q, want %q", tc.agent, f.lastSpec.Args, w)
			}
		}
		if tc.none != "" {
			for _, a := range f.lastSpec.Args {
				if strings.HasPrefix(a, tc.none) {
					t.Errorf("%s with no team: argv %q has %s", tc.agent, f.lastSpec.Args, tc.none)
				}
			}
		}
		m.Shutdown()
	}
}
