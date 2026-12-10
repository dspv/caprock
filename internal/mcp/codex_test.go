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
	"testing"
)

// TestMain doubles as a fake codex: with FAKE_CODEX_HELPER=1 this test
// binary prints what `codex exec` was given and exits, so runCodex is tested
// against a real process on every OS.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_CODEX_HELPER") == "1" {
		in, _ := io.ReadAll(os.Stdin)
		wd, _ := os.Getwd()
		fmt.Fprintln(os.Stderr, "progress line")
		if strings.Contains(string(in), "fail") {
			fmt.Fprintln(os.Stderr, "ERROR: not signed in")
			os.Exit(1)
		}
		fmt.Printf("args=%s\nwd=%s\nprompt=%s\n", strings.Join(os.Args[1:], " "), wd, in)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func callAsk(t *testing.T, tool Tool, args string) (string, bool) {
	t.Helper()
	srv := &Server{Name: "codex", Tools: []Tool{tool}}
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ask","arguments":` + args + `}}` + "\n"
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil || len(resp.Result.Content) != 1 {
		t.Fatalf("answer %q: %v", out.String(), err)
	}
	return resp.Result.Content[0].Text, resp.Result.IsError
}

func TestCodexToolRunsCodexExec(t *testing.T) {
	t.Setenv("FAKE_CODEX_HELPER", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	tool := CodexTool(dir, func() string { return exe }, nil)

	text, isErr := callAsk(t, tool, `{"prompt":"draft an email to the team"}`)
	if isErr || !strings.Contains(text, "args=exec --skip-git-repo-check --sandbox read-only\n") ||
		!strings.Contains(text, "prompt=draft an email to the team") {
		t.Fatalf("read-only ask: %q (error %v)", text, isErr)
	}
	// The same folder, however the OS spells it (/private/var, 8.3 names).
	_, rest, _ := strings.Cut(text, "wd=")
	wd, _, _ := strings.Cut(rest, "\n")
	a, errA := os.Stat(wd)
	b, errB := os.Stat(dir)
	if errA != nil || errB != nil || !os.SameFile(a, b) {
		t.Fatalf("not run in the project's folder %s: %q", dir, text)
	}
	if strings.Contains(text, "progress line") {
		t.Fatalf("progress leaked into the answer: %q", text)
	}
	text, isErr = callAsk(t, tool, `{"prompt":"fix it","write":true}`)
	if isErr || !strings.Contains(text, "--sandbox workspace-write") {
		t.Fatalf("write ask: %q", text)
	}
	text, isErr = callAsk(t, tool, `{"prompt":"fail please"}`)
	if !isErr || !strings.Contains(text, "not signed in") {
		t.Fatalf("failed run: %q (error %v)", text, isErr)
	}
}

func TestCodexToolRefusals(t *testing.T) {
	ran := false
	run := func(context.Context, string, string, []string, string) (string, string, error) {
		ran = true
		return "", "", errors.New("exit status 1")
	}
	none := CodexTool(t.TempDir(), func() string { return "" }, run)
	if text, isErr := callAsk(t, none, `{"prompt":"hi"}`); !isErr || !strings.Contains(text, "not installed") {
		t.Fatalf("no codex: %q", text)
	}
	there := CodexTool(t.TempDir(), func() string { return "/bin/codex" }, run)
	if text, isErr := callAsk(t, there, `{"prompt":"  "}`); !isErr || !strings.Contains(text, "empty") {
		t.Fatalf("empty prompt: %q", text)
	}
	if ran {
		t.Fatal("codex ran for a refused ask")
	}
	if text, isErr := callAsk(t, there, `{"prompt":"hi"}`); !isErr || !strings.Contains(text, "exit status 1") {
		t.Fatalf("silent failure: %q", text)
	}
	quiet := CodexTool(t.TempDir(), func() string { return "/bin/codex" }, func(context.Context, string, string, []string, string) (string, string, error) {
		return "  \n", "", nil
	})
	if text, isErr := callAsk(t, quiet, `{"prompt":"hi"}`); isErr || text != "Codex finished without a final message." {
		t.Fatalf("no final message: %q", text)
	}
}

func TestTailWriterKeepsTheEnd(t *testing.T) {
	w := &tailWriter{max: 5}
	_, _ = w.Write([]byte("abc"))
	_, _ = w.Write([]byte("defgh"))
	if w.String() != "defgh" {
		t.Fatalf("tail %q", w.String())
	}
}
