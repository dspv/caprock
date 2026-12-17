package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/joinplan"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/userenv"
)

// Join keys from a terminal (ADR-108).
//
//   - `caprock join <key>` on the new computer: the key made on the computer
//     the user works on. It turns access from anywhere on here, lets that one
//     computer in, and says what it did and what is next. A key made with a
//     plan (ADR-108 amended 2026-12-10) then sets this computer up from the
//     other one: it waits, printing each step as it ends, and ends with
//     "Done. You can close this window; the rest is on the main computer."
//   - `caprock machines key` on the computer the user works on: makes a key
//     and prints the command to run on the new one, for a machine reached
//     over SSH.

func joinCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "join [key]",
		Short: "Link this computer to the one you work on, with the key it shows",
		Long: "Run this on the new computer with the key from Settings → Computers → Connect a computer → Advanced → Add with a key\n" +
			"on the computer you work on (or `caprock machines key` there). With no key, it reads one\n" +
			"from standard input, so the key stays out of your shell history.\n\n" +
			"It turns on access from anywhere here, and lets that one computer start and watch\n" +
			"agents here, as a pasted link and Allow do. The key works once, for 15 minutes, and\n" +
			"carries no secrets.\n\n" +
			"A key made with what this computer needs ticked (tools, your Git and GitHub sign-ins,\n" +
			"Claude Code's bypass warning, repositories) then has the other computer set this one up:\n" +
			"this command waits and prints each step as it ends.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := ""
			if len(args) == 1 {
				key = args[0]
			} else {
				fmt.Fprint(cmd.ErrOrStderr(), "Paste the key: ")
				line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if err != nil && !errors.Is(err, io.EOF) {
					return err
				}
				key = strings.TrimSpace(line)
			}
			if key == "" {
				return errors.New("no key: run `caprock join <key>` with the key the other computer shows")
			}
			// Text that is no key is refused here, before "Joining…" says a
			// relay is being reached: nothing is switched on for it.
			if _, err := remote.ParseJoinKey(key); err != nil {
				return fmt.Errorf("could not join: %w", err)
			}
			out := cmd.OutOrStdout()
			rt, err := waitForDaemon(out, daemonStartWait)
			if err != nil {
				return errors.New("caprock is not running here: start it (open the app, or `caprock up`), then run this again")
			}
			fmt.Fprintln(out, "Joining… (this computer reaches its relay, then the other computer links back; up to a minute)")
			var res api.JoinResult
			if err := daemonJSONWait(rt, http.MethodPost, "/v1/join", map[string]string{"key": key}, &res, 150*time.Second); err != nil {
				return fmt.Errorf("could not join: %w", err)
			}
			printJoined(out, res)
			if len(res.Steps) == 0 {
				return nil
			}
			followSetup(out, controllerName(res), res.Steps, func() (joinplan.Progress, error) {
				var p joinplan.Progress
				err := daemonJSON(rt, http.MethodGet, "/v1/join/progress", nil, &p)
				return p, err
			}, func() { time.Sleep(setupPoll) }, setupQuiet, time.Now)
			return nil
		},
	}
}

// daemonStartWait is how long `caprock join` waits for Caprock to come up
// here: the one-line install opens the app, whose daemon starts a moment
// after the line moves on to `caprock join`.
const daemonStartWait = 90 * time.Second

// waitForDaemon is runningDaemon, waiting up to wait for one to start.
func waitForDaemon(out io.Writer, wait time.Duration) (config.Runtime, error) {
	rt, err := runningDaemon()
	if err == nil {
		return rt, nil
	}
	fmt.Fprintln(out, "Waiting for Caprock to start here…")
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		time.Sleep(time.Second)
		if rt, err = runningDaemon(); err == nil {
			return rt, nil
		}
	}
	return rt, err
}

// How `caprock join` follows a setup: how often it reads, and how long it
// waits with no step changing before it stops waiting (the setup goes on;
// the other computer's page shows it).
const (
	setupPoll  = time.Second
	setupQuiet = 30 * time.Minute
)

func controllerName(res api.JoinResult) string {
	if res.ControllerName != "" {
		return res.ControllerName
	}
	return "the other computer"
}

