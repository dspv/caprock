package api

import (
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/pocket"
	"github.com/dspv/caprock/internal/secret"
)

func TestPocketRoutes(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	e.api.d.Pocket = &pocket.Service{Store: e.st, Secret: secret.File{Path: filepath.Join(dir, pocket.SecretItem.File)}, DataDir: dir,
		Client: &pocket.Client{Base: "http://127.0.0.1:1"}}
	code, out := brainDo(t, e, "GET", "/v1/pocket", nil)
	if code != 200 || out["connected"] != false || out["project"] != "Pocket" || out["host"] != "127.0.0.1:1" {
		t.Fatalf("status %d %v", code, out)
	}
	// Checked before anything is sent.
	if code, out := brainDo(t, e, "PUT", "/v1/pocket/key", map[string]string{"key": "omi_mcp_x"}); code != 400 {
		t.Fatalf("bad key: %d %v", code, out)
	}
	// Pocket unreachable: not kept.
	if code, _ := brainDo(t, e, "PUT", "/v1/pocket/key", map[string]string{"key": "pk_abcdefghijklmnop"}); code != 502 {
		t.Fatalf("unreachable: %d", code)
	}
	if code, _ := brainDo(t, e, "POST", "/v1/pocket/read", nil); code != 409 {
		t.Fatalf("read while off: %d", code)
	}
	if code, out := brainDo(t, e, "DELETE", "/v1/pocket?memories=1", nil); code != 200 || out["removed"] != float64(0) {
		t.Fatalf("disconnect %d %v", code, out)
	}
}

func TestPocketWithoutTheServiceAnswers503(t *testing.T) {
	e := newEnv(t)
	if code, _ := brainDo(t, e, "GET", "/v1/pocket", nil); code != 503 {
		t.Fatalf("no service: %d", code)
	}
}

func TestPocketIsMachineOnly(t *testing.T) {
	e := newPairEnv(t)
	code, _ := e.codeAs(t, `{"role":"controller"}`)
	dev := e.redeem(t, code)
	for _, req := range [][2]string{{"GET", "/v1/pocket"}, {"PUT", "/v1/pocket/key"}, {"POST", "/v1/pocket/read"}, {"DELETE", "/v1/pocket"}} {
		if w := e.asDevice(req[0], req[1], dev.Token); w.Code != 403 {
			t.Fatalf("%s %s: %d", req[0], req[1], w.Code)
		}
	}
}
