package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/config"
)

// The user's own API (ADR-138): the key goes to the secret store and never
// to config.json or an answer, belongs to the host it was given for, and a
// check asks that host.
func TestBrainOwnAPIKeyStaysWithItsHost(t *testing.T) {
	t.Setenv("CAPROCK_SECRET_STORE", "file")
	d := &Daemon{log: quietLog(), store: memStore(t), bus: bus.New(), opt: Options{DataDir: t.TempDir()}}
	ctx := context.Background()
	eng := &brain.Engine{Store: d.store, Bus: d.bus, Log: d.log, Config: func() config.BrainConfig { return d.config().Brain },
		Readers:   map[string]brain.Runner{brain.ReaderAPI: brain.APIRunner{Endpoint: d.brainAPI}},
		Installed: func(a string) bool { return a == brain.ReaderAPI }}
	b := &brainAdapter{d: d, eng: eng}
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}]}`)
	}))
	defer srv.Close()
	str := func(s string) *string { return &s }
	put := func(set api.BrainSettings) {
		t.Helper()
		if err := b.Configure(ctx, set); err != nil {
			t.Fatal(err)
		}
	}
	stored := func() string {
		t.Helper()
		_, key, err := d.brainAPI(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}

	if err := b.CheckAPI(ctx); err == nil {
		t.Error("nothing set up, and the check passed")
	}
	put(api.BrainSettings{Reader: str(brain.ReaderAPI), API: &api.BrainAPISettings{URL: str(srv.URL + "/v1"), Key: str("sk-made-up-1")},
		Models: &map[string]string{brain.ReaderAPI: "tiny"}})
	if err := b.CheckAPI(ctx); err != nil || auth != "Bearer sk-made-up-1" {
		t.Fatalf("check: %v, sent %q", err, auth)
	}
	out, _ := json.Marshal(b.Status(ctx))
	file, _ := os.ReadFile(config.ConfigPath(d.opt.DataDir))
	if strings.Contains(string(out), "sk-made-up-1") || strings.Contains(string(file), "sk-made-up-1") {
		t.Error("the key is in the status or config.json")
	}
	if !strings.Contains(string(out), `"key_set":true`) || !strings.Contains(string(out), `"reader":"api"`) {
		t.Errorf("status: %s", out)
	}

	// Another path on the same host keeps the key; another host drops it.
	put(api.BrainSettings{API: &api.BrainAPISettings{URL: str(srv.URL)}})
	if stored() != "sk-made-up-1" {
		t.Error("the same host lost its key")
	}
	put(api.BrainSettings{API: &api.BrainAPISettings{URL: str("https://elsewhere.example/v1")}})
	if stored() != "" {
		t.Error("a key went on to another host")
	}
	put(api.BrainSettings{API: &api.BrainAPISettings{Key: str("sk-made-up-2")}})
	put(api.BrainSettings{API: &api.BrainAPISettings{URL: str("")}})
	if c := d.config().Brain; stored() != "" || c.APIURL != "" || c.APIKeyStored {
		t.Errorf("removed: %+v", c)
	}
}