// followSetup prints a setup another computer drives here, one line per
// step as each ends, then what to do about the PATH and the closing line.
// read is GET /v1/join/progress; quiet bounds a wait with no change.
func followSetup(out io.Writer, main string, steps []joinplan.Step, read func() (joinplan.Progress, error), sleep func(), quiet time.Duration, now func() time.Time) {
	fmt.Fprintf(out, "\nSetting this computer up from %s, as you chose there (%d steps). Watch it there too.\n", main, len(steps))
	printed := map[string]bool{}
	sig, changed := "", now()
	var last joinplan.Progress
	for {
		p, err := read()
		if err == nil && len(p.Steps) > 0 {
			last = p
			var b strings.Builder
			for _, s := range p.Steps {
				b.WriteString(s.ID + "=" + s.State + ";")
				if s.Final() && !printed[s.ID] {
					printed[s.ID] = true
					fmt.Fprintln(out, setupLine(s))
				}
			}
			if b.String() != sig {
				sig, changed = b.String(), now()
			}
			if p.Done {
				break
			}
		}
		if now().Sub(changed) > quiet {
			fmt.Fprintf(out, "\nNo word from %s for %s. It may still be working: its page for this computer shows where it is.\n", main, quiet)
			fmt.Fprintln(out, "You can close this window; the rest is on the main computer.")
			return
		}
		sleep()
	}
	// What a step installed is on the user's PATH for programs started from
	// now on; this process and Caprock here read it again, a shell already
	// open cannot be changed from outside.
	userenv.RefreshOwnPath()
	installed, failed := false, 0
	for _, s := range last.Steps {
		if s.Kind == joinplan.KindTool && s.State == joinplan.OK && s.Detail != "Already installed." {
			installed = true
		}
		if s.State == joinplan.Failed {
			failed++
		}
	}
	fmt.Fprintln(out)
	if installed {
		fmt.Fprintln(out, "The tools installed are on your PATH for every terminal you open from now on. This window")
		fmt.Fprintln(out, "was opened before them, so it does not see them: open a new one to use them here.")
	}
	if failed > 0 {
		fmt.Fprintf(out, "%d step(s) did not finish: %s's page for this computer says why.\n", failed, main)
	}
	fmt.Fprintln(out, "Done. You can close this window; the rest is on the main computer.")
}

// setupLine is one step's line: a mark, its label, and what it did — the
// last line a tool printed when it printed several (git's "fatal: …"), cut
// to fit a terminal.
func setupLine(s joinplan.Step) string {
	mark := "[ok]"
	switch s.State {
	case joinplan.Failed:
		mark = "[failed]"
	case joinplan.Skipped:
		mark = "[skipped]"
	}
	l := "  " + mark + " " + s.Label
	detail := ""
	for _, line := range strings.Split(s.Detail, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			detail = t
		}
	}
	if r := []rune(detail); len(r) > 160 {
		detail = string(r[:159]) + "…"
	}
	if detail != "" {
		l += ": " + strings.TrimSuffix(detail, ".")
	}
	return l
}

// printJoined says what a join did and what is next, plainly.
func printJoined(out io.Writer, res api.JoinResult) {
	main := res.ControllerName
	if main == "" {
		main = "the other computer"
	}
	fmt.Fprintf(out, "\nJoined. %s can now start and watch agents on this computer (%s).\n\n", main, res.Name)
	fmt.Fprintln(out, "What this did here:")
	if res.TurnedOnRemote {
		fmt.Fprintf(out, "  - turned on access from anywhere, through %s (end-to-end encrypted: the relay sees that\n    the two computers talk, never what)\n", res.Relay)
	} else {
		fmt.Fprintf(out, "  - access from anywhere was already on, through %s\n", res.Relay)
	}
	fmt.Fprintf(out, "  - allowed %s as a computer that controls this one, and no other\n", main)
	fmt.Fprintln(out, "  - no secret or token came with the key")
	if len(res.Steps) > 0 {
		fmt.Fprintf(out, "\nTo undo the link: `caprock machines revoke %s` here, or Disconnect in Settings → Computers.\n", shellQuote(main))
		return
	}
	fmt.Fprintln(out, "  - nothing was installed")
	fmt.Fprintln(out, "\nNext, on "+main+":")
	fmt.Fprintln(out, "  - its page for this computer lists what is still missing here (Git, agents, sign-ins);")
	fmt.Fprintln(out, "    each step runs here when you click it there")
	fmt.Fprintln(out, "  - Send secrets on that page copies the keys you tick to this computer")
	fmt.Fprintln(out, "  - or, here: `caprock setup` lists the same steps")
	fmt.Fprintf(out, "\nTo undo: `caprock machines revoke %s` here, or Disconnect in Settings → Computers.\n", shellQuote(main))
}

