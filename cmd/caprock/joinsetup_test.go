package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/joinplan"
)

// `caprock join` prints one line per step as each ends — never twice — and
// closes with the PATH note and the line that frees the user to walk away.
func TestFollowSetupPrintsEachStepOnceAndTheClosingLine(t *testing.T) {
	steps := []joinplan.Step{
		{ID: "tool:node", Kind: joinplan.KindTool, Label: "Node.js", State: joinplan.Pending},
		{ID: "tool:python", Kind: joinplan.KindTool, Label: "Python", State: joinplan.Pending},
		{ID: "repo:1", Kind: joinplan.KindRepo, Label: "Clone app", State: joinplan.Pending},
	}
	at := func(states ...string) joinplan.Progress {
		p := joinplan.Progress{From: "MacBook"}
		for i, s := range steps {
			s.State = states[i]
			switch states[i] {
			case joinplan.OK:
				s.Detail = "Installed."
			case joinplan.Failed:
				s.Detail = "Not installed: winget said no"
			}
			p.Steps = append(p.Steps, s)
		}
		return p
	}
	reads := []joinplan.Progress{
		{}, // nothing pushed yet
		at("running", "pending", "pending"),
		at("ok", "running", "pending"),
		at("ok", "running", "pending"),
		at("ok", "failed", "running"),
	}
	final := at("ok", "failed", "ok")
	final.Done = true
	reads = append(reads, final)
	i := 0
	read := func() (joinplan.Progress, error) {
		if i == 0 {
			i++
			return joinplan.Progress{}, errors.New("not yet")
		}
		p := reads[i]
		if i < len(reads)-1 {
			i++
		}
		return p, nil
	}
	var out bytes.Buffer
	clock := time.Unix(0, 0)
	followSetup(&out, "MacBook", steps, read, func() {}, time.Hour, func() time.Time { return clock })
	s := out.String()
	for _, want := range []string{
		"Setting this computer up from MacBook",
		"  [ok] Node.js: Installed\n",
		"  [failed] Python: Not installed: winget said no\n",
		"  [ok] Clone app: Installed\n",
		"open a new one to use them here",
		"1 step(s) did not finish",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Count(s, "Node.js") != 1 {
		t.Fatalf("a step printed twice:\n%s", s)
	}
	if !strings.HasSuffix(s, "Done. You can close this window; the rest is on the main computer.\n") {
		t.Fatalf("closing line:\n%s", s)
	}
}

// With nothing changing for the quiet time it stops waiting and says where
// the setup is still visible; the clock is the test's own.
func TestFollowSetupStopsWaitingWhenNothingChanges(t *testing.T) {
	steps := []joinplan.Step{{ID: "tool:git", Label: "Git", State: joinplan.Pending}}
	clock := time.Unix(0, 0)
	read := func() (joinplan.Progress, error) {
		return joinplan.Progress{Steps: []joinplan.Step{{ID: "tool:git", Label: "Git", State: joinplan.Running}}}, nil
	}
	var out bytes.Buffer
	followSetup(&out, "MacBook", steps, read, func() { clock = clock.Add(time.Minute) }, 10*time.Minute, func() time.Time { return clock })
	if !strings.Contains(out.String(), "No word from MacBook") || !strings.Contains(out.String(), "the rest is on the main computer") {
		t.Fatalf("%s", out.String())
	}
}

// The one PowerShell line: the site's installer, then the daemon the app put
// in %LOCALAPPDATA%\Caprock, by its full path.
func TestWindowsJoinLine(t *testing.T) {
	got := windowsJoinLine("cj1-abc")
	if got != `irm https://caprock.dev/win.ps1 | iex; & "$env:LOCALAPPDATA\Caprock\caprock.exe" join cj1-abc` {
		t.Fatalf("%s", got)
	}
}
