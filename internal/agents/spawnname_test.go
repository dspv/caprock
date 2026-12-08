package agents

import (
	"context"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// TestSpawnNamesTheSession: a name in the spawn is on the session's row from
// the start, written with it, not by a rename after it.
func TestSpawnNamesTheSession(t *testing.T) {
	for _, name := range []string{"", "Fix checkout"} {
		m, st, _ := newMgr(t)
		ag, err := m.Spawn(context.Background(), SpawnRequest{Cwd: t.TempDir(), Name: name})
		if err != nil {
			t.Fatal(err)
		}
		sess, err := store.GetSession(context.Background(), st.DB(), ag.SessionID)
		if err != nil || sess.Name != name {
			t.Errorf("name %q: session name = %q (%v)", name, sess.Name, err)
		}
		m.Shutdown()
	}
}
