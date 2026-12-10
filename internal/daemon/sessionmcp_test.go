package daemon

import (
	"context"
	"testing"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
)

// A session's MCP list runs on the sign-in the session runs on.
func TestSessionConfigDir(t *testing.T) {
	d := subsDaemon(t)
	a := &subsAdapter{d: d}
	work, err := a.Add(context.Background(), "claude", "Work")
	if err != nil {
		t.Fatal(err)
	}
	for sub, want := range map[string]string{
		"":              "",
		subs.DefaultID:  "",
		subs.DeepSeekID: "",
		work.ID:         subs.Dir(d.opt.DataDir, work.ID),
	} {
		if got, err := d.sessionConfigDir(store.Session{Subscription: sub}); err != nil || got != want {
			t.Errorf("subscription %q: %q %v, want %q", sub, got, err, want)
		}
	}
	if _, err := d.sessionConfigDir(store.Session{Subscription: "removed"}); err == nil {
		t.Error("a removed subscription has no directory")
	}
}
