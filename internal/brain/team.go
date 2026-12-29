package brain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// Comparing a memory the user is about to propose to their team with the
// team's own (contract 1.6, issue #1194): the conflict check's question,
// asked once, when the form is open, by the reader in use and within the
// daily limit. It goes where a read goes and nowhere else.

// Said is one memory as the comparison reads it.
type Said struct{ Title, Text string }

// Clash is what the comparison found about one of the team's memories.
type Clash struct {
	At     int    // index among the ones compared
	Class  string // ConflictSame, ConflictUpdates or ConflictContradicts
	Reason string // for ConflictContradicts
}

func saidLine(s Said) string {
	line := strings.Join(strings.Fields(redact.String(s.Title)), " ")
	if t := strings.Join(strings.Fields(redact.String(s.Text)), " "); t != "" {
		line += " — " + clip(t, ruleSummaryRunes)
	}
	return line
}

func teamPrompt(mine Said, theirs []Said) string {
	var b strings.Builder
	b.WriteString("The pairs (title — summary). The newer one of every pair is the same decision:\n")
	for i, o := range theirs {
		fmt.Fprintf(&b, "\nPair %d\nNewer: %s\nOlder: %s\n", i+1, saidLine(mine), saidLine(o))
	}
	return b.String()
}

// CompareTeam says which of theirs mine repeats, updates or contradicts. why
// is RuleOff, RuleLimit, RuleNoReader or RuleFailed when nothing was
// compared: the user can propose all the same. memory is the 2nd Brain
// memory proposed, for the run's record.
func (e *Engine) CompareTeam(ctx context.Context, memory int64, mine Said, theirs []Said) (found []Clash, why string) {
	switch {
	case len(theirs) == 0:
		return nil, ""
	case !e.Enabled():
		return nil, RuleOff
	case e.capReached(ctx) != "":
		return nil, RuleLimit
	}
	if _, r := e.using(ctx); r == nil {
		return nil, RuleNoReader
	}
	ctx, cancel := context.WithTimeout(ctx, RuleTimeout)
	defer cancel()
	// Counted with the other one-off questions a click asks.
	run := e.newRun(ctx, store.BrainRun{SessionID: store.BrainRuleSession, FromEventID: memory, ThroughEventID: memory, StartedAt: e.now().UnixMilli()})
	res, err := e.call(ctx, Request{System: ConflictSystem, Prompt: teamPrompt(mine, theirs), Schema: ConflictSchema}, &run)
	var verdicts map[int]conflictVerdict
	if err == nil {
		verdicts, err = ParseConflicts(res.JSON, len(theirs))
	}
	run.FinishedAt, run.Status = e.now().UnixMilli(), store.BrainRunOK
	if err != nil {
		run.Status, run.Error = store.BrainRunFailed, clip(err.Error(), 500)
	}
	wctx, wcancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer wcancel()
	if _, werr := store.InsertBrainRun(wctx, e.Store.DB(), run); werr != nil {
		e.log().Warn("second brain: could not record a team comparison", "component", "brain", "err", werr)
	}
	if err != nil {
		e.log().Warn("second brain: a team comparison failed", "component", "brain", "err", err)
		return nil, RuleFailed
	}
	for i := range theirs {
		v, ok := verdicts[i+1]
		v.Reason = strings.Join(strings.Fields(redact.String(v.Reason)), " ")
		if !ok || v.Class == ConflictUnrelated || v.Class == ConflictContradicts && v.Reason == "" {
			continue
		}
		c := Clash{At: i, Class: v.Class}
		if v.Class == ConflictContradicts {
			c.Reason = v.Reason
		}
		found = append(found, c)
	}
	return found, ""
}
