package api

import (
	"context"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/gitremote"
)

// repoTTL is how long a directory's repository answer is reused. The session
// page polls every 5 s and the Projects panel every 30 s, and each answer is a
// few `git` processes; a remote or a branch changes far less often than that.
const repoTTL = time.Minute

// repoMaxAge is how long an answer is kept while nothing it was read from has
// changed (gitremote.Stamp): past repoTTL the stamp is looked at, a few file
// stats, and git runs only when it moved. Bounded because the user's own git
// settings (url.insteadOf) can change the answer too and are not in the stamp.
const repoMaxAge = 15 * time.Minute

// repoCache answers gitremote.Lookup per directory, at most once per repoTTL,
// and once per repoMaxAge while the repository's own files say nothing changed.
type repoCache struct {
	mu sync.Mutex
	m  map[string]repoEntry
	// lookup is gitremote.Lookup; replaceable in tests.
	lookup func(ctx context.Context, dir string) (gitremote.Repo, bool)
	stamp  func(root string) string
	now    func() time.Time
}

type repoEntry struct {
	at    time.Time // last known to be true
	read  time.Time // last asked of git
	stamp string
	repo  gitremote.Repo
	ok    bool
}

func newRepoCache() *repoCache {
	return &repoCache{m: map[string]repoEntry{}, lookup: gitremote.Lookup, stamp: gitremote.Stamp, now: time.Now}
}

// get returns the directory's repository, or ok=false when it is not in one.
// The lock is not held across git: two first requests for one directory may
// both run it, which is cheaper than serialising every directory behind one.
func (c *repoCache) get(ctx context.Context, dir string) (gitremote.Repo, bool) {
	if dir == "" {
		return gitremote.Repo{}, false
	}
	c.mu.Lock()
	e, hit := c.m[dir]
	c.mu.Unlock()
	if hit && c.now().Sub(e.at) < repoTTL {
		return e.repo, e.ok
	}
	now := c.now()
	if hit && e.ok && e.stamp != "" && now.Sub(e.read) < repoMaxAge && c.stamp(e.repo.Root) == e.stamp {
		e.at = now
		c.mu.Lock()
		c.m[dir] = e
		c.mu.Unlock()
		return e.repo, true
	}
	r, ok := c.lookup(ctx, dir)
	n := repoEntry{at: now, read: now, repo: r, ok: ok}
	if ok {
		n.stamp = c.stamp(r.Root)
	}
	c.mu.Lock()
	if len(c.m) > 500 { // bounded: directories come from the user's own sessions
		c.m = map[string]repoEntry{}
	}
	c.m[dir] = n
	c.mu.Unlock()
	return r, ok
}
