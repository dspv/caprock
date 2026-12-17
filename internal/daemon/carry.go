package daemon

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/agentcat"
	"github.com/dspv/caprock/internal/carry"
	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/internal/userenv"
)

// carrier is api.Carrier (ADR-113): internal/carry with this machine's
// files, its login shell's PATH and carried.json in the data directory.
type carrier struct {
	d      *Daemon
	ledger *carry.Ledger
	// run is swapped by tests; nil runs the program for real.
	run carry.Runner
}

func newCarrier(d *Daemon) *carrier {
	return &carrier{d: d, ledger: &carry.Ledger{Path: filepath.Join(d.opt.DataDir, "carried.json")}}
}

func (c *carrier) env() carry.Env {
	vars := userenv.Cached()
	if vars == nil {
		vars = os.Environ()
	}
	env := agentcat.DefaultEnv(vars)
	host, _ := os.Hostname()
	run := c.run
	if run == nil {
		run = loginRunner(env.Vars)
	}
	return carry.Env{GOOS: runtime.GOOS, Home: env.Home, Getenv: func(k string) string { return envVar(env.Vars, k) }, Run: run, Hostname: host,
		Manifest: filepath.Join(c.d.opt.DataDir, "carried-here.json")}
}

func (c *carrier) CarryOffer() carry.Offer { return c.env().Offer() }

func (c *carrier) CarryRead(ctx context.Context, what, host string, include []string) (carry.Payload, error) {
	return c.env().Read(ctx, what, host, include...)
}

func (c *carrier) CarryApply(ctx context.Context, p carry.Payload) (carry.Result, error) {
	return c.env().Apply(ctx, p)
}

func (c *carrier) CarryRemove(ctx context.Context, what, host string) error {
	return c.env().Remove(ctx, what, host)
}

func (c *carrier) CarrySent(id string) []carry.Sent { return c.ledger.For(id) }

func (c *carrier) CarryRecord(id string, s carry.Sent) error { return c.ledger.Put(id, s) }

func (c *carrier) CarryAuto() bool { return c.d.config().CarrySignInsOn() }

// loginRunner runs a program found on the login shell's PATH, told never to
// ask anything or check for updates, for at most a minute. What it printed
// on standard error is the error; the caller redacts it.
func loginRunner(vars []string) carry.Runner {
	env := append(append([]string{}, vars...),
		"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GLAB_CHECK_UPDATE=false", "NO_COLOR=1", "GIT_TERMINAL_PROMPT=0")
	return func(ctx context.Context, stdin, name string, args ...string) (string, error) {
		bin, err := lookOnPath(vars, name)
		if err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		cmd := hidewin.CommandContext(ctx, bin, args...) //nolint:gosec // fixed programs and subcommands (internal/carry)
		cmd.Env = env
		cmd.WaitDelay = time.Second
		cmd.Stdin = strings.NewReader(stdin)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				return "", errors.New(name + " did not finish within a minute")
			}
			if msg := strings.TrimSpace(errb.String()); msg != "" {
				return "", errors.New(msg)
			}
			return "", err
		}
		return out.String(), nil
	}
}

// lookOnPath finds name on the login PATH, then in the installers' usual
// folders.
func lookOnPath(vars []string, name string) (string, error) {
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = []string{name + ".exe", name + ".cmd"}
	}
	dirs := userenv.Dirs(envVar(vars, "PATH"))
	dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin")
	for _, d := range dirs {
		for _, n := range names {
			p := filepath.Join(d, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	return "", errors.New(name + " is not installed here: " + exec.ErrNotFound.Error())
}
