package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/procstat"
	"github.com/dspv/caprock/internal/serverorder"
)

// This computer's load over the last week, for the ready server's advice
// (serveradvice.go, serverorder.Advise): once a minute, how many agents run,
// how much memory they hold together, and whether memory ran short. Kept in
// ten-minute buckets (serverorder.BucketSpan), a week of them, in
// <data dir>/load-history.json (0600), written as each bucket closes — at
// most every ten minutes, about 60 KB — so a restart loses at most the open
// bucket. Nothing in it leaves this computer.
//
// The reading is the resource meter's last sample when it is fresh (a
// dashboard is open), otherwise one of its own: one SystemMemory, the
// process table and each agent tree's own memory, the same figures the
// memory popover adds up.

// LoadFile is the history's file in the data directory.
const LoadFile = "load-history.json"

// loadEvery is how often a minute is read.
var loadEvery = time.Minute

// loadMinute is one minute's reading.
type loadMinute struct {
	agents     int
	agentBytes uint64
	total      uint64
	short      bool
}

type loadLog struct {
	path string
	mu   sync.Mutex
	// buckets are the closed buckets, oldest first; cur the open one.
	buckets []serverorder.LoadBucket
	cur     serverorder.LoadBucket
	// lastSwap is the swap in use a minute ago, for swap growing.
	lastSwap uint64
	haveSwap bool
}

func openLoadLog(dir string) *loadLog {
	l := &loadLog{}
	if dir == "" {
		return l
	}
	l.path = filepath.Join(dir, LoadFile)
	if raw, err := os.ReadFile(l.path); err == nil {
		var f struct {
			Buckets []serverorder.LoadBucket `json:"buckets"`
		}
		if json.Unmarshal(raw, &f) == nil {
			l.buckets = f.Buckets
		}
	}
	return l
}

// add records one minute at now; it answers whether a bucket closed.
func (l *loadLog) add(now time.Time, m loadMinute) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	start := now.Truncate(serverorder.BucketSpan).UnixMilli()
	closed := false
	if l.cur.Minutes > 0 && l.cur.At != start {
		l.buckets = append(l.buckets, l.cur)
		closed = true
	}
	if l.cur.At != start {
		l.cur = serverorder.LoadBucket{At: start}
	}
	b := &l.cur
	if b.Minutes < int(serverorder.BucketSpan/time.Minute) {
		b.Minutes++
	}
	b.Agents = max(b.Agents, m.agents)
	b.AgentBytes = max(b.AgentBytes, m.agentBytes)
	b.Total = max(b.Total, m.total)
	if m.short {
		b.Short = min(b.Short+1, b.Minutes)
	}
	if closed {
		cut := now.Add(-7 * 24 * time.Hour).UnixMilli()
		i := 0
		for i < len(l.buckets) && l.buckets[i].At < cut {
			i++
		}
		l.buckets = append([]serverorder.LoadBucket(nil), l.buckets[i:]...)
		if len(l.buckets) > serverorder.BucketsKept {
			l.buckets = l.buckets[len(l.buckets)-serverorder.BucketsKept:]
		}
	}
	return closed
}

// all is the closed buckets and the open one; none before the loop started.
func (l *loadLog) all() []serverorder.LoadBucket {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out := append([]serverorder.LoadBucket(nil), l.buckets...)
	if l.cur.Minutes > 0 {
		out = append(out, l.cur)
	}
	return out
}

// save writes the closed buckets.
func (l *loadLog) save() error {
	if l.path == "" {
		return nil
	}
	l.mu.Lock()
	raw, err := json.Marshal(struct {
		Buckets []serverorder.LoadBucket `json:"buckets"`
	}{l.buckets})
	l.mu.Unlock()
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(l.path, raw, 0o600)
}

// swapGrew records the swap in use and says whether it grew by
// swapGrowBytes since the reading before.
func (l *loadLog) swapGrew(used uint64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	grew := l.haveSwap && used > l.lastSwap && used-l.lastSwap >= swapGrowBytes
	l.lastSwap, l.haveSwap = used, true
	return grew
}

// loadLoop reads a minute every loadEvery until ctx ends.
func (d *Daemon) loadLoop(ctx context.Context) {
	t := time.NewTicker(loadEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m, ok := d.readLoadMinute(ctx)
			if !ok {
				continue
			}
			if d.load.add(time.Now(), m) {
				if err := d.load.save(); err != nil {
					d.log.Warn("the load history could not be written", "component", "resources", "err", err)
				}
			}
		}
	}
}

// readLoadMinute is this minute's load.
func (d *Daemon) readLoadMinute(ctx context.Context) (loadMinute, bool) {
	sm, err := procstat.SystemMemory()
	if err != nil || sm.Total == 0 {
		return loadMinute{}, false
	}
	pressure := sm.Pressure
	if v := os.Getenv(memTestPressureEnv); v != "" {
		pressure = v
	}
	grew := sm.HasSwap && d.load.swapGrew(sm.SwapUsed)
	m := loadMinute{total: sm.Total, short: serverorder.ShortMinute(pressure == procstat.PressureCritical, grew, sm.Used, sm.Total)}

	d.res.mu.Lock()
	last := d.res.last
	d.res.mu.Unlock()
	if last != nil && last.Memory != nil && time.Since(time.UnixMilli(last.At)) < 2*resourceEvery {
		m.agents, m.agentBytes = last.Memory.AgentCount, last.Memory.Agents
		return m, true
	}
	m.agents, m.agentBytes = d.agentLoad(ctx)
	return m, true
}

// agentLoad is how many agents run and the memory their process trees hold
// together, each tree once and no shell, as machineMemory counts them.
func (d *Daemon) agentLoad(ctx context.Context) (int, uint64) {
	tab, err := procstat.Read(ctx)
	if err != nil {
		return 0, 0
	}
	seen := map[int32]bool{}
	n := 0
	var sum uint64
	for id, pid := range d.sessionPIDs(ctx) {
		if seen[pid] || (d.mgr != nil && d.mgr.IsShell(id)) {
			continue
		}
		seen[pid] = true
		tree := tab.Tree(pid)
		if len(tree) == 0 {
			continue
		}
		n++
		for _, p := range tree {
			if b, err := procstat.ProcMemory(p); err == nil {
				sum += b
			}
		}
	}
	return n, sum
}
