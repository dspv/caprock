package remote

import (
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func testKeys(t *testing.T) *Keys {
	t.Helper()
	_, sign, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	static, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &Keys{Sign: sign, Static: static}
}

// A relay that is down is retried after 1, 2, 4 and 8 s, then every 10 s:
// never the minute the old cap reached, which kept a machine off the relay
// for most of a minute after its network had come back (2026-12-11).
func TestTheReconnectScheduleStaysShort(t *testing.T) {
	// A port nothing listens on: every dial fails at once.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	h := NewHost(Options{Relay: "ws://" + addr, Keys: testKeys(t), Local: "http://127.0.0.1:1"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var waits []time.Duration
	h.wait = func(_ context.Context, d time.Duration) {
		waits = append(waits, d)
		if len(waits) == 8 {
			cancel()
		}
	}
	h.Run(ctx)

	s := time.Second
	want := []time.Duration{s, 2 * s, 4 * s, 8 * s, 10 * s, 10 * s, 10 * s, 10 * s}
	if len(waits) != len(want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}
	if st := h.State(); st.Status != "off" {
		t.Fatalf("status after Run = %q, want off", st.Status)
	}
}

func TestNextBackoffDoublesToTheCap(t *testing.T) {
	d := backoffMin
	for range 10 {
		d = nextBackoff(d)
	}
	if d != backoffMax {
		t.Fatalf("after ten doublings the wait is %v, want the cap %v", d, backoffMax)
	}
}

// A relay that takes the connection and then says nothing is given up on
// after the dial timeout, not waited on: that is what a dial into a network
// that has only half come back looks like.
func TestADialToARelayThatHangsIsGivenUp(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release // never answers the upgrade
	}))
	defer srv.Close()
	defer once.Do(func() { close(release) })

	h := NewHost(Options{Relay: "ws" + srv.URL[len("http"):], Keys: testKeys(t), Local: "http://127.0.0.1:1"})
	h.dialTimeout = 50 * time.Millisecond
	err := h.session(context.Background())
	once.Do(func() { close(release) })
	if err == nil {
		t.Fatal("a relay that never answered was taken as reached")
	}
	if st := h.State(); st.Status != "connecting" {
		t.Fatalf("status = %q, want connecting until Run says offline", st.Status)
	}
}
