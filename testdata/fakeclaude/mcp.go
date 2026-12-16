package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// fakeMCPList is the default answer of `claude mcp list`, in Claude Code's
// format (code.claude.com/docs/en/mcp, read 2026-12-10).
const fakeMCPList = `Checking MCP server health…

notes: node notes-server.mjs - ✔ Connected
sentry: https://mcp.sentry.dev/mcp (HTTP) - ! Needs authentication
claude.ai Google Drive: https://drivemcp.googleapis.com/mcp/v1 - ! Needs authentication
broken: npx broken-mcp - ✘ Failed to connect
`

// mcpList answers `claude mcp list`: fake-mcp-list.txt from the
// configuration directory (CLAUDE_CONFIG_DIR), else from the working folder,
// else fakeMCPList. A test proves by the file which folder and sign-in the
// command ran with. A file named fake-mcp-list.fail beside it makes it exit 1
// after printing.
func mcpList() {
	noteProbe("list")
	out, fail := fakeMCPList, false
	for _, dir := range []string{os.Getenv("CLAUDE_CONFIG_DIR"), "."} {
		if dir == "" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, "fake-mcp-list.txt")); err == nil {
			out = string(b)
			_, err := os.Stat(filepath.Join(dir, "fake-mcp-list.fail"))
			fail = err == nil
			break
		}
	}
	fmt.Print(out)
	if fail {
		os.Exit(1)
	}
	os.Exit(0)
}

// mcpChange answers `claude mcp add [-s scope] <name> -- <command…>` and
// `claude mcp remove [-s scope] <name>` by changing the list mcpList prints:
// a stdio server line added as connected, or the named line dropped. Each
// call's argv is appended to fake-mcp-calls.txt beside the list, so a test
// sees the scope it was asked for. An add of a name already listed, or a
// remove of one that is not, fails as Claude Code's does.
func mcpChange(args []string) {
	noteProbe(args[0])
	dir := "."
	for _, d := range []string{os.Getenv("CLAUDE_CONFIG_DIR"), "."} {
		if d == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "fake-mcp-list.txt")); err == nil {
			dir = d
			break
		}
	}
	calls, _ := os.OpenFile(filepath.Join(dir, "fake-mcp-calls.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if calls != nil {
		fmt.Fprintln(calls, strings.Join(args, " "))
		_ = calls.Close()
	}
	list := fakeMCPList
	if b, err := os.ReadFile(filepath.Join(dir, "fake-mcp-list.txt")); err == nil {
		list = string(b)
	}
	name, command := "", []string(nil)
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			command = args[i+1:]
			i = len(args)
		case a == "-s" || a == "--scope" || a == "-t" || a == "--transport":
			i++
		case name == "" && !strings.HasPrefix(a, "-"):
			name = a
		}
	}
	var kept []string
	found := false
	for _, line := range strings.Split(strings.TrimRight(list, "\n"), "\n") {
		if name != "" && strings.HasPrefix(line, name+": ") {
			found = true
			if args[0] == "remove" {
				continue
			}
		}
		kept = append(kept, line)
	}
	switch {
	case args[0] == "add" && found:
		fmt.Printf("MCP server %s already exists in local config\n", name)
		os.Exit(1)
	case args[0] == "remove" && !found:
		fmt.Printf("No local-scoped MCP server found with name: %s\n", name)
		os.Exit(1)
	case args[0] == "add":
		kept = append(kept, fmt.Sprintf("%s: %s - ✔ Connected", name, strings.Join(command, " ")))
		fmt.Printf("Added stdio MCP server %s to local config\n", name)
	default:
		fmt.Printf("Removed MCP server %s from local config\n", name)
	}
	if err := os.WriteFile(filepath.Join(dir, "fake-mcp-list.txt"), []byte(strings.Join(kept, "\n")+"\n"), 0o600); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	os.Exit(0)
}

// noteProbe appends "<what> probe=<CAPROCK_PROBE>" to fake-mcp-probe.txt in
// the working folder. Real Claude Code runs the SessionStart and SessionEnd
// hooks even for `mcp list` and `mcp add/remove`, and a hook inherits its
// environment; a test reads this file to prove Caprock started the run
// marked as its own probe (internal/probe), so the shim drops those hooks.
func noteProbe(what string) {
	f, err := os.OpenFile("fake-mcp-probe.txt", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s probe=%s\n", what, os.Getenv("CAPROCK_PROBE"))
	_ = f.Close()
}
