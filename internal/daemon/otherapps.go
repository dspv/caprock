package daemon

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/store"
)

// The sessions from other apps (GET /v1/other-apps, internal/otherapps).
// A scan runs when the card or Settings asks, one at a time, and on its own
// every otherAppsEvery to carry the other apps' names into Caprock; what a
// transcript's head said is kept for the process's life, since it never
// changes.
var (
	otherAppsMu      sync.Mutex
	otherAppsOrigins = otherapps.NewOriginCache()
	// agentProcs is the agents' live processes, read at most every few
	// seconds: the card's "still running" and Continue's check both use it,
	// so they never disagree.
	agentProcs = otherapps.NewProcsCache(3 * time.Second)
)

// agentProcsNow is the agents' live processes, nil when the table cannot be
// read.
func (d *Daemon) agentProcsNow(ctx context.Context) *otherapps.Procs {
	return agentProcs.Get(ctx)
}

const (
	// otherAppsFirst waits out the start, when the daemon has more to do.
	otherAppsFirst = 45 * time.Second
	otherAppsEvery = 15 * time.Minute
)

// otherAppsEnv is the scan's view of this computer, without Caprock's rows.
func (d *Daemon) otherAppsEnv() otherapps.Env {
	env := otherapps.Env{
		GOOS:         runtime.GOOS,
		AppData:      os.Getenv("APPDATA"),
		LocalAppData: os.Getenv("LOCALAPPDATA"),
		ConfigHome:   os.Getenv("XDG_CONFIG_HOME"),
		Now:          time.Now(),
		Off:          map[string]bool{},
		Origins:      otherAppsOrigins,
	}
	env.Home, _ = os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		env.Applications = "/Applications"
	}
	for _, id := range d.config().OtherAppsOff {
		env.Off[id] = true
	}
	return env
}

func (d *Daemon) sessionsFromOtherApps(ctx context.Context) (otherapps.Report, error) {
	rows, err := store.SessionsStartedElsewhere(ctx, d.store.DB())
	if err != nil {
		return otherapps.Report{}, err
	}
	env := d.otherAppsEnv()
	env.Procs = d.agentProcsNow(ctx)
	env.Root, env.Known = projectFolders(ctx, d.store.DB())
	env.Rows = make([]otherapps.Row, 0, len(rows))
	for _, r := range rows {
		env.Rows = append(env.Rows, otherapps.Row(r))
	}
	otherAppsMu.Lock()
	defer otherAppsMu.Unlock()
	return otherapps.Scan(env), nil
}

// projectFolders answers the projects offer's two questions: the folder a
// project at dir would have (its repository's root, as projects.Service.Add
// lists it), and whether Caprock has a project there already, listed or
// removed, as its folder or as a member repository. A removed one counts, so
// the offer never brings back what the person took off the list. If the
// projects cannot be read, every folder is taken as known: nothing is offered
// rather than something Caprock may have.
func projectFolders(ctx context.Context, db store.Querier) (func(string) string, func(string) bool) {
	root := func(dir string) string {
		if r := store.ResolveRepoRoot(dir); r != "" {
			return filepath.FromSlash(r)
		}
		return dir
	}
	ps, err := store.ListProjects(ctx, db, true)
	if err != nil {
		return root, func(string) bool { return true }
	}
	members, err := store.ProjectRepos(ctx, db)
	if err != nil {
		return root, func(string) bool { return true }
	}
	known := map[string]bool{}
	add := func(p string) {
		known[folderKey(p)] = true
		if real, err := filepath.EvalSymlinks(filepath.FromSlash(p)); err == nil {
			known[folderKey(real)] = true
		}
	}
	for _, p := range ps {
		add(p.Root)
	}
	for _, list := range members {
		for _, m := range list {
			add(m)
		}
	}
	return root, func(dir string) bool {
		if known[folderKey(dir)] {
			return true
		}
		real, err := filepath.EvalSymlinks(dir)
		return err == nil && known[folderKey(real)]
	}
}

// folderKey is a folder as store.NormalizeDir keeps it, case folded where the
// file system ignores case.
func folderKey(p string) string {
	k := store.NormalizeDir(p)
	if runtime.GOOS == "windows" {
		k = strings.ToLower(k)
	}
	return k
}

// codexHistory is one gone Codex thread's messages, read-only.
func (d *Daemon) codexHistory(_ context.Context, id string) ([]otherapps.HistoryItem, bool, error) {
	return otherapps.CodexHistory(d.otherAppsEnv(), id)
}

// otherAppsNamesLoop carries the names other apps gave their sessions into
// Caprock (store.CarryOtherAppNames): at start, then every otherAppsEvery.
func (d *Daemon) otherAppsNamesLoop(ctx context.Context) {
	wait := otherAppsFirst
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = otherAppsEvery
		rep, err := d.sessionsFromOtherApps(ctx)
		if err != nil {
			continue
		}
		names := make([]store.OtherAppName, 0, len(rep.Names))
		for _, n := range rep.Names {
			names = append(names, store.OtherAppName(n))
		}
		if n, err := store.CarryOtherAppNames(ctx, d.store.DB(), names, time.Now().UnixMilli()); err != nil {
			d.log.Warn("could not carry other apps' session names", "component", "otherapps", "err", err)
		} else if n > 0 {
			d.log.Info("carried other apps' session names", "component", "otherapps", "sessions", n)
		}
	}
}
