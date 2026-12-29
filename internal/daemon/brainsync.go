package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/brainsync"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/store"
)

// One 2nd Brain across the user's own linked computers (ADR-118). This
// computer is a home to the computers it links (brainsync.Home, run here)
// and a reader of the one computer it takes as its home among those that
// link it (brainsync.Reader, answering POST /v1/brain/sync). Everything
// moves through the existing end-to-end encrypted link; nothing new goes
// anywhere else (rule 4).

// brainShare is api.BrainSync.
type brainShare struct {
	d      *Daemon
	home   *brainsync.Home
	reader *brainsync.Reader
}

func (d *Daemon) newBrainShare() *brainShare {
	changed := func() {
		d.bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "sync"}})
	}
	b := &brainShare{d: d}
	b.home = &brainsync.Home{
		Store: d.store, Link: d.machines, On: d.brainShareOn, Shares: b.shares, Scope: d.brainSyncScope, Name: machineName,
		Changed: changed, Now: time.Now, Log: d.log,
	}
	b.reader = &brainsync.Reader{
		Store: d.store, On: d.brainShareOn, Home: b.homeDevice, Links: b.links, Scope: d.brainSyncScope, Name: machineName,
		Changed: changed, Now: time.Now,
	}
	return b
}

// links reports whether this computer reaches machine with full control, so
// its rounds as a home go there.
func (b *brainShare) links(machine string) bool {
	if b.d.machines == nil {
		return false
	}
	m, err := b.d.machines.Get(machine)
	return err == nil && brainsync.Eligible(m) && b.shares(context.Background(), m)
}

// shares reports whether 2nd Brain goes to linked computer m: the user chose
// it here, or this computer's home shares with it as well. A link from
// before the choice waits for it too: that the two exchanged was never the
// user's word for it.
func (b *brainShare) shares(ctx context.Context, m peers.Status) bool {
	switch m.BrainShare {
	case peers.BrainShareOn:
		return true
	case peers.BrainShareOff:
		return false
	}
	home, _ := b.homeDevice()
	yes, err := store.BrainVouchedFor(ctx, b.d.store.DB(), m.ID, home)
	return err == nil && yes
}

func (d *Daemon) brainShareOn() bool { return d.config().BrainShareOn() }

