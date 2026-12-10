package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/agentcat"
)

// TestCodexSignedIn reads auth.json or an exported credential without
// running anything, and asks `codex login status` only with neither.
func TestCodexSignedIn(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	env := agentcat.Env{Home: home, Vars: []string{"HOME=" + home}}
	asked := 0
	status := func(err error) func(context.Context, string, []string) error {
		return func(context.Context, string, []string) error { asked++; return err }
	}

	if codexSignedIn(ctx, env, "", status(nil)) || asked != 0 {
		t.Fatalf("no codex binary, nothing on disk: signed in, or asked %d", asked)
	}
	if !codexSignedIn(ctx, env, "/bin/codex", status(nil)) || asked != 1 {
		t.Fatalf("login status said yes (keyring): asked %d", asked)
	}
	if codexSignedIn(ctx, env, "/bin/codex", status(errors.New("exit status 1"))) {
		t.Fatal("login status said no")
	}

	asked = 0
	withKey := agentcat.Env{Home: home, Vars: []string{"HOME=" + home, "CODEX_API_KEY=placeholder"}}
	if !codexSignedIn(ctx, withKey, "/bin/codex", status(errors.New("no"))) || asked != 0 {
		t.Fatalf("exported key: asked %d", asked)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "auth.json"), []byte(`{"tokens":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !codexSignedIn(ctx, env, "/bin/codex", status(errors.New("no"))) || asked != 0 {
		t.Fatalf("auth.json: asked %d", asked)
	}
}
