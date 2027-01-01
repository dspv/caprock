package daemon

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/brain"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/userenv"
)

// newBrain builds Second Brain's automatic extraction (ADR-063). It reads
// through whichever of the user's coding agents is chosen, or the one used
// most (ADR-103) — claude, codex, cursor-agent or gemini, found the way the
// launcher finds them — with the user's login-shell environment, from a
// folder of its own under the data directory; it runs only once the user
// has turned it on; no licence is needed.
func (d *Daemon) newBrain() *brain.Engine {
	env := func() []string { return userenv.Environ(d.log) }
	bin := func(agent string) func() string { return func() string { return d.mgr.AgentBinary(agent) } }
	run := filepath.Join(d.opt.DataDir, "brain", "run")
	claude := brain.ClaudeRunner{Binary: d.mgr.ClaudeBinary, Env: env, Dir: run}
	return &brain.Engine{
		Store: d.store, Bus: d.bus, Log: d.log,
		Config:      func() config.BrainConfig { return d.config().Brain },
		ClaudeFound: func() bool { return d.mgr.ClaudeBinary() != "" },
		HandoffOn:   func() bool { return d.config().MemoryOn() },
		RecallOn:    d.recallOn,
		Runner:      claude,
		Readers: map[string]brain.Runner{
			brain.ReaderClaude: claude,
			brain.ReaderCodex:  brain.CodexRunner{Binary: bin(agents.AgentCodex), Env: env, Dir: filepath.Join(run, "codex")},
			brain.ReaderCursor: &brain.CursorRunner{Binary: bin(agents.AgentCursor), Env: env, Dir: filepath.Join(run, "cursor")},
			brain.ReaderGemini: brain.GeminiRunner{Binary: bin(agents.AgentGemini), Env: env, Dir: filepath.Join(run, "gemini")},
			brain.ReaderAPI:    brain.APIRunner{Endpoint: d.brainAPI},
		},
		Installed: func(agent string) bool {
			if agent == brain.ReaderAPI {
				c := d.config().Brain
				return c.APIURL != "" && c.Models[brain.ReaderAPI] != ""
			}
			return d.mgr.AgentBinary(agent) != ""
		},
	}
}

// brainAPI is the address and key of the user's own API for one call
// (ADR-138). Under brainAPIMu, as Configure changes both, so a key is never
// sent to an address it was not given for.
func (d *Daemon) brainAPI(ctx context.Context) (string, string, error) {
	d.brainAPIMu.Lock()
	defer d.brainAPIMu.Unlock()
	c := d.config().Brain
	key, err := d.providerKey(ctx, brainAPISecret, "2nd Brain API", c.APIKeyStored, "")
	return c.APIURL, key, err
}

// newTLDRRunner is what AI;DR squeezes one answer with (ADR-072): the same
// headless call to the user's own claude as Second Brain's, from a folder of
// its own beside it, bounded to a minute.
func (d *Daemon) newTLDRRunner() brain.Runner {
	return brain.ClaudeRunner{
		Binary:  d.mgr.ClaudeBinary,
		Env:     func() []string { return userenv.Environ(d.log) },
		Dir:     filepath.Join(d.opt.DataDir, "brain", "tldr"),
		Timeout: time.Minute,
	}
}

// brainAdapter is api.BrainAuto over the engine and the saved settings.
type brainAdapter struct {
	d   *Daemon
	eng *brain.Engine
}

// brainStatus is the engine's status with the user's own API beside it.
type brainStatus struct {
	brain.Status
	API *brainAPIStatus `json:"api,omitempty"`
}

// brainAPIStatus is the user's own API as the settings show it: never the key.
type brainAPIStatus struct {
	URL  string `json:"url"`
	Host string `json:"host"`
	// Local: the server is on this computer, so nothing leaves it.
	Local    bool          `json:"local,omitempty"`
	Model    string        `json:"model"`
	KeySet   bool          `json:"key_set"`
	KeyWhere *secret.Where `json:"key_where,omitempty"`
}

func (b *brainAdapter) Status(ctx context.Context) any {
	c := b.d.config().Brain
	return brainStatus{Status: b.eng.Status(ctx), API: &brainAPIStatus{
		URL: c.APIURL, Host: brain.APIHost(c.APIURL), Local: brain.APILocal(c.APIURL), Model: c.Models[brain.ReaderAPI],
		KeySet: c.APIKeyStored, KeyWhere: b.d.secretWhere(brainAPISecret, c.APIKeyStored, c.APIKeyStored),
	}}
}

// CheckAPI asks the user's own API for one word, nothing of a session in it.
func (b *brainAdapter) CheckAPI(ctx context.Context) error {
	_, err := brain.APIRunner{Endpoint: b.d.brainAPI, Timeout: time.Minute}.Run(ctx, brain.Request{
		System: "You are being checked for a connection.", Prompt: "Answer with the one word OK.", Plain: true,
		Model: b.d.config().Brain.Models[brain.ReaderAPI],
	})
	return err
}

