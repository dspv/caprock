package store

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
)

// TestMeasureReadCosts reports how many bytes of the database file each of
// the daemon's heaviest readers pulls in per call, on a synthetic database
// (TestSeedLargeDB), never a real one. It runs only when asked:
//
//	CAPROCK_MEASURE_DB=/scratch/caprock.db go test ./internal/store \
//	  -run TestMeasureReadCosts -count=1 -v
//
// Each call runs on a connection of its own with an empty page cache and
// mmap off, so every page it needs is read from the file and counted
// (SQLITE_DBSTATUS_CACHE_MISS): what the call costs the disk on a machine
// whose file cache does not hold the database, the owner's case
// (2026-12-12). The figure is pages × page size; a warm file cache serves
// the same pages from memory.
//
// The first run adds a 2nd Brain to the database (memories, topics, links
// and a read per session) when it has none, so the brain's readers have
// rows to read.
func TestMeasureReadCosts(t *testing.T) {
	path := os.Getenv("CAPROCK_MEASURE_DB")
	if path == "" {
		t.Skip("CAPROCK_MEASURE_DB not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	seedMeasureBrain(t, s)
	_ = s.Close()

	now := time.Now()
	day := 24 * time.Hour
	from := now.Add(-120 * day).UnixMilli()
	recent := now.Add(-14 * day).UnixMilli()
	idle := now.Add(-10 * time.Minute).UnixMilli()
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()

	var big string
	var upto int64
	withConn(t, path, func(c *sql.Conn) {
		if err := c.QueryRowContext(ctx, `SELECT s.session_id FROM sessions s ORDER BY (SELECT COUNT(*) FROM events e WHERE e.sid = s.sid) DESC LIMIT 1`).Scan(&big); err != nil {
			t.Fatal(err)
		}
		if err := c.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM brain_nodes`).Scan(&upto); err != nil {
			t.Fatal(err)
		}
	})

	cases := []struct {
		name string
		fn   func(q Querier) error
	}{
		{"BrainCandidatesBefore (older count)", func(q Querier) error {
			_, err := BrainCandidatesBefore(ctx, q, from, recent, idle, 10_000)
			return err
		}},
		{"BrainCandidates (pending)", func(q Querier) error {
			_, err := BrainCandidates(ctx, q, recent, idle, 200)
			return err
		}},
		{"CountBrainMemories", func(q Querier) error {
			_, err := CountBrainMemories(ctx, q, false)
			return err
		}},
		{"BrainMCPSessionsSince", func(q Querier) error {
			_, err := BrainMCPSessionsSince(ctx, q, now.Add(-7*day).UnixMilli())
			return err
		}},
		{"readSessionCalls (whole, largest session)", func(q Querier) error {
			_, err := readSessionCalls(ctx, q, big, 0, nil)
			return err
		}},
		{"SearchNotes (latest page)", func(q Querier) error {
			_, err := SearchNotes(ctx, q, "", 100, 0)
			return err
		}},
		{"SearchNotes (a search, no match)", func(q Querier) error {
			_, err := SearchNotes(ctx, q, "zq nothing like it", 50, 0)
			return err
		}},
		{"BrainReadSessions", func(q Querier) error {
			_, err := BrainReadSessions(ctx, q, from)
			return err
		}},
		{"ProjectActivityByDir", func(q Querier) error {
			_, err := ProjectActivityByDir(ctx, q, midnight)
			return err
		}},
		{"readSessionInfos", func(q Querier) error {
			_, _, err := readSessionInfos(ctx, q)
			return err
		}},
		{"BrainGraphCounts", func(q Querier) error {
			_, _, err := BrainGraphCounts(ctx, q)
			return err
		}},
		{"SessionUnpricedTurns (largest session)", func(q Querier) error {
			_, err := SessionUnpricedTurns(ctx, q, big)
			return err
		}},
		{"SubagentsSpend (largest session)", func(q Querier) error {
			_, _, err := SubagentsSpend(ctx, q, big)
			return err
		}},
		{"CountBrainUntagged", func(q Querier) error {
			_, err := CountBrainUntagged(ctx, q, 0)
			return err
		}},
		{"countBySession (all)", func(q Querier) error {
			_, err := countBySession(ctx, q, nil)
			return err
		}},
		{"SpendBySubscription (7 days)", func(q Querier) error {
			_, err := SpendBySubscription(ctx, q, now.Add(-7*day).UnixMilli())
			return err
		}},
		{"BrainNamesProgressOf", func(q Querier) error {
			_, err := BrainNamesProgressOf(ctx, q, upto)
			return err
		}},
		{"ReadBrainVersion", func(q Querier) error {
			_, err := ReadBrainVersion(ctx, q)
			return err
		}},
		{"SessionsMark", func(q Querier) error {
			_, _, err := SessionsMark(ctx, q)
			return err
		}},
		{"ReadEventsMark", func(q Querier) error {
			_, err := ReadEventsMark(ctx, q)
			return err
		}},
	}
	only := os.Getenv("CAPROCK_MEASURE_ONLY")
	for _, tc := range cases {
		if only != "" && !strings.Contains(tc.name, only) {
			continue
		}
		var bytes int64
		var took time.Duration
		withConn(t, path, func(c *sql.Conn) {
			before := cacheMisses(t, c)
			start := time.Now()
			if err := tc.fn(c); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			took = time.Since(start)
			bytes = (cacheMisses(t, c) - before) * pageSize(t, c)
		})
		t.Logf("%-44s %10s  %6d ms", tc.name, measureBytes(bytes), took.Milliseconds())
	}
}

// measureBytes is n as a short size, for the measurement's log.
func measureBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// withConn runs fn on one fresh read-only connection with the daemon's page
// cache size and mmap off.
func withConn(t *testing.T, path string, fn func(c *sql.Conn)) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=cache_size(-4096)&_pragma=mmap_size(0)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fn(c)
}

func cacheMisses(t *testing.T, c *sql.Conn) int64 {
	t.Helper()
	var n int
	if err := c.Raw(func(dc any) error {
		cur, _, err := dc.(sqlite.DBStatus).Status(sqlite.DBStatusCacheMiss, false)
		n = cur
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return int64(n)
}

func pageSize(t *testing.T, c *sql.Conn) int64 {
	t.Helper()
	var n int64
	if err := c.QueryRowContext(context.Background(), `PRAGMA page_size`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seedMeasureBrain gives a seeded database a 2nd Brain at the scale of a
// month of reads: a read of most sessions of the last 120 days, 6,000
// memories over 800 topics, each memory linked to a topic and a third of
// them to another memory. A database that has memories is left as it is.
func seedMeasureBrain(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_nodes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n > 0 {
		return
	}
	rng := rand.New(rand.NewPCG(5, 6))
	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(q string, args ...any) sql.Result {
		t.Helper()
		r, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return r
	}
	// Four sessions in five were read through their newest event.
	exec(`INSERT INTO brain_runs (session_id, from_event_id, through_event_id, status, nodes, started_at, finished_at)
		SELECT s.session_id, 0, (SELECT MAX(e.id) FROM events e WHERE e.sid = s.sid), 'ok', 2, s.last_event_at, s.last_event_at
		FROM sessions s WHERE s.sid % 5 != 0`)
	var topics []int64
	for i := range 800 {
		r := exec(`INSERT INTO brain_nodes (kind, title, norm, created_at, updated_at) VALUES ('topic', ?, ?, ?, ?)`,
			fmt.Sprintf("Topic %d", i), fmt.Sprintf("topic %d", i), now, now)
		id, _ := r.LastInsertId()
		topics = append(topics, id)
	}
	kinds := []string{"idea", "decision", "finding", "question"}
	var mems []int64
	for i := range 6000 {
		kw := ""
		if i%3 != 0 {
			kw = "alpha beta"
		}
		r := exec(`INSERT INTO brain_nodes (kind, title, norm, summary, session_id, project, created_at, updated_at, keywords)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, kinds[rng.IntN(len(kinds))], fmt.Sprintf("Memory %d about the store", i),
			fmt.Sprintf("memory %d about the store", i), strings.Repeat("A finding about how the daemon reads. ", 8),
			fmt.Sprintf("seed-%05d", 1+rng.IntN(5000)), seedRepoNames[rng.IntN(len(seedRepoNames))], now-int64(rng.IntN(90))*86_400_000, now, kw)
		id, _ := r.LastInsertId()
		mems = append(mems, id)
		exec(`INSERT INTO brain_edges (src, dst, kind, created_at) VALUES (?, ?, 'part_of', ?)`, id, topics[rng.IntN(len(topics))], now)
	}
	for i, id := range mems {
		if i%3 == 0 && i > 0 {
			exec(`INSERT OR IGNORE INTO brain_edges (src, dst, kind, created_at) VALUES (?, ?, 'relates', ?)`, id, mems[rng.IntN(i)], now)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
