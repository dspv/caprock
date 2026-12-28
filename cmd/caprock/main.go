// caprock is the mission-control CLI and daemon: `caprock up` starts the local
// daemon (hook receiver + transcript ingest + API + dashboard), `caprock down`
// stops it, `caprock status` reports, `caprock hooks install|uninstall|status`
// manage the shim in ~/.claude/settings.json, and
// `caprock service install|uninstall|status` registers the daemon with the OS's
// login-time supervisor so it survives a reboot.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/daemon"
	"github.com/dspv/caprock/internal/disclaim"
	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/keepawake"
	"github.com/dspv/caprock/internal/shim"
	"github.com/dspv/caprock/internal/statusline"
	"github.com/dspv/caprock/internal/version"
)

func main() {
	// Started as caprock-hook: where no separate shim ships beside it (a
	// desktop app from before 2026-12-27), the daemon puts this binary at
	// <data dir>/caprock-hook (hooks.EnsureShim) and it runs as the shim there — the same code as `caprock hook`, which
	// always exits 0 (rule 3).
	if isShimName(os.Args[0]) {
		shim.Run(os.Stdin, os.Stdout)
		os.Exit(0)
	}
	// Next: a process started as the disclaim trampoline becomes the program
	// it was asked to run and never gets further.
	disclaim.Main()
	disclaim.Enable()
	if err := newRoot().Execute(); err != nil {
		var ec exitCodeError
		if errors.As(err, &ec) {
			os.Exit(ec.code)
		}
		var ce codedError
		if errors.As(err, &ce) {
			fmt.Fprintln(os.Stderr, "error:", ce.msg)
			os.Exit(ce.code)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// isShimName reports whether argv[0] names the hook shim: caprock-hook, or
// caprock-hook.exe, under any directory and with either separator.
func isShimName(arg0 string) bool {
	if i := strings.LastIndexAny(arg0, `/\`); i >= 0 {
		arg0 = arg0[i+1:]
	}
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSuffix(arg0, ".exe"), ".EXE"), "caprock-hook")
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "caprock",
		Short: "All your coding agents in one window: Claude Code, Codex, OpenCode and more",
		Long: "Caprock watches every Claude Code session on this machine (hooks + transcripts), shows live activity, cost and loop alerts at http://127.0.0.1 on its configured port (22776 on a fresh install; `caprock url` prints it), and keeps all data local.\n\n" +
			"Running agents across a team? A shared server, free for up to 5 developers: https://caprock.dev/teams/?ref=cli-help",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version.Version,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return refuseFromCache(cmd, config.PkgInstallHere())
		},
	}
	root.AddCommand(upCmd(), downCmd(), statusCmd(), reportCmd(), costCmd(), searchCmd(), exportCmd(), sessionsCmd(), newCmd(), tasksCmd(), taskCmd(), hooksCmd(), hookCmd(), statuslineCmd(), licenseCmd(), serviceCmd(), versionCmd(), ptyHostCmd(), worktreeSetupCmd(), doctorCmd(), remoteCmd(), pairCmd(), setupCmd(), machinesCmd(), joinCmd(), moduleCmd(), mcpCmd(), urlCmd(), teamCmd())
	return root
}

// --- up ---

func upCmd() *cobra.Command {
	var (
		port       int
		noOpen     bool
		noHooks    bool
		yes        bool
		foreground bool
		useLAN     bool
		dataDirF   string
		hiveDir    string
		repoDir    string
	)
	c := &cobra.Command{
		Use:   "up",
		Short: "Start the daemon, install the hook shim (with consent), open the dashboard",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dataDirF != "" {
				_ = os.Setenv(config.EnvDataDir, dataDirF)
			}
			dir, err := config.EnsureDataDir()
			if err != nil {
				return err
			}
			cfg, err := config.Load(dir)
			if err != nil {
				return err
			}
			if port != 0 {
				cfg.Port = port
			}
			// Already running?
			if rt, err := config.ReadRuntime(dir); err == nil && daemonAlive(rt) {
				fmt.Fprintf(cmd.OutOrStdout(), "caprock is already running at http://127.0.0.1:%d (pid %d)\n", rt.Port, rt.PID)
				if !noOpen && cfg.OpenBrowser {
					openBrowser(fmt.Sprintf("http://127.0.0.1:%d", rt.Port))
				}
				return nil
			}
			// A daemon upgrading its database holds the data directory: a
			// second one would only fail on the lock.
			if _, ok := config.ReadUpgrading(dir); ok {
				if rt, ok := awaitDaemon(cmd, dir, startWait); ok {
					reportUp(cmd, rt, dir, cfg, noOpen, hiveDir)
					return nil
				}
			}
			_ = config.RemoveRuntime(dir) // stale file from a crashed run

			// Shim: place it in the data dir and register it.
			if !noHooks {
				if err := hooks.EnsureShim(dir); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", err)
				} else if err := maybeInstallHooks(cmd, dir, yes); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: hooks not installed: %v\n", err)
				}
				// The statusLine feeds plan-limit windows (Pro/Max) to the Cost
				// screen and puts this session's counters on the line; offer it
				// the same way as hooks. Non-fatal if declined. Not when
				// Settings → Status line is Off: that removed our entry, and
				// the next start must not put it back.
				if config.StatuslineRegistered(cfg.StatuslineMode) {
					if err := maybeInstallStatusline(cmd, yes); err != nil {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: statusline not installed: %v\n", err)
					}
				}
			}

			if !foreground {
				return detach(cmd, dir, cfg, noOpen, useLAN, hiveDir, repoDir)
			}
			return runForeground(cmd, dir, cfg, noOpen, useLAN, hiveDir, repoDir)
		},
	}
	c.Flags().IntVar(&port, "port", 0, "listen port (default from config.json; 22776 on a fresh install)")
	c.Flags().BoolVar(&noOpen, "no-open", false, "do not open the dashboard in a browser")
	c.Flags().BoolVar(&noHooks, "no-hooks", false, "do not install/verify the hook shim")
	c.Flags().BoolVarP(&yes, "yes", "y", false, "assume yes for the hook install prompt")
	c.Flags().BoolVar(&foreground, "foreground", false, "run in the foreground (logs to stderr) instead of detaching")
	c.Flags().BoolVar(&useLAN, "lan", false, "also listen on this machine's private network address, so a tablet or phone can reach the dashboard after pairing")
	c.Flags().StringVar(&dataDirF, "data-dir", "", "override the data directory (also $CAPROCK_DATA_DIR)")
	c.Flags().StringVar(&hiveDir, "hive", "", "run tasks unattended: queue directory for the task runner (created if missing)")
	c.Flags().StringVar(&repoDir, "repo", "", "the repo workers operate on, one git worktree each (default: current directory)")
	return c
}

func runForeground(cmd *cobra.Command, dir string, cfg config.Config, noOpen, useLAN bool, hiveDir, repoDir string) error {
	log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return daemon.Run(ctx, daemon.Options{
		DataDir: dir, Config: cfg, Version: version.Version, Log: log, HiveDir: hiveDir, RepoCwd: repoDir,
		HolderExe: holderExe(dir),
		LAN:       useLAN,
		KeepAwake: keepawake.NewOS(),
		OnReady: func(url string) {
			fmt.Fprintf(cmd.OutOrStdout(), "caprock is up at %s  (data: %s)\n", url, dir)
			printHive(cmd, hiveDir)
			if !noOpen && cfg.OpenBrowser {
				openBrowser(url)
			}
		},
	})
}

// detach re-executes this binary with `up --foreground` as a background
// process whose stdout/stderr go to <data_dir>/caprock.log, then waits until
// runtime.json appears.
func detach(cmd *cobra.Command, dir string, cfg config.Config, noOpen, useLAN bool, hiveDir, repoDir string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	logf, err := os.OpenFile(config.LogPath(dir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	childArgs := []string{"up", "--foreground", "--no-open", "--no-hooks", "--port", fmt.Sprint(cfg.Port)}
	if hiveDir != "" {
		childArgs = append(childArgs, "--hive", hiveDir)
	}
	if repoDir != "" {
		childArgs = append(childArgs, "--repo", repoDir)
	}
	if useLAN {
		// The child is the process that serves, so the flag has to reach it —
		// without this line `caprock up --lan` reports success and listens on
		// loopback, which is the worst kind of wrong: a promise kept in the
		// message and broken in the socket.
		childArgs = append(childArgs, "--lan")
	}
	child := exec.Command(self, childArgs...)
	child.Env = append(os.Environ(), config.EnvDataDir+"="+dir)
	child.Stdout, child.Stderr = logf, logf
	child.Stdin = nil
	setDetached(child)
	if err := child.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	_ = child.Process.Release()
	if rt, ok := awaitDaemon(cmd, dir, startWait); ok {
		reportUp(cmd, rt, dir, cfg, noOpen, hiveDir)
		return nil
	}
	// The child failed to come up. Surface the real cause from its log (the most
	// common one is the port already being in use) instead of a bare timeout.
	if cause := lastLogError(config.LogPath(dir)); cause != "" {
		return fmt.Errorf("daemon did not start: %s\n(full log: %s)", cause, config.LogPath(dir))
	}
	return fmt.Errorf("daemon did not report ready within %v; see %s", startWait, config.LogPath(dir))
}

const startWait = 10 * time.Second

// awaitDaemon waits up to wait for runtime.json to name a daemon that
// answers. One upgrading its database answers only once it has copied and
// migrated it, and then has the rest of its start to do: the wait lasts
// while upgrading.json is fresh, and wait again after.
func awaitDaemon(cmd *cobra.Command, dir string, wait time.Duration) (config.Runtime, bool) {
	deadline := time.Now().Add(wait)
	told := false
	for {
		if rt, err := config.ReadRuntime(dir); err == nil && daemonAlive(rt) {
			return rt, true
		}
		if _, ok := config.ReadUpgrading(dir); ok {
			if !told {
				fmt.Fprintln(cmd.OutOrStdout(), "Upgrading the database, which can take a minute…")
				told = true
			}
			deadline = time.Now().Add(wait)
		}
		if !time.Now().Before(deadline) {
			return config.Runtime{}, false
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func reportUp(cmd *cobra.Command, rt config.Runtime, dir string, cfg config.Config, noOpen bool, hiveDir string) {
	url := fmt.Sprintf("http://127.0.0.1:%d", rt.Port)
	fmt.Fprintf(cmd.OutOrStdout(), "caprock is up at %s  (pid %d, log: %s)\n", url, rt.PID, config.LogPath(dir))
	printHive(cmd, hiveDir)
	if !noOpen && cfg.OpenBrowser {
		openBrowser(url)
	}
}

// lastLogError returns the most recent error-ish line from the daemon log, made
// friendly where we recognize it (a taken port is the usual first-run footgun),
// or "" if nothing useful is there. Best-effort: any read error yields "".
func lastLogError(logPath string) string {
	b, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	// Scan from the end for the last line that looks like a failure.
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-40; i-- {
		l := strings.TrimSpace(lines[i])
		low := strings.ToLower(l)
		if strings.Contains(low, "already running for this data directory") {
			// The data directory's lock (daemon.AlreadyRunningError): the
			// line names the pid, which is all there is to say.
			return strings.TrimPrefix(l, "error: ")
		}
		if strings.Contains(low, "is from a newer caprock") {
			// A database a newer Caprock migrated (store.SchemaTooNewError):
			// the line names both schema numbers and what to install.
			return strings.TrimPrefix(l, "error: ")
		}
		if strings.Contains(low, "address already in use") || strings.Contains(low, "bind:") {
			return "port 127.0.0.1 is already in use — another caprock may be running (try `caprock status`, or `caprock down`), or pass `--port <n>`"
		}
		if strings.Contains(low, "level=error") || strings.Contains(low, "level=fatal") || strings.Contains(low, "panic:") {
			return l
		}
	}
	return ""
}

func maybeInstallHooks(cmd *cobra.Command, dir string, yes bool) error {
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return err
	}
	shimPath := hooks.ShimCommand(dir)
	st, err := hooks.Inspect(sp, shimPath)
	if err != nil {
		return err
	}
	if len(st.Missing) == 0 {
		return nil
	}
	if !yes {
		fmt.Fprintf(cmd.OutOrStdout(), "Caprock adds a hook to %s so it can see your sessions. It backs the file up first.\n", sp)
		if !confirm(cmd, "Install now? [Y/n] ") {
			fmt.Fprintln(cmd.OutOrStdout(), "Skipped. Run `caprock hooks install` later; transcript tailing still works (delayed).")
			return nil
		}
	}
	// The same call the dashboard's Install button makes.
	_, backup, err := hooks.InstallFor(dir, sp)
	if err != nil {
		return err
	}
	if backup != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "hooks installed (backup: %s)\n", backup)
	} else {
		fmt.Fprintln(cmd.OutOrStdout(), "hooks installed")
	}
	return nil
}

// statuslineCommandStr is the command to register as Claude Code's
// statusLine.command: this executable plus the `statusline` subcommand.
func statuslineCommandStr() string {
	self, err := executablePath()
	if err != nil {
		return "caprock statusline"
	}
	// Same treatment as a hook command, through the same function: forward
	// slashes so bash does not eat a Windows path's backslashes, quotes so a
	// space cannot split it, and the argument left outside the quotes. This
	// carried the spaces-only version of the bug that broke every Windows
	// install's hooks — including its statusLine, which a user had to repair by
	// hand.
	return hooks.ShellCommand(config.LinkedStablePath(self)) + " statusline"
}

// maybeInstallStatusline offers to register `caprock statusline` as Claude Code's
// statusLine, which puts the plan-limit windows (Pro/Max) and the session's own
// counters on the line. Same consent contract as hooks: TTY prompt, or `--yes`
// for scripts. It never clobbers a statusLine the user already set to something
// else.
func maybeInstallStatusline(cmd *cobra.Command, yes bool) error {
	cmdStr := statuslineCommandStr()
	sp, err := hooks.DefaultSettingsPath()
	if err != nil {
		return err
	}
	ours, present, err := hooks.StatuslineInstalled(sp, cmdStr)
	if err != nil {
		return err
	}
	if ours {
		// Already ours, in either form. An existing `… statusline --rich`
		// registration keeps working because the flag survives as a no-op, and
		// a bare `… statusline` now shows the counters too — so an upgrade
		// needs no settings rewrite and no prompt to switch.
		//
		// The exception is an entry that cannot run at all: a version of ours
		// quoted the whole command, which the shell resolves as one nonexistent
		// filename, so the status line printed nothing and said nothing about
		// why. Repair it and say so — silently fixing a file the user owns is
		// worse than a line of output, and they deserve to know why a status
		// line that was blank has come back.
		repaired, err := hooks.RepairStatusline(sp, cmdStr)
		if err != nil {
			return err
		}
		if repaired {
			fmt.Fprintln(cmd.OutOrStdout(), "statusline repaired: the stored command was quoted so it could never run (backed up first)")
		}
		return nil
	}
	if present {
		// The user has their own statusLine (ccusage is common) — don't touch
		// it, but always say so. This line used to be behind `if !yes`, and
		// `caprock statusline install` calls with yes=true: the subcommand
		// printed nothing and exited 0, having done nothing at all.
		// Name the edit, not a command: `caprock statusline install` is the
		// command that lands here, so pointing at it sent the user in a circle.
		fmt.Fprintf(cmd.OutOrStdout(), "You already have a statusLine set in %s; leaving it. To use Caprock's instead, set statusLine.command to: %s\n", sp, cmdStr)
		return nil
	}
	if !yes {
		fmt.Fprintf(cmd.OutOrStdout(), "Caprock can also show your plan limits and this session's numbers on Claude Code's status line (backed up first).\n")
		if !confirm(cmd, "Add it? [Y/n] ") {
			fmt.Fprintln(cmd.OutOrStdout(), "Skipped. Run `caprock statusline install` later to enable plan limits.")
			return nil
		}
	}
	backup, err := hooks.InstallStatusline(sp, cmdStr)
	if err != nil {
		return err
	}
	if backup != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "statusline installed (backup: %s)\n", backup)
	} else {
		fmt.Fprintln(cmd.OutOrStdout(), "statusline installed")
	}
	return nil
}

func confirm(cmd *cobra.Command, prompt string) bool {
	if !stdinIsTerminal(cmd) {
		return false // nobody to ask: do not block, do not assume
	}
	fmt.Fprint(cmd.OutOrStdout(), prompt)
	return readYes(cmd.InOrStdin())
}

// readYes reads the answer to a [Y/n] question. Enter alone is a yes, since
// the prompt says so; an input that ends before any answer is not one.
func readYes(in io.Reader) bool {
	line, err := bufio.NewReader(in).ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	if line == "" {
		return err == nil
	}
	return line == "y" || line == "yes"
}

// --- down ---

func downCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "down",
		Short: "Stop the daemon (keeps all data; sessions started in Caprock keep running)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := config.DataDir()
			if err != nil {
				return err
			}
			rt, rtErr := config.ReadRuntime(dir)
			running := rtErr == nil && daemonAlive(rt)
			if !running {
				// Absent/unreadable runtime.json, or a dead pid, both mean "not running".
				_ = config.RemoveRuntime(dir)
				fmt.Fprintln(cmd.OutOrStdout(), "caprock is not running")
				return nil
			}
			req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1/shutdown", rt.Port), nil)
			req.Header.Set("Authorization", "Bearer "+rt.Token)
			resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
			if err != nil {
				return fmt.Errorf("shutdown request: %w", err)
			}
			_ = resp.Body.Close()
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				if _, err := config.ReadRuntime(dir); errors.Is(err, os.ErrNotExist) {
					fmt.Fprintln(cmd.OutOrStdout(), "caprock stopped; your data is intact in", dir)
					return nil
				}
				time.Sleep(100 * time.Millisecond)
			}
			return errors.New("daemon did not stop within 10s")
		},
	}
}

// --- status ---

func statusCmd() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "status",
		Short: "Show daemon, hooks and ingest status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := config.DataDir()
			if err != nil {
				return err
			}
			rt, err := config.ReadRuntime(dir)
			running := err == nil && daemonAlive(rt)
			out := cmd.OutOrStdout()
			if !running {
				sp, _ := hooks.DefaultSettingsPath()
				hs, _ := hooks.Inspect(sp, hooks.ShimCommand(dir))
				// The address it will listen on: the configured port, not an
				// assumed one (#1095).
				url, _, _ := localURL(dir)
				if asJSON {
					return json.NewEncoder(out).Encode(map[string]any{"running": false, "url": url, "data_dir": dir, "hooks": hs})
				}
				fmt.Fprintf(out, "daemon:  not running (configured address %s)\ndata:    %s\nhooks:   %d/%d events registered in %s\n", url, dir, len(hs.Installed), len(hooks.Events), sp)
				return nil
			}
			resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/v1/status", rt.Port))
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if asJSON {
				_, _ = out.Write(body)
				return nil
			}
			var st daemon.Status
			if err := json.Unmarshal(body, &st); err != nil {
				_, _ = out.Write(body)
				return nil
			}
			fmt.Fprintf(out, "daemon:  running  %s  (pid %d, up %s, %s)\n", st.URL, st.PID, (time.Duration(st.UptimeS) * time.Second).String(), st.Version)
			fmt.Fprintf(out, "data:    %s\n", st.DataDir)
			fmt.Fprintf(out, "pricing: %s (%d models%s)\n", st.Pricing.Version, st.Pricing.Models, map[bool]string{true: ", user override", false: ""}[st.Pricing.UserOverride])
			if st.Hooks != nil {
				fmt.Fprintf(out, "hooks:   %d/%d events registered in %s\n", len(st.Hooks.Installed), len(hooks.Events), st.Hooks.SettingsPath)
			}
			if st.Ingest != nil {
				fmt.Fprintf(out, "ingest:  %d transcripts, %d events stored, %d deduped, backfill %s\n", st.Ingest.FilesKnown, st.Ingest.EventsStored, st.Ingest.EventsDeduped, map[bool]string{true: "done", false: "running"}[st.Ingest.BackfillDone])
			}
			// A dead tailer used to be a log line nobody reads: status printed
			// "backfill done" while nothing was being captured at all.
			if st.IngestError != "" {
				fmt.Fprintf(out, "         STOPPED: %s\n", st.IngestError)
				fmt.Fprintln(out, "         No new sessions are being captured. Check that ~/.claude is readable, then restart with `caprock down && caprock up`.")
			}
			if m := st.EventsMove; m != nil {
				fmt.Fprintf(out, "upgrade: moving older events into the upgraded database, %d of %d (%d%%)\n", m.Moved, m.Total, m.Moved*100/max(m.Total, 1))
			}
			if c := st.UpgradeCopySkipped; c != nil {
				fmt.Fprintf(out, "upgrade: WARNING %s\n", daemon.CopySkippedLine(c))
			}
			// A machine that runs OpenCode shows those sessions mixed in with
			// Claude Code's, so "no OpenCode sessions" and "OpenCode is not
			// being read" look identical on the dashboard. Say which it is.
			if st.OpenCode != nil {
				fmt.Fprintf(out, "opencode: %d sessions read, %d events stored\n", st.OpenCode.Sessions, st.OpenCode.Events)
			}
			// Same for Codex, with one addition: it reports token counts but
			// never names a model on most transcripts, and a turn with no model
			// cannot be priced. Saying how many were left unpriced is the
			// difference between a cost figure that looks low and one a reader
			// knows is partial.
			if st.Codex != nil {
				fmt.Fprintf(out, "codex:   %d transcripts read, %d events stored\n", st.Codex.Sessions, st.Codex.Events)
				if st.Codex.Unpriced > 0 {
					fmt.Fprintf(out, "         %d turns carried no model id, so they have tokens but no cost\n", st.Codex.Unpriced)
				}
			}
			// Spawning needs the `claude` binary. When it is missing, every
			// spawn control is disabled and nothing said why — not here, not in
			// `caprock up`, not on the dashboard.
			if st.ClaudeAvailable {
				fmt.Fprintf(out, "claude:  found on PATH — Caprock can start sessions for you\n")
			} else {
				fmt.Fprintf(out, "claude:  not on PATH — install Claude Code to start sessions here; watching still works\n")
			}
			// Which environment a started session gets. A session that cannot
			// find gcloud while a terminal can is this line reading "daemon's".
			switch e := st.ShellEnv; e.Source {
			case "login-shell":
				fmt.Fprintf(out, "env:     sessions start with your login shell's environment (%s, read %s ago)\n",
					e.Shell, time.Since(time.UnixMilli(e.ResolvedAt)).Round(time.Second))
			case "resolving":
				fmt.Fprintf(out, "env:     reading your login shell's environment (%s)…\n", e.Shell)
			case "daemon":
				fmt.Fprintf(out, "env:     could not read your login shell's environment (%s: %s); sessions start with the daemon's, retrying\n", e.Shell, e.Error)
			}
			fmt.Fprintf(out, "ui:      %s\n", map[bool]string{true: "embedded", false: "placeholder (built without dashboard)"}[st.UIBuilt])
			// Which hive is in force was reported nowhere — not here, not in
			// /v1/status, not in the startup line — so there was no way to ask
			// a running daemon what it was orchestrating.
			if st.Orchestration {
				fmt.Fprintf(out, "hive:    %s (repo: %s)\n", st.Hive, st.Repo)
			} else {
				fmt.Fprintln(out, "hive:    off — turn the task runner on from the dashboard's Tasks screen, or restart with `caprock up --hive <dir>`")
			}
			return nil
		},
	}
	c.Flags().BoolVar(&asJSON, "json", false, "print raw JSON")
	return c
}

// --- hooks ---

func hooksCmd() *cobra.Command {
	c := &cobra.Command{Use: "hooks", Short: "Manage the shim entry in ~/.claude/settings.json"}
	c.AddCommand(
		&cobra.Command{
			Use: "install", Short: "Register the shim for all Caprock events (non-destructive, backs up first)",
			RunE: func(cmd *cobra.Command, _ []string) error {
				dir, err := config.EnsureDataDir()
				if err != nil {
					return err
				}
				if err := hooks.EnsureShim(dir); err != nil {
					return err
				}
				return maybeInstallHooks(cmd, dir, true)
			},
		},
		&cobra.Command{
			Use: "uninstall", Short: "Remove Caprock's entries; other hooks are untouched",
			RunE: func(cmd *cobra.Command, _ []string) error {
				dir, err := config.DataDir()
				if err != nil {
					return err
				}
				sp, err := hooks.DefaultSettingsPath()
				if err != nil {
					return err
				}
				removed, err := hooks.Uninstall(sp, hooks.ShimCommand(dir))
				if err != nil {
					return err
				}
				if removed {
					fmt.Fprintln(cmd.OutOrStdout(), "hooks removed from", sp)
				} else {
					fmt.Fprintln(cmd.OutOrStdout(), "nothing to remove")
				}
				// Spawning a session pre-accepts Claude Code's folder-trust dialog for
				// its cwd. That grant used to be permanent and one-way: uninstall left
				// a trusted-project entry behind for every worktree Caprock had ever
				// created, including long-deleted ones. Revoke exactly the folders
				// Caprock granted, never one the user accepted themselves. Best-effort:
				// a failure here must not fail the hook uninstall that already
				// succeeded.
				n, err := agents.RevokeTrustGrants()
				if err != nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "could not revoke folder-trust grants:", err)
					return nil
				}
				if n > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "revoked %d folder-trust grant(s) from ~/.claude.json\n", n)
				}
				if removed {
					sayUninstallPage(cmd.OutOrStdout())
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "restore [backup]",
			Short: "List Caprock's settings.json backups, or restore one",
			Long: "Caprock snapshots ~/.claude/settings.json before it first modifies it, and again\n" +
				"whenever the file has changed since the last snapshot. With no argument this lists\n" +
				"the snapshots; with one it copies that snapshot back over settings.json.\n\n" +
				"Restoring takes a fresh snapshot of the current file first, so a restore is itself\n" +
				"undoable. Which snapshot you want is your call — Caprock never picks for you.",
			Args: cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				sp, err := hooks.DefaultSettingsPath()
				if err != nil {
					return err
				}
				backups := hooks.ListBackups(sp)
				if len(args) == 0 {
					if len(backups) == 0 {
						fmt.Fprintln(cmd.OutOrStdout(), "no backups of", sp)
						return nil
					}
					fmt.Fprintln(cmd.OutOrStdout(), "backups of", sp+":")
					for _, b := range backups {
						ts := "?"
						if fi, err := os.Stat(b); err == nil {
							ts = fi.ModTime().Format(time.RFC3339)
						}
						fmt.Fprintf(cmd.OutOrStdout(), "  %s  (%s)\n", b, ts)
					}
					fmt.Fprintln(cmd.OutOrStdout(), "\nrestore one with: caprock hooks restore <path>")
					return nil
				}
				if err := hooks.Restore(sp, args[0]); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "restored %s from %s\n", sp, args[0])
				return nil
			},
		},
		&cobra.Command{
			Use: "status", Short: "Show which events carry the shim",
			RunE: func(cmd *cobra.Command, _ []string) error {
				dir, err := config.DataDir()
				if err != nil {
					return err
				}
				sp, err := hooks.DefaultSettingsPath()
				if err != nil {
					return err
				}
				st, err := hooks.Inspect(sp, hooks.ShimCommand(dir))
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "settings: %s\nshim:     %s (exists: %v)\ninstalled: %v\nmissing:   %v\n", st.SettingsPath, st.ShimPath, st.ShimExists, st.Installed, st.Missing)
				return nil
			},
		},
	)
	return c
}

// hookCmd is the hidden fallback shim: `caprock hook` behaves exactly like caprock-hook.
func hookCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "hook",
		Hidden: true,
		Short:  "Internal: hook shim (reads a Claude Code hook payload on stdin)",
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) > 0 && args[0] == shim.CursorArg {
				shim.RunCursor(cmd.InOrStdin(), cmd.OutOrStdout())
				return
			}
			if len(args) > 0 && shim.IsBrainArg(args[0]) {
				shim.RunBrain(args[0], cmd.InOrStdin(), cmd.OutOrStdout())
				return
			}
			shim.Run(cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}

// statuslineCmd is Claude Code's `statusLine.command`: it reads the status JSON on
// stdin, prints a one-line status, and best-effort forwards rate-limit windows to
// the daemon. Register in settings.json as `statusLine: {command: "caprock statusline"}`.
func statuslineCmd() *cobra.Command {
	var rich, plain bool
	var width int
	c := &cobra.Command{
		Use:   "statusline",
		Short: "Status line for Claude Code (reads its status JSON on stdin, prints one line)",
		Run: func(cmd *cobra.Command, _ []string) {
			// The counters are on by default; --plain is the way out. --rich
			// is kept as a no-op so the registrations that named it explicitly
			// keep working — a settings.json written by an earlier version
			// must not start failing because a flag went away.
			statusline.RunWith(cmd.InOrStdin(), cmd.OutOrStdout(), statusline.Options{Rich: !plain, Width: width})
		},
	}
	c.Flags().BoolVar(&plain, "plain", false, "omit the session's counters — print only what Claude Code passes in, with no call to the daemon")
	c.Flags().BoolVar(&rich, "rich", false, "no-op; the counters are on by default (kept so existing registrations keep working)")
	_ = c.Flags().MarkHidden("rich")
	c.Flags().IntVar(&width, "width", 0, "width to fit the line into (default: $COLUMNS, else 80)")
	c.AddCommand(
		installStatuslineCmd(),
		&cobra.Command{
			Use:   "uninstall",
			Short: "Remove Caprock's statusLine entry (leaves your own untouched)",
			RunE: func(cmd *cobra.Command, _ []string) error {
				sp, err := hooks.DefaultSettingsPath()
				if err != nil {
					return err
				}
				removed, err := hooks.UninstallStatusline(sp, statuslineCommandStr())
				if err != nil {
					return err
				}
				if removed {
					fmt.Fprintln(cmd.OutOrStdout(), "statusline removed from "+sp)
				} else {
					fmt.Fprintln(cmd.OutOrStdout(), "nothing to remove")
				}
				return nil
			},
		},
	)
	return c
}

// installStatuslineCmd is `caprock statusline install`.
func installStatuslineCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Register `caprock statusline` as Claude Code's statusLine",
		RunE: func(cmd *cobra.Command, _ []string) error {
			sp, err := hooks.DefaultSettingsPath()
			if err != nil {
				return err
			}
			if ours, _, _ := hooks.StatuslineInstalled(sp, statuslineCommandStr()); ours {
				fmt.Fprintln(cmd.OutOrStdout(), "statusline already installed")
				return nil
			}
			return maybeInstallStatusline(cmd, true)
		},
	}
}

// taskRow is the subset of GET /v1/tasks the CLI prints.
type taskRow struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Status    string  `json:"status"`
	Assignee  string  `json:"assignee"`
	CostUSD   float64 `json:"cost_usd"`
	BudgetUSD float64 `json:"budget_usd"`
}

const hiveOffMessage = "the task runner is off — turn it on from the dashboard's Tasks screen, or start the daemon with `caprock up --hive <dir>`"

func tasksCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tasks",
		Short: "List the task board (requires a daemon started with --hive)",
		// `caprock tasks whatever` used to ignore its arguments and print the
		// list — a fake success for a command that does not exist. Cobra's
		// NoArgs turns that into an error naming the real command.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rt, err := runningDaemon()
			if err != nil {
				return err
			}
			resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/v1/tasks", rt.Port))
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusNotImplemented {
				fmt.Fprintln(cmd.OutOrStdout(), hiveOffMessage)
				return nil
			}
			var tasks []taskRow
			body, _ := io.ReadAll(resp.Body)
			_ = json.Unmarshal(body, &tasks)
			if len(tasks) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no tasks")
				return nil
			}
			out := cmd.OutOrStdout()
			// Ids are generated as `t-<unix-millis>-<n>` — 17 characters, against
			// a hard-coded %-14s width that misaligned every single row. Measure
			// the column instead of guessing it.
			w := 2
			for _, t := range tasks {
				if len(t.ID) > w {
					w = len(t.ID)
				}
			}
			for _, t := range tasks {
				assignee := t.Assignee
				if assignee == "" {
					assignee = "-"
				}
				fmt.Fprintf(out, "%-*s %-12s %-10s $%.2f  %s\n", w, t.ID, t.Status, assignee, t.CostUSD, t.Title)
			}
			return nil
		},
	}
}

// taskCmd groups the single-task verbs. `caprock tasks` lists the board; this is
// where you act on one. `caprock task create` existed only as a form in the
// dashboard, so a queue meant for unattended runs could not be filled from a
// script or a terminal.
func taskCmd() *cobra.Command {
	c := &cobra.Command{Use: "task", Short: "Work with a single task on the board"}
	c.AddCommand(taskCreateCmd())
	return c
}

func taskCreateCmd() *cobra.Command {
	var (
		title    string
		budget   float64
		criteria []string
		body     string
	)
	c := &cobra.Command{
		Use:   "create",
		Short: "Add a task to the board (requires a daemon started with --hive)",
		Long: "Add a task to the board.\n\n" +
			"--done-criteria are shell commands. Caprock — not the agent — runs them in\n" +
			"the worker's git worktree when the worker says it is finished, and the task\n" +
			"only reaches `done` when every one of them exits 0. Repeat the flag, or pass\n" +
			"a comma-free list, for more than one command.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(title) == "" {
				return errors.New("--title is required")
			}
			if len(criteria) == 0 {
				// A task with no criteria cannot be verified, and the whole
				// point of the runner is that nothing is done until its checks
				// pass. Refusing here is cheaper than a task parked in
				// needs_you an hour later.
				return errors.New("--done-criteria is required: without a command to run, Caprock cannot verify the task")
			}
			rt, err := runningDaemon()
			if err != nil {
				return err
			}
			payload, err := json.Marshal(map[string]any{
				"title": strings.TrimSpace(title), "budget_usd": budget, "done_criteria": criteria, "body": body,
			})
			if err != nil {
				return err
			}
			resp, err := (&http.Client{Timeout: 5 * time.Second}).Post(
				fmt.Sprintf("http://127.0.0.1:%d/v1/tasks", rt.Port), "application/json", bytes.NewReader(payload))
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			raw, _ := io.ReadAll(resp.Body)
			if resp.StatusCode == http.StatusNotImplemented {
				return errors.New(hiveOffMessage)
			}
			if resp.StatusCode != http.StatusOK {
				var e struct {
					Error string `json:"error"`
				}
				if json.Unmarshal(raw, &e) == nil && e.Error != "" {
					return errors.New(e.Error)
				}
				return fmt.Errorf("create task: %s", resp.Status)
			}
			var detail struct {
				Task taskRow `json:"task"`
			}
			_ = json.Unmarshal(raw, &detail)
			fmt.Fprintf(cmd.OutOrStdout(), "created %s  %s\n", detail.Task.ID, detail.Task.Title)
			fmt.Fprintln(cmd.OutOrStdout(), "It sits in the inbox until you start the orchestrator from the Tasks screen.")
			return nil
		},
	}
	c.Flags().StringVar(&title, "title", "", "what the task is (required)")
	c.Flags().Float64Var(&budget, "budget", 0, "spend ceiling in USD; the task is parked for your approval above it")
	c.Flags().StringArrayVar(&criteria, "done-criteria", nil, "shell command that must exit 0 before the task is done (repeatable, required)")
	c.Flags().StringVar(&body, "body", "", "the brief the worker reads")
	return c
}

// printHive names the queue directory on the startup line. Starting with --hive
// used to print exactly the same line as starting without it, so the one thing a
// user needed to confirm — that unattended running is on, and against which
// directory — was invisible at the only moment they were looking.
func printHive(cmd *cobra.Command, hiveDir string) {
	if hiveDir == "" {
		return
	}
	abs, err := filepath.Abs(hiveDir)
	if err != nil {
		abs = hiveDir
	}
	fmt.Fprintf(cmd.OutOrStdout(), "task runner is on   (hive: %s)\n", abs)
}

// runningDaemon resolves the live daemon's runtime, or explains that there is none.
func runningDaemon() (config.Runtime, error) {
	dir, err := config.DataDir()
	if err != nil {
		return config.Runtime{}, err
	}
	rt, err := config.ReadRuntime(dir)
	if err != nil || !daemonAlive(rt) {
		return config.Runtime{}, errors.New("caprock is not running")
	}
	return rt, nil
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "Print the version",
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "caprock %s (%s/%s)\n", version.Version, runtime.GOOS, runtime.GOARCH)
		},
	}
}

// --- helpers ---

func daemonAlive(rt config.Runtime) bool {
	resp, err := (&http.Client{Timeout: 700 * time.Millisecond}).Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", rt.Port))
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func openBrowser(url string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = hidewin.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	_ = c.Start()
}
