package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
)

// exportData makes a data directory with one session in it, or with none.
func exportData(t *testing.T, rows bool) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.EnvDataDir, dir)
	ctx := context.Background()
	st, err := store.Open(ctx, config.DBPath(dir), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if !rows {
		return dir
	}
	if err := store.UpsertSession(ctx, st.DB(), "s1", store.SessionPatch{Cwd: "/work", Agent: "claude"}); err != nil {
		t.Fatal(err)
	}
	ev := &event.Event{Ts: time.Now(), SessionID: "s1", Source: event.SourceTranscript, Kind: event.KindTurnUser, Key: "k1", Payload: []byte(`{}`)}
	if _, err := store.InsertEvent(ctx, st.DB(), ev); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runExport runs the command with standard error, and standard output when
// outTTY, standing in for a terminal.
func runExport(t *testing.T, errTTY, outTTY bool, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	old := isTerminal
	t.Cleanup(func() { isTerminal = old })
	isTerminal = func(w io.Writer) bool {
		return (errTTY && w == io.Writer(&errOut)) || (outTTY && w == io.Writer(&out))
	}
	cmd := exportCmd()
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err = cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestExportTeamLine(t *testing.T) {
	const line = "This export is from this computer's Caprock only. A whole team in one table, on a server you run, free for up to 5 developers: https://caprock.dev/teams/?ref=cli-export#pricing\n"
	exportData(t, true)

	plain, said, err := runExport(t, false, false, "sessions")
	if err != nil || said != "" || !strings.Contains(plain, "s1") {
		t.Fatalf("no terminal: stdout %q stderr %q err %v", plain, said, err)
	}
	piped, said, err := runExport(t, true, false, "sessions")
	if err != nil || said != line {
		t.Errorf("a pipe with a terminal: stderr %q err %v", said, err)
	}
	if piped != plain {
		t.Errorf("standard output changed: %q, want %q", piped, plain)
	}
	file := filepath.Join(t.TempDir(), "s.tsv")
	_, said, err = runExport(t, true, true, "sessions", "--out", file)
	if err != nil || said != "1 sessions rows → "+file+"\n"+line {
		t.Errorf("a file: stderr %q err %v", said, err)
	}
	if b, _ := os.ReadFile(file); string(b) != plain {
		t.Errorf("the file changed: %q, want %q", b, plain)
	}

	for name, c := range map[string]struct {
		outTTY bool
		args   []string
		fails  bool
	}{
		"read on the terminal": {outTTY: true, args: []string{"sessions"}},
		"--out -":              {outTTY: true, args: []string{"sessions", "--out", "-"}},
		"events":               {args: []string{"events"}},
		"the default table":    {},
		"one agent":            {args: []string{"sessions", "--agent", "claude"}},
		"no rows":              {args: []string{"sessions", "--since", "2999-01-01"}},
		"an error":             {args: []string{"sessions", "--format", "xml"}, fails: true},
	} {
		_, said, err := runExport(t, true, c.outTTY, c.args...)
		if (err != nil) != c.fails || strings.Contains(said, "cli-export") {
			t.Errorf("%s: stderr %q err %v", name, said, err)
		}
	}
}

func TestExportTeamLineNeverInATeam(t *testing.T) {
	dir := exportData(t, true)
	if err := team.Save(dir, team.State{Server: "https://t.example", MachineID: "m", Team: "Platform"}); err != nil {
		t.Fatal(err)
	}
	if _, said, err := runExport(t, true, false, "sessions"); err != nil || said != "" {
		t.Errorf("joined: stderr %q err %v", said, err)
	}
	if err := os.WriteFile(filepath.Join(dir, team.StateFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, said, err := runExport(t, true, false, "sessions"); err != nil || said != "" {
		t.Errorf("a state that cannot be read: stderr %q err %v", said, err)
	}
}

func TestExportTeamLineNotWithoutRows(t *testing.T) {
	exportData(t, false)
	if _, said, err := runExport(t, true, false, "sessions"); err != nil || said != "" {
		t.Errorf("an empty database: stderr %q err %v", said, err)
	}
}
