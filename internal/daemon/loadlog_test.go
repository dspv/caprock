package daemon

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/serverorder"
)

// Minutes go into ten-minute buckets: the most agents and memory, the short
// minutes counted; a bucket closes when the next one starts and is then
// written, and a week of them is kept across a restart.
func TestTheLoadHistoryKeepsAWeekOfBuckets(t *testing.T) {
	dir := t.TempDir()
	l := openLoadLog(dir)
	t0 := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		m := loadMinute{agents: 2 + i%3, agentBytes: uint64(i) << 30, total: 16 << 30, short: i < 3}
		if l.add(t0.Add(time.Duration(i)*time.Minute), m) {
			t.Fatalf("minute %d closed a bucket", i)
		}
	}
	if !l.add(t0.Add(10*time.Minute), loadMinute{agents: 1}) {
		t.Fatal("the next bucket did not close the first")
	}
	all := l.all()
	if len(all) != 2 {
		t.Fatalf("buckets: %+v", all)
	}
	b := all[0]
	if b.At != t0.UnixMilli() || b.Minutes != 10 || b.Agents != 4 || b.AgentBytes != 9<<30 || b.Short != 3 || b.Total != 16<<30 {
		t.Fatalf("bucket: %+v", b)
	}
	if err := l.save(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, LoadFile)); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("file: %v %v", fi, err)
	}
	again := openLoadLog(dir)
	if got := again.all(); len(got) != 1 || got[0] != b {
		t.Fatalf("after a restart: %+v", got)
	}

	// A week later the old bucket is gone once a bucket closes.
	later := t0.Add(8 * 24 * time.Hour)
	again.add(later, loadMinute{agents: 1})
	again.add(later.Add(serverorder.BucketSpan), loadMinute{agents: 1})
	for _, b := range again.all() {
		if b.At < later.Add(-7*24*time.Hour).UnixMilli() {
			t.Fatalf("a bucket older than a week was kept: %+v", b)
		}
	}
}

// Swap growing is a quarter of a gigabyte more than the minute before.
func TestSwapGrewSinceTheMinuteBefore(t *testing.T) {
	l := openLoadLog("")
	if l.swapGrew(1 << 30) {
		t.Fatal("the first reading grew")
	}
	if l.swapGrew(1<<30 + 100<<20) {
		t.Fatal("100 MB more grew")
	}
	if !l.swapGrew(1<<30 + 400<<20) {
		t.Fatal("300 MB more did not grow")
	}
}

// The banner's gate besides the load: the switch, Not now for 14 days,
// Remind me later for 3, no computer linked and no order on its way.
func TestSuggestGate(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	day := func(n int) int64 { return now.Add(-time.Duration(n) * 24 * time.Hour).UnixMilli() }
	for _, c := range []struct {
		name             string
		on               bool
		later, soon      int64
		linked, ordering int
		want             bool
	}{
		{"on, never dismissed", true, 0, 0, 0, 0, true},
		{"switched off", false, 0, 0, 0, 0, false},
		{"Not now 3 days ago", true, day(3), 0, 0, 0, false},
		{"Not now 15 days ago", true, day(15), 0, 0, 0, true},
		{"Remind me later 2 days ago", true, 0, day(2), 0, 0, false},
		{"Remind me later 4 days ago", true, 0, day(4), 0, 0, true},
		{"Remind me later 4 days ago, Not now 5", true, day(5), day(4), 0, 0, false},
		{"a computer is linked", true, 0, 0, 1, 0, false},
		{"an order on its way", true, 0, 0, 0, 1, false},
	} {
		if got := suggestGate(c.on, c.later, c.soon, c.linked, c.ordering, now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if adviceHere("darwin") != "Mac" || adviceHere("linux") != "computer" {
		t.Error("names")
	}
}
