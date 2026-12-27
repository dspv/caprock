package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/config"
)

// ownHome gives the test a home of its own, with none of this machine's agents
// in it, and a temporary directory it can look into.
func ownHome(t *testing.T) (home, tmp string) {
	t.Helper()
	home, tmp = t.TempDir(), t.TempDir()
	for k, v := range map[string]string{
		"HOME": home, "USERPROFILE": home, "APPDATA": filepath.Join(home, "AppData", "Roaming"), "LOCALAPPDATA": filepath.Join(home, "AppData", "Local"),
		"XDG_CONFIG_HOME": "", "XDG_DATA_HOME": "", "CODEX_HOME": "", "OPENCODE_DB": "", "HERMES_HOME": "",
		"TMPDIR": tmp, "TMP": tmp, "TEMP": tmp, config.EnvDataDir: filepath.Join(home, "no", "caprock"),
	} {
		t.Setenv(k, v)
	}
	return home, tmp
}

func files(t *testing.T, root string) (out []string) {
	t.Helper()
	if err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		out = append(out, p)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// With no daemon, `caprock cost` reads the agents' own files and answers; it
// writes nothing at home and leaves nothing behind.
func TestCostWithNoDaemon(t *testing.T) {
	home, tmp := ownHome(t)
	for src, dst := range map[string]string{
		"transcripts/normal.jsonl":  ".claude/projects/-Users-dev-proj/s1.jsonl",
		"codex/rollout-basic.jsonl": ".codex/sessions/2026/09/06/rollout-2026-09-06T08-32-41-01a075d9-2b63-7200-b3e2-bfeac9416f15.jsonl",
	} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", filepath.FromSlash(src)))
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(home, filepath.FromSlash(dst))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := files(t, home)
	out, err := runCLI(t, "cost", "--by", "agent", "--since", "all", "--json")
	if err != nil {
		t.Fatal(err)
	}
	note, body, _ := strings.Cut(out, "\n") // stderr first; runCLI keeps both
	if note != onceNote {
		t.Errorf("first line %q, want %q", note, onceNote)
	}
	var r costReport
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatalf("%v in:\n%s", err, out)
	}
	var agents []string
	for _, x := range r.Rows {
		agents = append(agents, x.Agent)
		if x.TokensOut == 0 {
			t.Errorf("%s: no output tokens", x.Agent)
		}
	}
	slices.Sort(agents)
	if !slices.Equal(agents, []string{"claude", "codex"}) {
		t.Errorf("agents %v, want claude and codex", agents)
	}
	if after := files(t, home); !slices.Equal(before, after) {
		t.Errorf("the home changed:\n%v\n%v", before, after)
	}
	if left := files(t, tmp); len(left) != 1 {
		t.Errorf("left behind: %v", left[1:])
	}
}

// A computer with no agent's history gets an answer, not an error, and no
// folder an agent would have made.
func TestCostWithNoDaemonAndNoSessions(t *testing.T) {
	home, _ := ownHome(t)
	out, err := runCLI(t, "cost")
	if err != nil || !strings.Contains(out, "Nothing recorded yet") {
		t.Errorf("%v:\n%s", err, out)
	}
	if left := files(t, home); len(left) != 1 {
		t.Errorf("made at home: %v", left[1:])
	}
}