// machinesKeyCmd is `caprock machines key`: a join key, printed.
func machinesKeyCmd() *cobra.Command {
	var plan joinplan.Plan
	c := &cobra.Command{
		Use:   "key",
		Short: "Make a one-time key that links a new computer to this one (`caprock join <key>` there)",
		Long: "Makes a join key: it works once, for 15 minutes, and lets the computer that uses it be\n" +
			"reached from this one, as a pasted link and Allow do. While it is open this computer waits\n" +
			"for it at its relay (Settings → Use on your phone names it); only end-to-end ciphertext\n" +
			"passes through. The key is printed here once and kept nowhere.\n\n" +
			"With --tool, --sign-ins, --terminal, --cloud, --repo or --accept-bypass the key also carries what the new\n" +
			"computer needs, and this computer sets it up once it has joined: tools for that user only\n" +
			"(no administrator prompt on Windows), your Git name and email and GitHub/GitLab sign-ins\n" +
			"through the end-to-end encrypted link, Claude Code's bypass warning accepted, repositories\n" +
			"cloned. --accept-bypass is your own acceptance of that warning, given here: sessions there\n" +
			"in Bypass then run commands without asking.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rt, err := runningDaemon()
			if err != nil {
				return err
			}
			var body any
			if !plan.Empty() {
				body = plan
			}
			var k peers.NewJoinKey
			if err := daemonJSON(rt, http.MethodPost, "/v1/machines/join-key", body, &k); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			left := time.Until(time.UnixMilli(k.ExpiresAt)).Round(time.Minute)
			fmt.Fprintf(out, "On the new computer, run (works once, for %s):\n\n  caprock join %s\n\n", left, k.Key)
			fmt.Fprintf(out, "On a Windows PC without Caprock, one PowerShell line installs it and joins:\n\n  %s\n\n", windowsJoinLine(k.Key))
			if k.Setup {
				fmt.Fprintln(out, "Once it has joined, this computer sets it up as you chose; `caprock machines` lists it.")
			}
			fmt.Fprintln(out, "Caprock not installed there yet? Install it first:")
			for _, l := range installLines {
				fmt.Fprintf(out, "  %-8s %s\n", l[0]+":", l[1])
			}
			fmt.Fprintln(out, "then open the app and paste the key in Settings → Computers → Advanced → Join with a key.")
			fmt.Fprintln(out, "\nOnce it has joined, `caprock machines` lists it here.")
			return nil
		},
	}
	c.Flags().StringSliceVar(&plan.Tools, "tool", nil, "install there, for that user only: git, node, gh, python (repeat, or comma-separated)")
	c.Flags().BoolVar(&plan.SignIns, "sign-ins", false, "bring your Git name and email and GitHub/GitLab sign-ins there, and make an SSH key there")
	c.Flags().BoolVar(&plan.AcceptBypass, "accept-bypass", false, "I accept Claude Code's bypass warning there: sessions in Bypass run commands without asking")
	c.Flags().StringArrayVar(&plan.Repos, "repo", nil, "clone this repository there, into its default clone folder (repeat)")
	c.Flags().BoolVar(&plan.Terminal, "terminal", false, "bring this terminal there: Oh My Zsh and its plugins and themes, shell dotfiles (lines that look like secrets left out), Nerd Fonts, iTerm2 and its settings")
	c.Flags().StringSliceVar(&plan.Cloud, "cloud", nil, "bring these cloud CLIs' profile files there: aws, hcloud, wrangler (repeat, or comma-separated)")
	return c
}

// windowsJoinLine is the one PowerShell line for a Windows PC without
// Caprock: the site's installer (which installs the app for this user and
// opens it), then `caprock join` by the path that installer puts the daemon
// at, so it needs no PATH change and no second window.
func windowsJoinLine(key string) string {
	return `irm https://caprock.dev/win.ps1 | iex; & "$env:LOCALAPPDATA\Caprock\caprock.exe" join ` + key
}

// machinesServerScriptCmd is `caprock machines server-script`: New server's
// setup script, for a laptop reached over SSH (ADR-109).
func machinesServerScriptCmd() *cobra.Command {
	var sshKey bool
	c := &cobra.Command{
		Use:   "server-script",
		Short: "Print the setup script for a new server: paste it as the server's user data, or run it there as root",
		Long: "Makes a join key for a server (it works once, for 60 minutes) and prints the setup script with it\n" +
			"inside, to standard output, so `caprock machines server-script > caprock-setup.sh` saves it. Paste it\n" +
			"whole as the new server's user data (Hetzner Cloud: Cloud config; DigitalOcean: User data; any\n" +
			"provider that runs cloud-init), or run it once as root over SSH. It installs Caprock at this\n" +
			"computer's version, checked against that release's checksums read from GitHub now, and joins this\n" +
			"computer. Keep Caprock running and online here until the server joins.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rt, err := runningDaemon()
			if err != nil {
				return err
			}
			var s api.ServerScript
			if err := daemonJSONWait(rt, http.MethodPost, "/v1/machines/server-script", api.ServerScriptRequest{SSHKey: sshKey}, &s, 45*time.Second); err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), s.Script)
			check := "signature and SHA-256"
			if !s.Signed {
				check = "SHA-256 only (this release's Linux archives are not signed)"
			}
			left := time.Until(time.UnixMilli(s.ExpiresAt)).Round(time.Minute)
			e := cmd.ErrOrStderr()
			fmt.Fprintf(e, "\nThe script installs Caprock %s, checked by %s.\n", s.Version, check)
			fmt.Fprintf(e, "The key in it works once, for %s. Keep Caprock running and online here until the server joins;\n", left)
			fmt.Fprintln(e, "`caprock machines` lists it once it has.")
			return nil
		},
	}
	c.Flags().BoolVar(&sshKey, "ssh-key", false, "you gave the provider an SSH key, or will run the script over SSH: SSH stays on, keys only (without it, SSH is stopped on the server)")
	return c
}

// installLines are the install commands the site's button and
// docs/install-agent.md show, per system.
var installLines = [][2]string{
	{"macOS", "curl -fsSL https://caprock.dev/mac.sh | sh"},
	{"Windows", "irm https://caprock.dev/win.ps1 | iex"},
	{"Linux", "curl -fsSL https://caprock.dev/linux.sh | sh"},
}