// brainSyncScope is what never leaves this computer: the folders excluded
// from 2nd Brain and those labelled Personal.
func (d *Daemon) brainSyncScope() store.BrainSyncScope {
	sc := store.BrainSyncScope{ExcludeProjects: brain.ExcludedProjects(d.config().Brain.Exclude)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if labels, err := store.ListFolderLabels(ctx, d.store.DB()); err == nil {
		for _, l := range labels {
			if l.Label == store.FolderLabelPersonal {
				sc.PersonalDirs = append(sc.PersonalDirs, filepath.Clean(l.Dir))
			}
		}
	}
	return sc
}

// homes are the computers allowed to reach this one with full control, the
// first allowed first: any of them may be this computer's home.
func (b *brainShare) homes() []pairing.Device {
	ds, _ := config.ReadDevices(b.d.opt.DataDir)
	out := []pairing.Device{}
	for _, dv := range ds {
		if dv.Kind == pairing.KindMachine && !dv.Pending && dv.Role == pairing.RoleController {
			out = append(out, dv)
		}
	}
	slices.SortStableFunc(out, func(a, c pairing.Device) int {
		switch {
		case a.PairedAt < c.PairedAt:
			return -1
		case a.PairedAt > c.PairedAt:
			return 1
		}
		return 0
	})
	return out
}

// homeDevice is the computer this one takes as its home: the one picked in
// Settings while it is still allowed here, else the first allowed.
func (b *brainShare) homeDevice() (string, string) {
	id, name, _ := b.pickHome()
	return id, name
}

func (b *brainShare) pickHome() (string, string, bool) {
	hs := b.homes()
	if len(hs) == 0 {
		return "", "", false
	}
	if want := b.d.config().BrainHome; want != "" {
		for _, h := range hs {
			if h.ID == want {
				return h.ID, h.Name, true
			}
		}
	}
	return hs[0].ID, hs[0].Name, false
}

// Serve is POST /v1/brain/sync, from a computer allowed here.
func (b *brainShare) Serve(ctx context.Context, caller brainsync.Caller, req brainsync.Request) (brainsync.Response, error) {
	return b.reader.Serve(ctx, caller, req)
}

// Status is GET /v1/brain/sync.
func (b *brainShare) Status(ctx context.Context) (brainsync.Status, error) {
	db := b.d.store.DB()
	self, err := store.BrainSyncID(ctx, db)
	if err != nil {
		return brainsync.Status{}, err
	}
	st := brainsync.Status{On: b.d.brainShareOn(), Self: brainsync.Peer{ID: self, Name: machineName()}, Homes: []brainsync.HomeChoice{}}
	for _, h := range b.homes() {
		st.Homes = append(st.Homes, brainsync.HomeChoice{Device: h.ID, Name: h.Name})
	}
	if id, name, picked := b.pickHome(); id != "" {
		if st.Home, err = brainsync.HomeOf(ctx, db, id, name, picked, time.Now()); err != nil {
			return st, err
		}
	}
	st.Readers = []brainsync.MachineState{}
	if b.d.machines != nil {
		st.Readers = b.home.States()
	}
	// Before this daemon's first round, what the last ones left.
	known := map[string]bool{}
	for _, r := range st.Readers {
		known[r.Machine] = true
	}
	if b.d.machines != nil {
		peersList, _ := store.ListBrainSyncPeers(ctx, db)
		for _, m := range b.d.machines.List() {
			if m.Kind != "machine" {
				continue
			}
			if !b.shares(ctx, m) {
				st.Readers = slices.DeleteFunc(st.Readers, func(r brainsync.MachineState) bool { return r.Machine == m.ID })
				state := "not_shared"
				if shared, err := store.BrainSharedWith(ctx, db, m.ID); m.BrainShare == "" && err == nil && shared {
					state = "paused"
				}
				st.Readers = append(st.Readers, brainsync.MachineState{Machine: m.ID, Name: m.Name, State: state})
				continue
			}
			if known[m.ID] {
				continue
			}
			for _, p := range peersList {
				if p.Machine == m.ID && p.ReceivedAt > 0 {
					st.Readers = append(st.Readers, brainsync.MachineState{Machine: m.ID, Name: m.Name, Peer: p.Peer, State: "sharing", LastOK: p.ReceivedAt})
					break
				}
			}
		}
	}
	for i := range st.Readers {
		st.Readers[i].HasCopy, _ = store.BrainSharedWith(ctx, db, st.Readers[i].Machine)
	}
	// A first-allowed computer that never sent a round is no home to speak of
	// while this one is itself a home that shares: an entry left by an old
	// pairing said "not reached yet" over a brain that was level.
	if st.Home != nil && !st.Home.Picked && st.Home.LastHeard == 0 &&
		slices.ContainsFunc(st.Readers, func(r brainsync.MachineState) bool { return r.LastOK > 0 }) {
		st.Home = nil
	}
	return st, nil
}

// errNoSuchHome is a pick of a computer that does not reach this one.
var errNoSuchHome = errors.New("that computer does not reach this one with full control")

// SetHome is PUT /v1/brain/sync/home: "" is the first allowed.
func (b *brainShare) SetHome(device string) error {
	if device != "" && !slices.ContainsFunc(b.homes(), func(h pairing.Device) bool { return h.ID == device }) {
		return errNoSuchHome
	}
	b.d.cfgMu.Lock()
	b.d.opt.Config.BrainHome = device
	cfg := b.d.opt.Config
	b.d.cfgMu.Unlock()
	return config.Save(b.d.opt.DataDir, cfg)
}

// SyncNow runs a round with every computer this one links, bounded.
func (b *brainShare) SyncNow(ctx context.Context) (brainsync.Status, error) {
	round, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	b.home.RoundAll(round) // cut short, what moved stays and the timer goes on
	return b.Status(ctx)
}
