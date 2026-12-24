package daemon

import (
	"context"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/liveshare"
	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
)

// newLiveShare makes the live links' manager (ADR-131). Links wait at the
// relay and open the page the owner's phones use, whether or not access from
// anywhere is on: a link is its own switch, one session at a time.
func (d *Daemon) newLiveShare() *liveshare.Manager {
	return liveshare.New(liveshare.Options{
		Dir: d.opt.DataDir, Log: d.log, Team: d.team,
		Record: func(e liveshare.Entry) error {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return store.AddLiveShareEntry(ctx, d.store.DB(), store.LiveShareEntry{
				Ts: e.At.UnixMilli(), ShareID: e.Share, SessionID: e.Session, Actor: e.Name, Member: e.Member,
				Action: e.Action, Target: e.Target, Text: api.LiveLogText(e.Text),
			})
		},
		Relay: func() (string, string) {
			d.mu.Lock()
			defer d.mu.Unlock()
			set := d.remoteSet
			if set == nil {
				loaded, err := remote.Load(d.opt.DataDir)
				if err != nil {
					return remote.DefaultRelay, remote.DefaultApp
				}
				d.remoteSet, set = loaded, loaded
			}
			return set.RelayURL(), set.AppURL()
		},
		Changed: func() {
			d.bus.Publish(bus.Frame{Type: bus.FrameLiveShares, Data: struct{}{}, LocalOnly: true})
		},
	})
}

// startLiveShare brings back the links left running and tells the manager
// when a session moves.
func (d *Daemon) startLiveShare(ctx context.Context) {
	d.liveShare.Start(ctx, d.api)
	sub := d.bus.Subscribe(1024)
	d.goBg(func() {
		defer sub.Unsubscribe()
		for {
			select {
			case <-ctx.Done():
				return
			case f, ok := <-sub.C:
				if !ok {
					return
				}
				if id := frameSession(f); id != "" {
					d.liveShare.Touch(id)
				}
			}
		}
	})
}

// frameSession is the session a frame says has moved, "" for any other frame.
func frameSession(f bus.Frame) string {
	switch f.Type {
	case bus.FrameEvent, bus.FrameEventUpdate, bus.FrameSession, bus.FrameStatus, bus.FramePermission:
	default:
		return ""
	}
	switch v := f.Data.(type) {
	case event.Event:
		return v.SessionID
	case rollup.SessionFrame:
		return v.Session.SessionID
	case map[string]any:
		id, _ := v["session_id"].(string)
		return id
	}
	return ""
}
