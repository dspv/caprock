package codex

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Between full walks a pass stats only the transcripts written lately and
// lists only today's folders; a new file anywhere else waits for the next
// walk, which comes once fullWalkEvery has passed. The roots hold every
// rollout Codex ever wrote, and walking them every 5 s on an idle machine was
// most of what the reader cost.
func TestPassesBetweenWalksReadOnlyLiveFilesAndToday(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := context.Background()
	now := time.Now()
	old := now.Add(-3 * liveFor)
	put := func(mod time.Time, body string, rel ...string) string {
		t.Helper()
		p := filepath.Join(append([]string{h.dir}, rel...)...)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		return p
	}
	seen := func(p string) (fileState, bool) {
		h.in.mu.Lock()
		defer h.in.mu.Unlock()
		st, ok := h.in.seen[p]
		return st, ok
	}
	tick := func(at time.Time) {
		t.Helper()
		if err := h.in.tick(ctx, at, false); err != nil {
			t.Fatal(err)
		}
	}
	today := filepath.Join(now.Format("2006"), now.Format("01"), now.Format("02"))

	history := put(old, "{}\n", "2025", "01", "02", "rollout-history.jsonl")
	live := put(now.Add(-time.Hour), "{}\n", "2025", "01", "03", "rollout-live.jsonl")
	tick(now)
	if _, ok := seen(history); !ok {
		t.Fatal("the first pass did not walk the roots")
	}

	// Between walks: a new file in an old folder is not looked for; one in
	// today's folder is, and a live file's growth is read.
	late := put(old, "{}\n", "2025", "01", "04", "rollout-late.jsonl")
	fresh := put(now, "{}\n", filepath.Join(today, "rollout-fresh.jsonl"))
	put(now, "{}\n{}\n", "2025", "01", "03", "rollout-live.jsonl")
	tick(now.Add(5 * time.Second))
	if _, ok := seen(late); ok {
		t.Error("a pass between walks walked the old folders")
	}
	if _, ok := seen(fresh); !ok {
		t.Error("a pass between walks missed a new file in today's folder")
	}
	if st, _ := seen(live); st.size != int64(len("{}\n{}\n")) {
		t.Errorf("a live file's growth was not read: size %d", st.size)
	}
	// A pass between walks forgets nothing it did not list.
	if _, ok := seen(history); !ok {
		t.Error("a pass between walks dropped a file it did not look at")
	}

	tick(now.Add(fullWalkEvery))
	if _, ok := seen(late); !ok {
		t.Error("the walk after fullWalkEvery did not find the file in an old folder")
	}
}
