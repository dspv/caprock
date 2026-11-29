package daemon

import (
	"testing"
	"time"

	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/serverorder"
)

// What the Computers row says of an order (ADR-114): caprock.dev's status,
// unless this computer knows the server joined or the key is gone.
func TestAnOrdersStatusOnScreen(t *testing.T) {
	key := &peers.KeptJoinKey{}
	for _, c := range []struct {
		name string
		o    serverorder.Order
		want string
	}{
		{"just registered", serverorder.Order{Key: key, Remote: serverorder.Remote{Status: serverorder.Unknown}}, serverorder.WaitingPayment},
		{"paid, booting", serverorder.Order{Key: key, Remote: serverorder.Remote{Status: serverorder.Booting}}, serverorder.Booting},
		{"joined", serverorder.Order{Machine: "m1", Remote: serverorder.Remote{Status: serverorder.Running, StopsAt: 5}}, "joined"},
		{"joined, then stopped", serverorder.Order{Machine: "m1", Remote: serverorder.Remote{Status: serverorder.Stopped}}, serverorder.Stopped},
		{"failed at the provider", serverorder.Order{Key: key, Remote: serverorder.Remote{Status: serverorder.Failed}}, serverorder.Failed},
		{"never paid, key ran out", serverorder.Order{Remote: serverorder.Remote{Status: serverorder.WaitingPayment}}, "expired"},
		{"paid, key gone", serverorder.Order{KeyLost: true, Remote: serverorder.Remote{Status: serverorder.Running}}, "key_lost"},
	} {
		if got := orderView(c.o).Status; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if v := orderView(serverorder.Order{Machine: "m1", Remote: serverorder.Remote{Status: serverorder.Running, StopsAt: 5}}); v.StopsAt != 5 || v.Machine != "m1" {
		t.Errorf("a joined order loses its stop date: %+v", v)
	}
	// How often it is paid: the subscription's word, else the choice here, else monthly.
	for _, c := range []struct {
		o    serverorder.Order
		want string
	}{
		{serverorder.Order{Key: key}, serverorder.Monthly},
		{serverorder.Order{Key: key, Period: serverorder.Yearly}, serverorder.Yearly},
		{serverorder.Order{Key: key, Period: serverorder.Monthly, Remote: serverorder.Remote{Period: serverorder.Yearly}}, serverorder.Yearly},
	} {
		if got := orderView(c.o).Period; got != c.want {
			t.Errorf("%+v: period %q, want %q", c.o, got, c.want)
		}
	}
}

// caprock.dev is asked often while a server is being prepared, rarely once it
// joined, and never about an order that is over.
func TestWhenAnOrderIsReadAgain(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	key := &peers.KeptJoinKey{}
	if !stale(serverorder.Order{Key: key, ReadAt: ago(6 * time.Second), Remote: serverorder.Remote{Status: serverorder.Booting}}, now) {
		t.Error("a booting order is not read every few seconds")
	}
	if stale(serverorder.Order{Machine: "m", ReadAt: ago(time.Minute), Remote: serverorder.Remote{Status: serverorder.Running}}, now) {
		t.Error("a joined order is read every few seconds")
	}
	if !stale(serverorder.Order{Machine: "m", ReadAt: ago(11 * time.Minute), Remote: serverorder.Remote{Status: serverorder.Running}}, now) {
		t.Error("a joined order is never read again for its stop date")
	}
	if stale(serverorder.Order{ReadAt: ago(time.Hour), Remote: serverorder.Remote{Status: serverorder.Stopped}}, now) {
		t.Error("a stopped order is read again")
	}
	if stale(serverorder.Order{ReadAt: ago(time.Hour), Remote: serverorder.Remote{Status: serverorder.WaitingPayment}}, now) {
		t.Error("an unpaid order whose key is gone is read again")
	}
}
