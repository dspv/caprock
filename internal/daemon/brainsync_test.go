package daemon

import (
	"context"
	"testing"

	"github.com/dspv/caprock/internal/brainsync"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/pairing"
)

// This computer's home is the first computer allowed to reach it with full
// control, or the one picked while it still is; a phone, a computer still
// waiting, or one no longer here never is (ADR-118).
func TestBrainHomeIsTheFirstAllowedComputerOrThePick(t *testing.T) {
	dir := t.TempDir()
	d := &Daemon{log: quietLog(), store: memStore(t), bus: bus.New(), opt: Options{DataDir: dir}}
	if err := config.WriteDevices(dir, []pairing.Device{
		{ID: "phone", Name: "iPhone", Role: pairing.RoleController, PairedAt: 1},
		{ID: "waiting", Name: "Stranger", Kind: pairing.KindMachine, Pending: true, PairedAt: 2},
		{ID: "mini", Name: "Mac mini", Kind: pairing.KindMachine, Role: pairing.RoleController, PairedAt: 5},
		{ID: "book", Name: "MacBook", Kind: pairing.KindMachine, Role: pairing.RoleController, PairedAt: 3},
	}); err != nil {
		t.Fatal(err)
	}
	b := d.newBrainShare()
	if id, name := b.homeDevice(); id != "book" || name != "MacBook" {
		t.Fatalf("default home %q %q, want the first allowed", id, name)
	}
	if err := b.SetHome("phone"); err == nil {
		t.Fatal("a phone was taken as a home")
	}
	if err := b.SetHome("mini"); err != nil {
		t.Fatal(err)
	}
	if id, _ := b.homeDevice(); id != "mini" {
		t.Fatalf("picked home %q", id)
	}
	st, err := b.Status(context.Background())
	if err != nil || st.Home == nil || st.Home.Device != "mini" || !st.Home.Picked || len(st.Homes) != 2 || !st.On {
		t.Fatalf("status: %+v %v", st, err)
	}
	// Turned off here: the home's round gets nothing.
	off := false
	d.opt.Config.BrainShare = &off
	res, err := b.Serve(context.Background(), brainsync.Caller{Device: "mini"}, brainsync.Request{From: brainsync.Peer{ID: "x"}})
	if err != nil || res.On || res.Batch != nil {
		t.Fatalf("off: %+v %v", res, err)
	}
}
