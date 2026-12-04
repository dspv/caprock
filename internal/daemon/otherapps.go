package daemon

import (
	"context"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/otherapps"
	"github.com/dspv/caprock/internal/store"
)

// The sessions from other apps (GET /v1/other-apps, internal/otherapps).
// A scan runs when the card or Settings asks, one at a time; what a
// transcript's head said is kept for the process's life, since it never
// changes.
var (
	otherAppsMu      sync.Mutex
	otherAppsOrigins = otherapps.NewOriginCache()
)

func (d *Daemon) sessionsFromOtherApps(ctx context.Context) (otherapps.Report, error) {
	rows, err := store.SessionsStartedElsewhere(ctx, d.store.DB())
	if err != nil {
		return otherapps.Report{}, err
	}
	env := otherapps.Env{
		GOOS:         runtime.GOOS,
		AppData:      os.Getenv("APPDATA"),
		LocalAppData: os.Getenv("LOCALAPPDATA"),
		ConfigHome:   os.Getenv("XDG_CONFIG_HOME"),
		Now:          time.Now(),
		Off:          map[string]bool{},
		Origins:      otherAppsOrigins,
		Rows:         make([]otherapps.Row, 0, len(rows)),
	}
	env.Home, _ = os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		env.Applications = "/Applications"
	}
	for _, id := range d.config().OtherAppsOff {
		env.Off[id] = true
	}
	for _, r := range rows {
		env.Rows = append(env.Rows, otherapps.Row(r))
	}
	otherAppsMu.Lock()
	defer otherAppsMu.Unlock()
	return otherapps.Scan(env), nil
}
