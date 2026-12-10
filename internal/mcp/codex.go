package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dspv/caprock/internal/hidewin"
)

// `caprock mcp codex`: the MCP server behind *Codex as a helper* (issue
// #1351, .ai/03-contracts.md § Codex as Claude's helper). Claude Code starts
// it in the project's folder, where the Inspector's switch registered it at
// local scope; its one tool, ask, runs `codex exec` there on the user's own
// Codex sign-in and answers with Codex's final message. It talks to no
// daemon and opens no port: Codex's traffic to OpenAI is Codex's own, as
// Claude Code's is Claude Code's.
//
// The run is an ordinary `codex exec`: it writes its rollout under
// ~/.codex/sessions, and Caprock reads it as a run of the Claude Code session
// that started it (ADR-121: codex's parent is this server, whose parent is
// that session's claude), with its cost.

// CodexInstructions is the line a client may show its model about the server.
const CodexInstructions = "Codex (OpenAI's coding agent, on the user's own ChatGPT sign-in) is your helper in this project. " +
	"Call ask when the user asks for Codex, wants a second opinion, or wants a draft (an email, a reply, a summary) from it. " +
	"Give Codex everything it needs in the prompt: it does not see this conversation. A run can take minutes."

// CodexRunner runs codex with args in dir, the prompt on stdin, and returns
// its standard output, and the end of its standard error on a failure.
type CodexRunner func(ctx context.Context, bin, dir string, args []string, prompt string) (stdout string, stderr string, err error)

// CodexArgs is the argv after `codex` for one ask: `codex exec` reads the
// prompt from stdin when none is given, runs read-only unless write, and
// prints only its final message on stdout (learn.chatgpt.com/docs/
// non-interactive-mode, read 2026-12-10). A folder that is not a Git
// repository is allowed: drafting an email needs none.
func CodexArgs(write bool) []string {
	sandbox := "read-only"
	if write {
		sandbox = "workspace-write"
	}
	return []string{"exec", "--skip-git-repo-check", "--sandbox", sandbox}
}

// CodexTool is the ask tool, run in cwd. find resolves the codex binary ("" when
// absent); run nil runs the real one.
func CodexTool(cwd string, find func() string, run CodexRunner) Tool {
	if run == nil {
		run = runCodex
	}
	return Tool{
		Name:  "ask",
		Title: "Ask Codex",
		Description: "Give Codex a task or a question in this project and get its final answer. " +
			"Codex works in this folder, read-only unless write is true (then it may edit files here). " +
			"It does not see this conversation: say everything it needs.",
		Schema: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"prompt"}, "properties": map[string]any{
			"prompt": map[string]any{"type": "string", "description": "What Codex should do or answer, with all the context it needs."},
			"write":  map[string]any{"type": "boolean", "description": "Let Codex edit files in this folder. Off by default."},
		}},
		OpenWorld: true,
		Writes:    true,
		Call: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Prompt string `json:"prompt"`
				Write  bool   `json:"write"`
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, errors.New("ask takes {prompt, write?}")
			}
			if strings.TrimSpace(a.Prompt) == "" {
				return nil, errors.New("prompt is empty")
			}
			bin := find()
			if bin == "" {
				return nil, errors.New("codex is not installed on this computer: install it from Caprock's setup checklist, then try again")
			}
			out, errOut, err := run(ctx, bin, cwd, CodexArgs(a.Write), a.Prompt)
			if err != nil {
				if msg := strings.TrimSpace(errOut); msg != "" {
					return nil, fmt.Errorf("codex exec failed: %s", msg)
				}
				return nil, fmt.Errorf("codex exec failed: %w", err)
			}
			if out = strings.TrimSpace(out); out == "" {
				return "Codex finished without a final message.", nil
			}
			return out, nil
		},
	}
}

// runCodex runs the real codex. Its progress on standard error can be long:
// only its end is kept, for a failure's message.
func runCodex(ctx context.Context, bin, dir string, args []string, prompt string) (string, string, error) {
	cmd := hidewin.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	cmd.Stdin = strings.NewReader(prompt)
	var out bytes.Buffer
	tail := &tailWriter{max: 2000}
	cmd.Stdout, cmd.Stderr = &out, tail
	err := cmd.Run()
	return out.String(), tail.String(), err
}

// tailWriter keeps the last max bytes written to it.
type tailWriter struct {
	max int
	b   []byte
}

var _ io.Writer = (*tailWriter)(nil)

func (w *tailWriter) Write(p []byte) (int, error) {
	w.b = append(w.b, p...)
	if over := len(w.b) - w.max; over > 0 {
		w.b = append(w.b[:0], w.b[over:]...)
	}
	return len(p), nil
}

func (w *tailWriter) String() string { return string(w.b) }
