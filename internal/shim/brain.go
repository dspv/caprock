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

// GeminiArg is the argument that makes the shim answer Gemini CLI: the
// settings file Caprock gives a Gemini session it starts registers
// `"<shim>" gemini` for SessionStart and BeforeAgent (ADR-115).
const GeminiArg = "gemini"

// IsBrainArg reports whether a shim argument names an agent RunBrain
// answers.
func IsBrainArg(arg string) bool { return arg == GeminiArg }

// brainBudget is how long a 2nd Brain hook of another agent waits for the
// daemon: the prompt the user just sent waits for it, so it is
// UserPromptSubmit's budget, and a session's opening is given a little more.
func brainBudget(event string) time.Duration {
	switch event {
	case "SessionStart":
		return fireAndForget
	default:
		return promptBudget
	}
}

// RunBrain is one 2nd Brain hook of an agent other than Claude Code and
// Cursor (ADR-115): it forwards the payload to the daemon, which answers
// in that agent's own reply shape or not at all, and prints the answer, or
// `{}` — valid JSON that asks the agent for nothing — on every other path.
// It never fails and never takes longer than the budget (rule 3).
func RunBrain(agent string, stdin io.Reader, stdout io.Writer) {
	reply := []byte(`{}`)
	defer func() {
		if r := recover(); r != nil {
			debugf("%s panic: %v", agent, r)
		}
		_, _ = stdout.Write(append(reply, '\n'))
	}()
	body, err := io.ReadAll(io.LimitReader(stdin, maxStdin))
	if err != nil || len(body) == 0 || probe.Marked() {
		return
	}
	dir, err := config.DataDir()
	if err != nil {
		return
	}
	rt, err := config.ReadRuntime(dir)
	if err != nil {
		return
	}
	budget := brainBudget(hookEventName(body))
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	url := fmt.Sprintf("http://127.0.0.1:%d/v1/hook/brain/%s", rt.Port, agent)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	req.Header.Set("X-Caprock-Ppid", strconv.Itoa(os.Getppid()))
	client := &http.Client{Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext,
		DisableKeepAlives:     true,
		ResponseHeaderTimeout: budget,
	}}
	resp, err := client.Do(req)
	if err != nil {
		debugf("%s post: %v", agent, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || !json.Valid(b) || len(bytes.TrimSpace(b)) == 0 {
		return
	}
	reply = bytes.TrimSpace(b)
}
