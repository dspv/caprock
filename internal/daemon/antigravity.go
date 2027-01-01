package daemon

import (
	"context"
	"time"

	"github.com/dspv/caprock/internal/antigravity"
	"github.com/dspv/caprock/internal/otherapps"
)

// startAntigravity reads Google Antigravity's sessions, those Orca runs
// included unless Orca's folder is switched off (Settings → Sessions from
// other apps). Started whether or not there are any: the folders are looked
// at again, so an Antigravity installed later needs no restart.
func (d *Daemon) startAntigravity(ctx context.Context) {
	dir := d.opt.AntigravityDir
	if dir == "" {
		dir = antigravity.Dir()
	}
	if d.opt.DisableIngest || dir == "" || dir == "off" {
		return
	}
	homes := func() []string { return antigravity.Homes(dir, otherapps.OrcaDirs(d.otherAppsEnv())) }
	d.agyIn = antigravity.NewIngester(homes, d.rec, d.log, 5*time.Second)
	d.agyIn.OrcaFolders = func() map[string]string { return otherapps.OrcaChatFolders(d.otherAppsEnv()) }
	d.afterMoveRead(ctx, func(done func()) {
		defer done()
		d.agyIn.FirstRead = done
		if err := d.agyIn.Run(ctx); err != nil && ctx.Err() == nil {
			d.log.Error("antigravity ingest stopped", "component", "antigravity", "err", err)
		}
	})
}

// antigravityStats reports the Antigravity reader, nil while it found nothing.
func (d *Daemon) antigravityStats() *antigravity.Stats {
	if d.agyIn == nil {
		return nil
	}
	st := d.agyIn.Stats()
	if st.Sessions == 0 {
		return nil
	}
	return &st
}
