package store

import (
	"context"
	"testing"
	"time"
)

func TestLiveShareLogKeepsNinetyDays(t *testing.T) {
	st := openCompactTest(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	add := func(at time.Time, session, action string) {
		t.Helper()
		if err := AddLiveShareEntry(ctx, st.DB(), LiveShareEntry{Ts: at.UnixMilli(), ShareID: "x", SessionID: session, Actor: "Ana", Member: "m1", Action: action, Text: "hi"}); err != nil {
			t.Fatal(err)
		}
	}
	add(now.Add(-LiveShareLogKeep-time.Hour), "s1", "joined")
	add(now.Add(-time.Hour), "s1", "said")
	add(now, "s2", "said")
	add(now, "s1", "removed")
	es, err := LiveShareLog(ctx, st.DB(), "s1", 10)
	if err != nil || len(es) != 2 || es[0].Action != "removed" || es[1].Action != "said" || es[1].Text != "hi" || es[1].Member != "m1" {
		t.Errorf("%+v %v", es, err)
	}
}
