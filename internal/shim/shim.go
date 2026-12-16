// Package shim is the hook shim logic shared by the caprock-hook binary and the
// hidden `caprock hook` fallback command. It reads a hook payload from stdin,
// POSTs it to the local daemon, and never fails: every error path is silent and
// the caller exits 0. See .ai/03-contracts.md § Hook shim.
package shim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/probe"
)

const (
	maxStdin      = 4 << 20
	fireAndForget = 900 * time.Millisecond  // total budget for non-Stop events (< 1s)
	stopBudget    = 5 * time.Second         // Stop request-response budget
	handoffBudget = 1500 * time.Millisecond // SessionStart: in front of a prompt
	// promptBudget is UserPromptSubmit's: the prompt the user just sent waits
	// for it, so it is the shortest. The daemon answers within 150ms of
	// recording the event or not at all (ADR-111).
	promptBudget = 400 * time.Millisecond
	// DebugEnv, when set, appends diagnostics to <data_dir>/hook-debug.log.
	DebugEnv = "CAPROCK_HOOK_DEBUG"
)

// Run executes one shim invocation. It returns nothing: callers always exit 0.
func Run(stdin io.Reader, stdout io.Writer) {
	defer func() {
		if r := recover(); r != nil {
			debugf("panic: %v", r)
		}
	}()
	body, err := io.ReadAll(io.LimitReader(stdin, maxStdin))
	if err != nil || len(body) == 0 {
		debugf("stdin: %v (len=%d)", err, len(body))
		return
	}
	if probe.Marked() {
		// One of Caprock's own short runs (`claude mcp list` and the like):
		// not a session of the user's, so not one to record.
		debugf("dropped: %s from a Caprock probe", hookEventName(body))
		return
	}
	dir, err := config.DataDir()
	if err != nil {
		debugf("data dir: %v", err)
		return
	}
	rt, err := config.ReadRuntime(dir)
	if err != nil {
		debugf("runtime.json: %v", err) // daemon not running: drop silently
		return
	}
	// Three events expect an answer on a budget of their own: Stop (the
	// orchestrator's decision), SessionStart (what the last session in this
	// repository left behind) and UserPromptSubmit (the 2nd Brain memories a
	// prompt names). PreToolUse and PostToolUse may carry one too — a
	// neighbour's message or a warning that another session just edited the
	// file (ADR-123) — read on the fire-and-forget budget the shim always
	// waited on them, so a tool call waits no longer than it did. The rest
	// are fire-and-forget, which keeps a hook off a keystroke's path.
	name := hookEventName(body)
	isStop := name == "Stop"
	isPrompt := name == "UserPromptSubmit"
	isTool := name == "PreToolUse" || name == "PostToolUse"
	wantsReply := isStop || isPrompt || isTool || name == "SessionStart"
	budget := fireAndForget
	switch {
	case isStop:
		budget = stopBudget
	case isPrompt:
		// The user has pressed Enter and is watching. A miss is silence:
		// the prompt goes as typed, and the event is still recorded — the
		// daemon writes it whether or not anyone waits for the answer.
		budget = promptBudget
	case isTool:
		// The budget every tool hook always had.
		budget = fireAndForget
	case wantsReply:
		// Shorter than Stop's: this one sits in front of a session opening, and
		// a person watching a prompt that has not appeared yet will forgive
		// nothing. A daemon that cannot answer in this long has nothing worth
		// waiting for, and the session simply starts as it does today.
		budget = handoffBudget
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	url := fmt.Sprintf("http://127.0.0.1:%d/v1/hook", rt.Port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		debugf("request: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	// The pid of the process that ran this hook — Claude Code itself, since the
	// shim is its child. It is how the daemon can tell a session that is quiet
	// from one that is gone, without guessing from a clock: no hook payload
	// carries a pid, and a session's own process is the only thing that
	// actually answers "is this still open".
	//
	// A header rather than a field in the body: the body is forwarded verbatim
	// and belongs to Claude Code, and the shim's first rule is to never be the
	// reason a session breaks.
	req.Header.Set("X-Caprock-Ppid", strconv.Itoa(os.Getppid()))
	client := &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext,
			DisableKeepAlives:     true,
			ResponseHeaderTimeout: budget,
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		debugf("post: %v", err)
		return
	}
	defer resp.Body.Close()
	if !wantsReply || resp.StatusCode != http.StatusOK {
		return
	}
	reply, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || len(bytes.TrimSpace(reply)) == 0 || !json.Valid(reply) {
		return
	}
	// The only stdout the shim ever produces: a hook decision for Claude Code.
	_, _ = stdout.Write(reply)
}

func hookEventName(body []byte) string {
	var p struct {
		Name string `json:"hook_event_name"`
	}
	_ = json.Unmarshal(body, &p)
	return p.Name
}

func debugf(format string, args ...any) {
	if os.Getenv(DebugEnv) == "" {
		return
	}
	dir, err := config.DataDir()
	if err != nil {
		return
	}
	f, err := os.OpenFile(config.HookDebugLogPath(dir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s "+format+"\n", append([]any{time.Now().Format(time.RFC3339)}, args...)...)
}
