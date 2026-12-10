package main

import (
	"fmt"
	"os"
	"path/filepath"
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
