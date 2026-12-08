package daemon

import (
	"context"
	"time"
)

// jarvisTick is how often the daemon syncs Jarvis's conversation with the
// digest (ADR-128): a new needs-you item, a resolved one or a finished turn
// shows within this, whether or not a screen is open. One digest read, the
// one the Jarvis screen made every 3 s while open; the slow parts of it are
// kept 30 s (jarvisSlowTTL).
const jarvisTick = 5 * time.Second

func (d *Daemon) jarvisLoop(ctx context.Context) {
	if d.api == nil {
		return
	}
	t := time.NewTicker(jarvisTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := d.api.JarvisSync(ctx, false); err != nil && ctx.Err() == nil {
				d.log.Debug("jarvis: sync failed", "component", "jarvis", "err", err)
			}
		}
	}
}
