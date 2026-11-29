package daemon

import (
	"context"

	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/obsidian"
)

// newBrainCopies is the writer of 2nd Brain's copies in the user's folders
// (ADR-117). The folders excluded from 2nd Brain are read at each write,
// so a change in Settings applies to the next one.
func (d *Daemon) newBrainCopies() *obsidian.Exporter {
	return &obsidian.Exporter{Store: d.store, Log: d.log, Exclude: func() []string {
		return brain.ExcludedProjects(d.config().Brain.Exclude)
	}}
}

// watchBrainForCopies pokes the copies whenever 2nd Brain says it changed:
// they are written ExportDebounce later, once for a burst. A handoff
// changes no memory.
func (d *Daemon) watchBrainForCopies(ctx context.Context, x *obsidian.Exporter, sub *bus.Subscriber) {
	defer sub.Unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Lagged():
			x.Poke()
		case f, ok := <-sub.C:
			if !ok {
				return
			}
			if f.Type != bus.FrameBrain {
				continue
			}
			if m, ok := f.Data.(map[string]any); ok && m["op"] == "handoff" {
				continue
			}
			x.Poke()
		}
	}
}
