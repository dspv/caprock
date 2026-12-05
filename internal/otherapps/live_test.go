package otherapps

import (
	"testing"
	"time"
)

func TestProcsCheck(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	cases := []struct {
		name  string
		procs *Procs
		agent string
		want  Live
	}{
		{"no table", nil, "codex", Live{State: NoTable}},
		{"nothing runs", NewProcs(nil), "codex", Live{State: NotRunning}},
		{"id on the command line", NewProcs([]Process{{Agent: "codex", Argv: []string{"codex", "resume", "thread-0001"}, Cwd: other}}), "codex", Live{State: Running, ByID: true}},
		{"its folder", NewProcs([]Process{{Agent: "codex", Argv: []string{"codex"}, Cwd: dir}}), "codex", Live{State: Running}},
		{"another folder", NewProcs([]Process{{Agent: "codex", Argv: []string{"codex"}, Cwd: other}}), "codex", Live{State: NotRunning}},
		{"another agent", NewProcs([]Process{{Agent: "opencode", Argv: []string{"opencode"}, Cwd: dir}}), "codex", Live{State: NotRunning}},
		{"a host", NewProcs([]Process{{Agent: "codex", Argv: []string{"codex", "app-server"}, Cwd: "/"}}), "codex", Live{State: CannotTell, Host: "codex app-server"}},
		{"opencode serve", NewProcs([]Process{{Agent: "opencode", Argv: []string{"opencode", "serve"}, Cwd: other}}), "opencode", Live{State: CannotTell, Host: "opencode serve"}},
		{"unreadable", NewProcs([]Process{{Agent: "codex", Unread: true}}), "codex", Live{State: CannotTell}},
		{"folder beats a host", NewProcs([]Process{{Agent: "codex", Argv: []string{"codex", "app-server"}, Cwd: "/"}, {Agent: "codex", Argv: []string{"codex"}, Cwd: dir}}), "codex", Live{State: Running}},
	}
	for _, c := range cases {
		if got := c.procs.Check(c.agent, dir, "thread-0001"); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestAgentOf(t *testing.T) {
	cases := map[string][]string{
		"codex":    {"node", "/usr/local/lib/node_modules/@openai/codex/bin/codex.js", "resume", "x"},
		"opencode": {"opencode", "--session", "ses_1"},
		"cursor":   {"cursor-agent", "--resume", "c1"},
		"hermes":   {"python3", "/home/u/.local/bin/hermes", "chat"},
		"":         {"node", "vite"},
	}
	for want, argv := range cases {
		if got := agentOf(argv[0], argv); got != want {
			t.Errorf("%v: %q, want %q", argv, got, want)
		}
	}
	if agentOf(`C:\Tools\codex.exe`, nil) != "codex" {
		t.Error("codex.exe")
	}
}

// The card's "still running" mark uses the same evidence as Continue.
func TestCardRunningFollowsTheProcessTable(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	rows := []Row{
		{SessionID: "quiet-0001", Agent: "codex", Cwd: dir, Status: "idle", LastEventAt: now.Add(-time.Minute).UnixMilli()},
		{SessionID: "held-00001", Agent: "codex", Cwd: t.TempDir(), Status: "idle", LastEventAt: now.Add(-5 * time.Hour).UnixMilli()},
	}
	env := Env{Now: now, Rows: rows, Procs: NewProcs([]Process{{Agent: "codex", Argv: []string{"codex", "resume", "held-00001"}, Cwd: "/elsewhere"}})}
	app := []string{"", ""}
	a, _ := session(env, 0, app, nil, nil)
	b, _ := session(env, 1, app, nil, nil)
	if a.Running || !b.Running {
		t.Fatalf("written a minute ago, no process: %v; quiet five hours, a process on it: %v", a.Running, b.Running)
	}
	// Without a table, the old clock rule.
	env.Procs = nil
	a, _ = session(env, 0, app, nil, nil)
	b, _ = session(env, 1, app, nil, nil)
	if !a.Running || b.Running {
		t.Fatalf("no table: %v %v", a.Running, b.Running)
	}
}
