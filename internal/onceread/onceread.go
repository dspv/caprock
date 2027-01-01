// Package onceread answers a question about cost with no daemon running: it
// reads every agent's own session files once into a database of its own,
// serves the daemon's API from it inside this process, and deletes it.
//
// Nothing of the user's is written: not Caprock's data directory, not an
// agent's folder, no hook, no process left behind. What it cannot have is what
// only a running Caprock keeps: sessions whose files the agent has since
// deleted, and Gemini CLI's, which are counted as they run.
package onceread

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/antigravity"
	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/codex"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/cursor"
	"github.com/dspv/caprock/internal/deepseek"
	"github.com/dspv/caprock/internal/hermes"
	"github.com/dspv/caprock/internal/ingest"
	"github.com/dspv/caprock/internal/opencode"
	"github.com/dspv/caprock/internal/rollup"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
	"github.com/dspv/caprock/internal/version"
)

// Answers is the API over what was read. Close deletes it.
type Answers struct {
	h   http.Handler
	st  *store.Store
	dir string
}

// Read reads the agents' files of this computer. dataDir is Caprock's own
// directory, which may not exist: the pricing table and the folders of the
// user's subscriptions are read from it.
func Read(ctx context.Context, dataDir string) (_ *Answers, err error) {
	tmp, err := os.MkdirTemp("", "caprock-once-")
	if err != nil {
		return nil, err
	}
	a := &Answers{dir: tmp}
	defer func() {
		if err != nil {
			_ = a.Close()
		}
	}()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if a.st, err = store.Open(ctx, config.DBPath(tmp), log); err != nil {
		return nil, err
	}
	table, err := cost.Load(config.PricingPath(dataDir))
	if err != nil {
		return nil, err
	}
	b := bus.New()
	rec := rollup.New(a.st, table, b, log)
	rec.SubscriptionOf = func(p string) string { return subs.Of(dataDir, p) }

	if err := readAll(ctx, readers(dataDir, a.st, rec, log)); err != nil {
		return nil, err
	}
	a.h = api.New(api.Deps{Store: a.st, Bus: b, Table: table, Version: version.Version, Token: "none", Now: time.Now})
	return a, nil
}

// reader is one importer. run reads until its context ends and calls first
// when its first pass has.
type reader struct {
	name string
	run  func(ctx context.Context, first func()) error
}

// readAll runs each reader for its first pass, side by side. One that cannot
// read its agent is left out, as the daemon leaves it out.
func readAll(ctx context.Context, rs []reader) error {
	var wg sync.WaitGroup
	for _, r := range rs {
		wg.Go(func() {
			one, stop := context.WithCancel(ctx)
			defer stop()
			_ = r.run(one, stop)
		})
	}
	wg.Wait()
	return ctx.Err()
}

func readers(dataDir string, st *store.Store, rec *rollup.Recorder, log *slog.Logger) []reader {
	const every = time.Hour // never reached: each stops after its first pass
	var out []reader
	claude := func(root string) {
		if !isDir(root) { // the tailer would create it
			return
		}
		t := ingest.New(root, rec, st, log)
		out = append(out, reader{"claude", func(ctx context.Context, first func()) error {
			t.FirstRead = first
			return t.Run(ctx)
		}})
	}
	cx := func(sub string, dirs ...string) {
		if ts, err := codex.ListAll(dirs); err != nil || len(ts) == 0 {
			return
		}
		in := codex.NewIngester(dirs, rec, log, every)
		if sub != "" {
			in.Subscription, in.LimitPrefix = sub, subs.LimitPrefix(sub)
		}
		out = append(out, reader{"codex", func(ctx context.Context, first func()) error {
			in.FirstRead = first
			return in.Run(ctx)
		}})
	}

	if root, err := ingest.DefaultRoot(); err == nil {
		claude(root)
	}
	cx("", codex.Dirs()...)
	// The other sign-ins' folders (ADR-048).
	profiles, _ := os.ReadDir(subs.ProfilesDir(dataDir))
	for _, p := range profiles {
		if !p.IsDir() || !subs.ValidID(p.Name()) {
			continue
		}
		dir := subs.Dir(dataDir, p.Name())
		claude(filepath.Join(dir, "projects"))
		cx(p.Name(), filepath.Join(dir, "sessions"), filepath.Join(dir, "archived_sessions"))
	}
	if dir := deepseek.Dir(); dir != "" {
		if ts, err := deepseek.List(dir); err == nil && len(ts) > 0 {
			in := deepseek.NewIngester(dir, rec, log, every)
			out = append(out, reader{"deepseek", func(ctx context.Context, first func()) error {
				in.FirstRead = first
				return in.Run(ctx)
			}})
		}
	}
	if homes := antigravity.Homes(antigravity.Dir(), nil); len(homes) > 0 {
		in := antigravity.NewIngester(func() []string { return homes }, rec, log, every)
		out = append(out, reader{"antigravity", func(ctx context.Context, first func()) error {
			in.FirstRead = first
			return in.Run(ctx)
		}})
	}
	if p := opencode.DBPath(); p != "" {
		if db, err := opencode.Open(p); err == nil {
			in := opencode.NewIngester(db, rec, log, every)
			in.Gate.Path = p
			out = append(out, reader{"opencode", func(ctx context.Context, first func()) error {
				defer db.Close()
				if _, err := opencode.Sessions(ctx, db); err != nil {
					return err
				}
				in.FirstRead = first
				return in.Run(ctx)
			}})
		}
	}
	if p := hermes.DBPath(); p != "" {
		if db, err := hermes.Open(p); err == nil {
			in := hermes.NewIngester(db, rec, log, every)
			in.Gate.Path = p
			out = append(out, reader{"hermes", func(ctx context.Context, first func()) error {
				defer db.Close()
				if _, err := hermes.Sessions(ctx, db); err != nil {
					return err
				}
				in.FirstRead = first
				return in.Run(ctx)
			}})
		}
	}
	if p := cursor.DBPath(); p != "" {
		if db, err := cursor.Open(p); err == nil {
			in := cursor.NewIngester(db, p, cursor.UserDir(), rec, log, every)
			out = append(out, reader{"cursor", func(ctx context.Context, first func()) error {
				defer db.Close()
				if _, err := cursor.Composers(ctx, db); err != nil {
					return err
				}
				in.FirstRead = first
				return in.Run(ctx)
			}})
		}
	}
	return out
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// Get is a GET of the daemon's API, answered here. An error reads as the
// daemon's own over HTTP does.
func (a *Answers) Get(ctx context.Context, path string) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1"+path, nil)
	if err != nil {
		return nil, err
	}
	r.RemoteAddr = "127.0.0.1:0"
	w := &answer{head: http.Header{}, code: http.StatusOK}
	a.h.ServeHTTP(w, r)
	if w.code != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", path, strings.TrimSpace(w.body.String()))
	}
	return w.body.Bytes(), nil
}

// Close deletes what was read.
func (a *Answers) Close() error {
	if a.st != nil {
		_ = a.st.Close()
	}
	return os.RemoveAll(a.dir)
}

type answer struct {
	head http.Header
	code int
	body bytes.Buffer
}

func (w *answer) Header() http.Header         { return w.head }
func (w *answer) WriteHeader(code int)        { w.code = code }
func (w *answer) Write(b []byte) (int, error) { return w.body.Write(b) }
