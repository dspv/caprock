package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/api"
)

// The phone mirrors one list, in the order it was reported: the window on
// screen whose tabs changed last. A heartbeat repeating a list does not make
// it the latest, a reorder does, and a week without a report drops a viewer.
func TestOpenTabsLatestKeepsOrderAndPicksTheLastChanged(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	tabs := newOpenTabs("")
	tabs.now = func() time.Time { return now }
	if _, _, ok := tabs.latest(); ok {
		t.Fatal("no viewer has reported, yet a list is known")
	}
	must := func(viewer string, ids ...string) {
		t.Helper()
		if err := tabs.report(viewer, ids); err != nil {
			t.Fatal(err)
		}
	}
	want := func(ids ...string) {
		t.Helper()
		got, _, ok := tabs.latest()
		if !ok || !slices.Equal(got, ids) {
			t.Fatalf("latest = %v %v, want %v", got, ok, ids)
		}
	}
	must("mac", "c", "a", "b")
	want("c", "a", "b")
	now = now.Add(time.Minute)
	must("browser", "x")
	want("x")
	// The Mac's heartbeat repeats its list: the browser's change is still the last.
	now = now.Add(time.Minute)
	must("mac", "c", "a", "b")
	want("x")
	// A drag on the Mac is a change, in its new order.
	now = now.Add(time.Minute)
	must("mac", "a", "c", "b")
	want("a", "c", "b")
	// The Mac goes quiet past tabPresentFor while the browser keeps beating:
	// the one on screen wins over a later change.
	for i := 0; i < 4; i++ {
		now = now.Add(10 * time.Minute)
		must("browser", "x")
	}
	want("x")
	// A week with no report from either: nothing is known.
	now = now.Add(tabReportTTL + time.Minute)
	if got, _, ok := tabs.latest(); ok {
		t.Fatalf("expired lists still answer %v", got)
	}
}

// A file written before lists carried their change time still reads, and its
// report time stands for the change, so a heartbeat does not move it.
func TestOpenTabsReadsAFileWithoutChangeTimes(t *testing.T) {
	dir := t.TempDir()
	at := time.UnixMilli(1_800_000_000_000)
	old := `{"viewers":{"mac":{"at":1800000000000,"sessions":["b","a"]},"tab":{"at":1799999990000,"sessions":["z"]}}}`
	if err := os.WriteFile(filepath.Join(dir, openTabsFile), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	tabs := newOpenTabs(dir)
	tabs.now = func() time.Time { return at.Add(time.Minute) }
	if got, _, ok := tabs.latest(); !ok || !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("latest = %v %v", got, ok)
	}
	if err := tabs.report("tab", []string{"z"}); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := tabs.latest(); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("a heartbeat took the mirror: %v", got)
	}
	if !tabs.open()["z"] || !tabs.open()["a"] {
		t.Fatal("the idle end lost a tab")
	}
}

func pendingIDs(ps []api.PendingTab) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.SessionID)
	}
	return out
}

// A pending open is kept in the file beside the viewers' lists, so a daemon
// restarted before any window opened still has it; a claim takes it once;
// one past pendingOpenTTL is gone, and only the newest pendingOpenMax stay.
func TestPendingTabOpens(t *testing.T) {
	dir := t.TempDir()
	now := time.UnixMilli(1_800_000_000_000)
	clock := func() time.Time { return now }
	tabs := newOpenTabs(dir)
	tabs.now = clock
	if err := tabs.report("mac", []string{"x"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if err := tabs.AddPending(api.PendingTab{SessionID: id, Name: "job " + id}); err != nil {
			t.Fatal(err)
		}
	}
	// Asked again for a: moved to the end, once.
	now = now.Add(time.Second)
	if err := tabs.AddPending(api.PendingTab{SessionID: "a", Name: "job a2"}); err != nil {
		t.Fatal(err)
	}

	again := newOpenTabs(dir)
	again.now = clock
	got := again.Pending()
	if !slices.Equal(pendingIDs(got), []string{"b", "a"}) || got[1].Name != "job a2" || got[0].At != 1_800_000_000_000 {
		t.Fatalf("after a restart: %+v", got)
	}
	if l, _, ok := again.latest(); !ok || !slices.Equal(l, []string{"x"}) {
		t.Fatalf("the viewers' lists were lost beside the pending opens: %v %v", l, ok)
	}

	// Two windows claim b at once: exactly one gets it.
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if again.ClaimPending("b") {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("b was claimed %d times", wins.Load())
	}
	if again.ClaimPending("nope") {
		t.Fatal("an unknown open was claimed")
	}
	if ids := pendingIDs(newOpenTabs(dir).Pending()); !slices.Equal(ids, []string{"a"}) {
		t.Fatalf("the claim was not written: %v", ids)
	}

	// A day later a is expired: not listed, and not claimable.
	now = now.Add(pendingOpenTTL + time.Minute)
	if ps := again.Pending(); len(ps) != 0 {
		t.Fatalf("an expired open is listed: %+v", ps)
	}
	if again.ClaimPending("a") {
		t.Fatal("an expired open was claimed")
	}

	// At most pendingOpenMax, the newest kept.
	for i := range pendingOpenMax + 5 {
		if err := again.AddPending(api.PendingTab{SessionID: fmt.Sprintf("s%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	ids := pendingIDs(again.Pending())
	if len(ids) != pendingOpenMax || ids[0] != "s5" || ids[len(ids)-1] != fmt.Sprintf("s%d", pendingOpenMax+4) {
		t.Fatalf("kept %v", ids)
	}
}