// setAPI changes the user's own API (ADR-138): the key in the secret store
// first, so a refusal there changes nothing, then the address. A key belongs
// to the host it was given for: an address elsewhere drops it.
func (b *brainAdapter) setAPI(ctx context.Context, set api.BrainAPISettings) error {
	d := b.d
	d.brainAPIMu.Lock()
	defer d.brainAPIMu.Unlock()
	cur := d.config().Brain
	addr, key := cur.APIURL, set.Key
	if set.URL != nil {
		addr = *set.URL
	}
	if addr == "" || (key == nil && brain.APIOrigin(addr) != brain.APIOrigin(cur.APIURL)) {
		none := ""
		key = &none
	}
	if key != nil && (*key != "" || cur.APIKeyStored) {
		if err := d.putSecret(ctx, brainAPISecret, *key); err != nil {
			return fmt.Errorf("could not keep the API key in the %s: %w", d.secretStore(brainAPISecret).Kind(), err)
		}
	}
	d.cfgMu.Lock()
	defer d.cfgMu.Unlock()
	c := &d.opt.Config.Brain
	c.APIURL = addr
	if key != nil {
		c.APIKeyStored = *key != ""
	}
	return nil
}

func (b *brainAdapter) DailyTokens() int64 { return b.eng.DailyTokens() }

func (b *brainAdapter) Configure(ctx context.Context, set api.BrainSettings) error {
	d := b.d
	if set.API != nil {
		if err := b.setAPI(ctx, *set.API); err != nil {
			return err
		}
	}
	d.cfgMu.Lock()
	c := &d.opt.Config.Brain
	turnedOn := false
	if set.Auto != nil {
		was := c.Auto != nil && *c.Auto
		v := *set.Auto
		c.Auto = &v
		// Reading starts from the moment of the yes: the sessions before it
		// are read only when a backfill asks for them.
		if v && !was {
			c.Since = time.Now().UnixMilli()
			turnedOn = true
		}
	}
	if set.DailyTokens != nil {
		c.DailyTokens = *set.DailyTokens
	}
	if set.Model != nil {
		c.Model = *set.Model
	}
	if set.Reader != nil {
		c.Reader = *set.Reader
		if c.Reader == brain.ReaderAuto {
			c.Reader = ""
		}
	}
	if set.Models != nil {
		// A copy, so the config already handed out is never written under it.
		m := make(map[string]string, len(c.Models)+len(*set.Models))
		for k, v := range c.Models {
			m[k] = v
		}
		for k, v := range *set.Models {
			if v == "" {
				delete(m, k)
			} else {
				m[k] = v
			}
		}
		if len(m) == 0 {
			m = nil
		}
		c.Models = m
	}
	if set.DailyReads != nil {
		c.DailyReads = *set.DailyReads
	}
	if set.Exclude != nil {
		c.Exclude = *set.Exclude
	}
	if set.Names != nil {
		v := *set.Names
		c.Names = &v
	}
	olderOn := false
	if set.ReadOlder != nil {
		olderOn = *set.ReadOlder && !c.ReadOlderOn()
		v := *set.ReadOlder
		c.ReadOlder = &v
	}
	cfg := d.opt.Config
	d.cfgMu.Unlock()
	if err := config.Save(d.opt.DataDir, cfg); err != nil {
		return err
	}
	if turnedOn || olderOn {
		b.eng.Kick()
	}
	return nil
}

func (b *brainAdapter) DraftRule(ctx context.Context, c store.BrainConflict) api.BrainRuleDraft {
	d := b.eng.DraftRule(ctx, c)
	return api.BrainRuleDraft{Title: d.Title, Summary: d.Summary, Drafted: d.Drafted, Why: d.Why}
}

func (b *brainAdapter) MemoriesUsed(nodes []store.BrainNode) { b.eng.MemoriesUsed(nodes) }

func (b *brainAdapter) ExcludedProjects() []string {
	return brain.ExcludedProjects(b.d.config().Brain.Exclude)
}

// brainExcludedFolder is whether a folder is one the user excluded from
// Second Brain: a session there is handed none of its memories.
func (d *Daemon) brainExcludedFolder(cwd string) bool {
	_, ok := brain.ExcludedFolder(d.config().Brain.Exclude, cwd, "")
	return ok
}

func (b *brainAdapter) Estimate(ctx context.Context, days int) (any, error) {
	return b.eng.EstimateFrom(ctx, time.Now().Add(-time.Duration(days)*24*time.Hour).UnixMilli())
}

func (b *brainAdapter) Backfill(_ context.Context, days int) error {
	d := b.d
	d.cfgMu.Lock()
	c := &d.opt.Config.Brain
	if c.Auto == nil || !*c.Auto {
		d.cfgMu.Unlock()
		return api.ErrBrainAutoOff
	}
	reach := time.Duration(days) * 24 * time.Hour
	c.BackfillSince = time.Now().Add(-reach).UnixMilli()
	// Asking, after an estimate, for more days than the recent window is
	// asking for the older sessions too: remembered, as Read them too is.
	if reach > brain.RecentWindow {
		on := true
		c.ReadOlder = &on
	}
	cfg := d.opt.Config
	d.cfgMu.Unlock()
	if err := config.Save(d.opt.DataDir, cfg); err != nil {
		return err
	}
	b.eng.Kick()
	return nil
}
