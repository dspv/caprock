package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/cost"
	"github.com/dspv/caprock/internal/export"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/internal/version"
	"github.com/dspv/caprock/teamapi"
	"github.com/spf13/cobra"
)

// teamCmd is Caprock Teams on the laptop (ADR-120). It is the only way in:
// no screen, setting or banner of Teams exists until `caprock team join` has
// run, and every line it prints says Teams.
func teamCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "team",
		Short: "Teams: join this computer to your team's Caprock Teams server",
		Long: "Caprock Teams — for teams that run their own Caprock Teams server.\n\n" +
			"Nothing here runs until you join. Once joined, this computer sends that\n" +
			"server usage counters per session and hour (agent, model, tokens, cost,\n" +
			"re-reads, commit hashes, loops by tool name) with the repository, branch,\n" +
			"folder name and Git email, and the numbers of merged pull requests, which\n" +
			"cloud agent opened one, and the tags that hold those commits —\n" +
			"never prompts, replies, tool input or output, commands, files or commit\n" +
			"messages. `caprock team preview` prints exactly what the next report sends.\n\n" +
			"One thing with words in it can go, and only when you send it yourself: a\n" +
			"2nd Brain memory you propose to the team, after you saw its whole text.",
		RunE: func(cmd *cobra.Command, _ []string) error { return teamStatus(cmd.OutOrStdout()) },
	}
	cmd.AddCommand(teamJoinCmd(), teamPreviewCmd(), teamStatusCmd(), teamSetCmd(), teamExcludeCmd(), teamIncludeCmd(), teamRulesCmd(), teamMemoriesCmd(), teamProposeCmd(), teamLeaveCmd())
	return cmd
}

func teamSecret(dir string) secret.Store {
	return secret.Default(dir, team.SecretItem, secret.UserHome(context.Background()))
}

// teamBatch builds the next report from the database, read-only — the same
// function the daemon sends with.
func teamBatch(ctx context.Context, dir string, st team.State) (team.Batch, error) {
	path := config.DBPath(dir)
	if _, err := os.Stat(path); err != nil {
		return team.Batch{}, nil // no database yet: nothing to send
	}
	db, err := export.OpenReadOnly(path)
	if err != nil {
		return team.Batch{}, err
	}
	defer db.Close()
	tb, err := cost.Load(config.PricingPath(dir))
	if err != nil {
		return team.Batch{}, err
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return team.Batch{}, err
	}
	return team.Build(ctx, db, team.Params{Table: tb, Git: team.RealGit(), LoopK: cfg.LoopK,
		LoopWindow: time.Duration(cfg.LoopTMinutes) * time.Minute, Now: time.Now()}, st)
}

// reading is where Caprock stands with this computer's sessions.
type reading int

const (
	readDone    reading = iota // every agent's sessions were read
	readStopped                // no daemon runs; the database is what an earlier one left
	readNever                  // no daemon runs, and none ever read anything
	readGoing                  // a daemon is reading them now
	readFailed                 // a daemon runs and its reader stopped with an error
	readUnknown                // a daemon runs and does not say
)

// readingNow asks the daemon, when one runs. A first read cut short by
// stopping the daemon leaves no mark: that is readStopped, as is one done.
func readingNow(dir string) reading {
	_, err := os.Stat(config.DBPath(dir))
	noDB := errors.Is(err, os.ErrNotExist)
	rt, err := config.ReadRuntime(dir)
	if err != nil || !daemonAlive(rt) {
		if noDB {
			return readNever
		}
		return readStopped
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/v1/status", rt.Port))
	if err != nil {
		return readUnknown
	}
	defer resp.Body.Close()
	var st struct {
		Ingest *struct {
			BackfillDone bool `json:"backfill_done"`
		} `json:"ingest"`
		// Every agent's reader; a daemon older than the field omits it, and
		// then only Claude Code's is known.
		ReadingHistory bool   `json:"reading_history"`
		IngestError    string `json:"ingest_error"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&st) != nil {
		return readUnknown
	}
	claude := st.Ingest == nil || st.Ingest.BackfillDone
	switch {
	case !claude && st.IngestError != "":
		return readFailed
	case noDB || !claude || st.ReadingHistory:
		return readGoing
	}
	return readDone
}

// sessionsUnread reports whether Caprock has not finished reading this
// computer's sessions, so a preview built from the database would leave out
// what the first report will hold.
func sessionsUnread(dir string) bool {
	r := readingNow(dir)
	return r != readDone && r != readStopped
}

// How join waits for the first read, and how it asks for and starts a daemon.
// Variables so a test neither waits, needs a terminal nor starts a process.
var (
	joinPoll  = time.Second
	joinLimit = 10 * time.Minute
	joinAsk   = confirm
	joinStart = startForJoin
)

// joinUnknownMax is how many times in a row a running daemon may fail to say
// where it stands before join stops waiting for it.
const joinUnknownMax = 5

// startForJoin starts Caprock as `caprock up` does, without opening a browser
// and without its questions about Claude Code's settings.
func startForJoin(cmd *cobra.Command, dir string) error {
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	_ = config.RemoveRuntime(dir) // stale file from a crashed run
	if err := detach(cmd, dir, cfg, true, false, "", ""); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Claude Code sessions show here a little later until its hooks are in: caprock hooks install")
	return nil
}

// awaitRead waits until this computer's sessions are read, first offering to
// start Caprock when it does not run, and reports whether they are. It sends
// nothing. A daemon that stops while it waits left part of a read: that is
// not one to preview.
func awaitRead(cmd *cobra.Command, dir string) bool {
	out := cmd.OutOrStdout()
	if readingNow(dir) == readNever {
		if !joinAsk(cmd, "Caprock is not running on this computer yet, so it cannot show what would be sent.\n"+
			"Starting it sends nothing to your team. Start it now? [Y/n] ") {
			return false
		}
		if err := joinStart(cmd, dir); err != nil {
			fmt.Fprintln(out, err)
			return false
		}
	}
	const line = "Reading this computer's sessions…"
	live := isTerminal(out)
	start, said, unknown := time.Now(), false, 0
	done := func(ok bool) bool {
		if said && live {
			fmt.Fprintln(out)
		}
		return ok
	}
	for {
		switch readingNow(dir) {
		case readDone:
			return done(true)
		case readNever, readStopped, readFailed:
			return done(false)
		case readUnknown:
			if unknown++; unknown >= joinUnknownMax {
				return done(false)
			}
		case readGoing:
			unknown = 0
			if live {
				fmt.Fprintf(out, "\r%s %s", line, time.Since(start).Round(time.Second))
			} else if !said {
				fmt.Fprintln(out, line)
			}
			said = true
		}
		if time.Since(start) >= joinLimit {
			return done(false)
		}
		select {
		case <-cmd.Context().Done():
			return done(false)
		case <-time.After(joinPoll):
		}
	}
}

const unread = "Caprock has not read this computer's sessions yet, so it cannot show what would be sent."

const unreadNext = "Open Caprock (or run `caprock up`), give it a few minutes to read them, then run the same line again."

// summarize says in words what a batch holds.
func summarize(w io.Writer, b team.Batch) {
	if len(b.Buckets) == 0 {
		fmt.Fprintln(w, "  Nothing new to send.")
	} else {
		sessions := map[string]bool{}
		repos := map[string]bool{}
		var first, last int64
		var usd float64
		for i, bk := range b.Buckets {
			sessions[bk.SessionID] = true
			if bk.Repo != "" {
				repos[bk.Repo] = true
			}
			if i == 0 || bk.Hour < first {
				first = bk.Hour
			}
			if bk.Hour > last {
				last = bk.Hour
			}
			usd += bk.CostUSD
		}
		fmt.Fprintf(w, "  %d hourly buckets from %d sessions in %d repositories, %s to %s, $%.2f at list price.\n",
			len(b.Buckets), len(sessions), len(repos),
			time.Unix(first, 0).Format("2006-01-02"), time.Unix(last, 0).Format("2006-01-02"), usd)
		var names []string
		for r := range repos {
			names = append(names, r)
		}
		sort.Strings(names)
		for _, r := range names {
			fmt.Fprintf(w, "    %s\n", r)
		}
	}
	if b.Skipped.Personal > 0 {
		fmt.Fprintf(w, "  Left out: %d sessions in folders labelled Personal.\n", b.Skipped.Personal)
	}
	if b.Skipped.Excluded > 0 {
		fmt.Fprintf(w, "  Left out: %d sessions in repositories or folders you excluded.\n", b.Skipped.Excluded)
	}
}

const teamNever = "Never sent: prompts, replies, tool input or output, commands, files, commit messages."

func teamJoinCmd() *cobra.Command {
	var token, caFile, sameAs string
	var noReport, noReceive, hideEmail, hideBranch, hideDir, yes bool
	var exclude []string
	cmd := &cobra.Command{
		Use:   "join <server-address>",
		Short: "Teams: join this computer to a Caprock Teams server",
		Long: "Join this computer to the Caprock Teams server your team runs. The\n" +
			"address and token come from your team's admin; a join link\n" +
			"(https://teams.example.com/#<token>) carries both.\n\n" +
			"The first computer you join makes a random person code (no name or email\n" +
			"in it). Join your other computers with --same-as <code>, or add\n" +
			"&person=<code> to the join link, and the server counts them as one person.\n\n" +
			"Before anything is sent, this shows what the first report would hold\n" +
			"and asks. The first report reaches back five weeks. On a computer where\n" +
			"Caprock is new, it offers to start it and waits, up to ten minutes, until\n" +
			"it has read the sessions there. With --yes it neither shows nor waits: it\n" +
			"joins and says so.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			out := cmd.OutOrStdout()
			raw, linkToken, linkPerson, err := team.ParseJoinLink(args[0])
			if err != nil {
				return err
			}
			if token == "" {
				token = linkToken
			}
			if sameAs != "" {
				if err := team.CheckPersonCode(sameAs); err != nil {
					return err
				}
				if linkPerson != "" && linkPerson != sameAs {
					return errors.New("teams: the join link and --same-as name two different person codes; give one")
				}
			} else {
				sameAs = linkPerson
			}
			dir, err := config.EnsureDataDir()
			if err != nil {
				return err
			}
			if old, err := team.Load(dir); err == nil {
				return fmt.Errorf("teams: this computer already joined %s (%s); run `caprock team leave` first", old.Team, old.Server)
			}
			c, err := team.NewClient(raw, caFile, "")
			if errors.Is(err, team.ErrPlainHTTP) {
				return withJoinHelp(err)
			}
			if err != nil {
				return err
			}
			hello, err := c.Hello(ctx)
			if err != nil {
				return withJoinHelp(reachErr(c.Base, caFile, err))
			}
			if hello.Product != "caprock-teams" || !team.Speaks(hello, teamapi.FeatureUsage) {
				return withJoinHelp(fmt.Errorf("teams: %s is not a Caprock Teams server this version can report to (contract %d)", c.Base, teamapi.Major))
			}
			if token == "" {
				fmt.Fprint(out, "Team token: ")
				line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				token = strings.TrimSpace(line)
			}
			if token == "" {
				return errors.New("teams: a team token is needed; ask your team's admin")
			}

			// The person code: the one another of this developer's computers
			// already has (--same-as or the link), else a new one, made here.
			person := sameAs
			if person == "" {
				person = team.NewPersonCode()
			}
			st := team.State{
				Server: c.Base, Team: hello.Team, MachineID: team.NewMachineID(), Person: person, CAFile: caFile,
				Report: !noReport, Receive: !noReceive,
				HideEmail: hideEmail, HideBranch: hideBranch, HideDir: hideDir, Exclude: exclude,
			}
			fmt.Fprintf(out, "Teams: joining %q at %s.\n\n", hello.Team, c.Base)
			if st.Report {
				unreadStill := sessionsUnread(dir)
				if unreadStill && !yes {
					unreadStill = !awaitRead(cmd, dir)
				}
				if unreadStill {
					// --yes asked for no preview: a script joining new
					// computers goes on, and is told what was not shown.
					if !yes {
						return errors.New("teams: not joined, nothing was sent. " + unread + "\n" +
							unreadNext + "\n" +
							"To join without reporting, add --no-report")
					}
					fmt.Fprintln(out, unread)
					fmt.Fprintln(out, "The first report will reach back five weeks. Once Caprock runs: caprock team preview")
				} else {
					b, err := teamBatch(ctx, dir, st)
					if err != nil {
						return err
					}
					fmt.Fprintln(out, "The first report would send:")
					summarize(out, b)
				}
				fmt.Fprintln(out, "  Per bucket: agent, model, tokens, cost, re-reads, commit hashes, loops by tool name, repository, branch, folder name, Git email.")
				fmt.Fprintln(out, "  Per repository: merged pull request numbers and tags that hold those commits (numbers, hashes, times; no titles).")
				fmt.Fprintln(out, "  "+teamNever)
				fmt.Fprintln(out, "  See every byte: caprock team preview")
			} else {
				fmt.Fprintln(out, "Reporting: off. Nothing will be sent until you turn it on.")
			}
			if sameAs != "" {
				fmt.Fprintf(out, "Joining as the same person as your other computer (person code %s).\n", st.Person)
			} else {
				fmt.Fprintln(out, "Joining also sends a random person code made here (no name or email in it); your other computers join with it.")
			}
			if st.Receive {
				fmt.Fprintln(out, "\nThis team's rules will be given to agents here at session start, in the repositories\neach names (list them: caprock team rules), and they find its approved memories when\nthey search 2nd Brain (caprock team memories). Turn both off: caprock team set receive off.")
			}
			if !yes {
				fmt.Fprint(out, "\nJoin and start reporting? [y/N] ")
				line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
					fmt.Fprintln(out, "Not joined. Nothing was sent.")
					return nil
				}
			}
			resp, err := c.Enrol(ctx, teamapi.EnrolRequest{Token: token, MachineID: st.MachineID, Person: st.Person, Status: team.StatusOf(st, version.Version)})
			if err != nil {
				return withJoinHelp(fmt.Errorf("teams: the server refused to enrol this computer: %w", err))
			}
			if resp.Team != "" {
				st.Team = resp.Team
			}
			st.JoinedAt = time.Now().UnixMilli()
			if err := teamSecret(dir).Set(ctx, resp.MachineSecret); err != nil {
				return err
			}
			if err := team.Save(dir, st); err != nil {
				return err
			}
			if reloadDaemon() {
				fmt.Fprintf(out, "Teams: joined %q. Caprock starts reporting within a minute.\n", st.Team)
			} else {
				fmt.Fprintf(out, "Teams: joined %q. Caprock reports once it runs (caprock up).\n", st.Team)
			}
			fmt.Fprintf(out, "Another of your computers joins as you with: caprock team join --same-as %s %s\n", st.Person, st.Server)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&token, "token", "", "the team token (asked for when not given)")
	f.StringVar(&sameAs, "same-as", "", "the person code another of your computers shows in `caprock team status`, so the server counts both as you")
	f.StringVar(&caFile, "ca-file", "", "a PEM file with your company's CA, for a server on an internal certificate")
	f.BoolVar(&noReport, "no-report", false, "join without sending usage reports")
	f.BoolVar(&noReceive, "no-receive", false, "join without taking team rules and memories")
	f.BoolVar(&hideEmail, "hide-email", false, "leave the Git email out")
	f.BoolVar(&hideBranch, "hide-branch", false, "send branch names hashed")
	f.BoolVar(&hideDir, "hide-dir", false, "send folder names hashed")
	f.StringArrayVar(&exclude, "exclude", nil, "a repository URL or folder never reported (repeatable)")
	f.BoolVar(&yes, "yes", false, "do not ask before joining")
	return cmd
}

// joinHelp ends a join that failed on the way to the server: where to read
// what joining needs, and whom to write to. It names no server, link or token.
const joinHelp = "What a join needs: https://caprock.dev/teams/join/?ref=join-help " +
	"(Still stuck? Write to the developer at hi@caprock.dev, subject \"Caprock join question\"; " +
	"leave your join link out, it holds your team's token)."

// withJoinHelp puts that line after the error and any hint it carries.
func withJoinHelp(err error) error { return fmt.Errorf("%w\n%s", err, joinHelp) }

// reachErr is join's error when the server did not answer. A certificate
// this computer does not trust — a server behind Caddy's or a company's own
// CA — gets one more line naming --ca-file, the flag that fixes it (seen
// 2026-12-02 installing Teams behind Caddy's local CA).
func reachErr(base, caFile string, err error) error {
	var verify *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &verify) && !errors.As(err, &unknown) {
		return fmt.Errorf("teams: could not reach %s: %w", base, err)
	}
	hint := "If your company uses its own certificate authority, add --ca-file <its PEM file>."
	if caFile != "" {
		hint = fmt.Sprintf("%s does not vouch for this server's certificate: give --ca-file the PEM of the authority that signed it.", caFile)
	}
	return fmt.Errorf("teams: could not reach %s: %w\n%s", base, err, hint)
}

func teamPreviewCmd() *cobra.Command {
	var last bool
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "Teams: print exactly what the next report sends",
		Long: "Print the next report this computer would send its Caprock Teams server,\n" +
			"as the JSON that goes over the wire (indented here for reading). With\n" +
			"--last, the last report the server accepted. Before Caprock has read\n" +
			"this computer's sessions, the next report is not yet what will be\n" +
			"sent, and it says so.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := config.DataDir()
			if err != nil {
				return err
			}
			st, err := team.Load(dir)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if last {
				b, err := os.ReadFile(dir + string(os.PathSeparator) + team.LastSentFile)
				if errors.Is(err, os.ErrNotExist) {
					fmt.Fprintln(cmd.ErrOrStderr(), "Teams: nothing has been sent yet.")
					return nil
				}
				if err != nil {
					return err
				}
				_, err = out.Write(b)
				return err
			}
			b, err := teamBatch(cmd.Context(), dir, st)
			if err != nil {
				return err
			}
			pages := team.Pages(st, b, version.Version)
			if pages == nil {
				pages = []teamapi.UsageReport{}
			}
			enc := json.NewEncoder(out)
			enc.SetIndent("", "  ")
			if err := enc.Encode(pages); err != nil {
				return err
			}
			// Before the sessions are read an empty report says nothing about
			// what will be sent, so the words are join's.
			if sessionsUnread(dir) {
				fmt.Fprintln(cmd.ErrOrStderr(), unread+"\n"+unreadNext)
			} else {
				summarize(cmd.ErrOrStderr(), b)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&last, "last", false, "show the last report the server accepted")
	return cmd
}

func teamStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Teams: which server this computer reports to, and how it went",
		RunE:  func(cmd *cobra.Command, _ []string) error { return teamStatus(cmd.OutOrStdout()) },
	}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func teamStatus(out io.Writer) error {
	dir, err := config.DataDir()
	if err != nil {
		return err
	}
	st, err := team.Load(dir)
	if errors.Is(err, team.ErrNotEnrolled) {
		fmt.Fprintln(out, "Teams: this computer has not joined a Caprock Teams server. Nothing of Teams runs.")
		fmt.Fprintln(out, "To join: caprock team join <server-address>")
		fmt.Fprintln(out, "No server yet? Run your own, free for up to 5 developers: https://caprock.dev/teams/?ref=team-cli")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Teams: %s at %s\n", st.Team, st.Server)
	fmt.Fprintf(out, "  Joined:     %s\n", time.UnixMilli(st.JoinedAt).Format("2006-01-02 15:04"))
	fmt.Fprintf(out, "  Report:     %s\n", onOff(st.Report))
	fmt.Fprintf(out, "  Receive:    %s\n", onOff(st.Receive))
	if rs, err := team.LoadRules(dir); err == nil && st.Receive {
		fmt.Fprintf(out, "  Rules:      %d\n", len(rs.Rules))
	}
	if ms, err := team.LoadMemories(dir); err == nil && st.Receive && ms.Version != "" {
		fmt.Fprintf(out, "  Memories:   %d\n", len(team.CurrentMemories(ms.Memories)))
	}
	fmt.Fprintf(out, "  Hidden:     email %s, branch %s, folder %s\n", onOff(st.HideEmail), onOff(st.HideBranch), onOff(st.HideDir))
	for _, e := range st.Exclude {
		fmt.Fprintf(out, "  Excluded:   %s\n", e)
	}
	if st.LastSent > 0 {
		fmt.Fprintf(out, "  Last sent:  %s\n", time.UnixMilli(st.LastSent).Format("2006-01-02 15:04"))
	} else {
		fmt.Fprintln(out, "  Last sent:  never")
	}
	if st.LastErr != "" {
		fmt.Fprintf(out, "  Last error: %s\n", st.LastErr)
	}
	if st.Person != "" {
		fmt.Fprintf(out, "  Person:     %s (shared by your computers; no name or email in it)\n", st.Person)
		fmt.Fprintln(out, "\nTo join another of your computers as the same person:")
		fmt.Fprintf(out, "  caprock team join --same-as %s %s\n", st.Person, st.Server)
		fmt.Fprintf(out, "  or add &person=%s to your team's join link (%s/#<token>&person=%s)\n", st.Person, st.Server, st.Person)
	}
	return nil
}

func updateTeam(fn func(*team.State) error) error {
	dir, err := config.DataDir()
	if err != nil {
		return err
	}
	st, err := team.Load(dir)
	if err != nil {
		return err
	}
	if err := fn(&st); err != nil {
		return err
	}
	return team.Save(dir, st)
}

func teamSetCmd() *cobra.Command {
	keys := []string{"report", "receive", "hide-email", "hide-branch", "hide-dir"}
	return &cobra.Command{
		Use:   "set <" + strings.Join(keys, "|") + "> <on|off>",
		Short: "Teams: turn a switch on or off",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			var v bool
			switch args[1] {
			case "on":
				v = true
			case "off":
			default:
				return fmt.Errorf("teams: %q is not on or off", args[1])
			}
			if !slices.Contains(keys, args[0]) {
				return fmt.Errorf("teams: no switch %q (one of %s)", args[0], strings.Join(keys, ", "))
			}
			err := updateTeam(func(s *team.State) error {
				switch args[0] {
				case "report":
					s.Report = v
				case "receive":
					s.Receive = v
				case "hide-email":
					s.HideEmail = v
				case "hide-branch":
					s.HideBranch = v
				case "hide-dir":
					s.HideDir = v
				}
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Teams: %s %s. It applies from the next report; one already sent is not changed.\n", args[0], args[1])
			return nil
		},
	}
}

func teamExcludeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "exclude <repository-url-or-folder>",
		Short: "Teams: never report a repository or folder",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			err := updateTeam(func(s *team.State) error {
				if !slices.Contains(s.Exclude, args[0]) {
					s.Exclude = append(s.Exclude, args[0])
				}
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Teams: %s will not be reported from the next report on.\n", args[0])
			return nil
		},
	}
}

func teamIncludeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "include <repository-url-or-folder>",
		Short: "Teams: report a repository or folder you excluded",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			err := updateTeam(func(s *team.State) error {
				s.Exclude = slices.DeleteFunc(s.Exclude, func(e string) bool { return e == args[0] })
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Teams: %s is reported again from the next report on.\n", args[0])
			return nil
		},
	}
}

func teamLeaveCmd() *cobra.Command {
	var keepServer bool
	cmd := &cobra.Command{
		Use:   "leave",
		Short: "Teams: stop reporting, forget the server, ask it to delete this computer's data",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			out := cmd.OutOrStdout()
			dir, err := config.DataDir()
			if err != nil {
				return err
			}
			st, err := team.Load(dir)
			if err != nil {
				return err
			}
			serverErr, err := team.Leave(ctx, dir, teamSecret(dir), keepServer, nil)
			if err != nil {
				return err
			}
			switch {
			case keepServer:
			case serverErr != nil:
				fmt.Fprintf(out, "Teams: the server could not be asked to delete this computer's data (%v).\nAsk your team's admin to remove it.\n", serverErr)
			default:
				fmt.Fprintln(out, "Teams: the server deleted this computer's data.")
			}
			reloadDaemon()
			fmt.Fprintf(out, "Teams: left %q. Nothing of Teams runs on this computer now.\n", st.Team)
			return nil
		},
	}
	cmd.Flags().BoolVar(&keepServer, "keep-server-data", false, "leave without asking the server to delete this computer's data")
	return cmd
}

// reloadDaemon tells a running daemon that the enrolment changed, so it
// starts or stops reporting without a restart. It reports whether a daemon
// answered; with none running, the next start reads team.json anyway.
func reloadDaemon() bool {
	dir, err := config.DataDir()
	if err != nil {
		return false
	}
	rt, err := config.ReadRuntime(dir)
	if err != nil || !daemonAlive(rt) {
		return false
	}
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1/team/reload", rt.Port), nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func teamRulesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rules",
		Short: "Teams: the rules your team's admin set, as agents on this computer are given them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			dir, err := config.DataDir()
			if err != nil {
				return err
			}
			st, err := team.Load(dir)
			if errors.Is(err, team.ErrNotEnrolled) {
				fmt.Fprintln(out, "Teams: this computer has not joined a Caprock Teams server.")
				return nil
			}
			if err != nil {
				return err
			}
			if !st.Receive {
				fmt.Fprintln(out, "Team rules are off on this computer. Turn them on: caprock team set receive on")
				return nil
			}
			rs, err := team.LoadRules(dir)
			if err != nil {
				return err
			}
			if len(rs.Rules) == 0 {
				fmt.Fprintf(out, "%s has sent no rules yet.\n", st.Team)
				return nil
			}
			fmt.Fprintf(out, "%d rules from %s, taken %s:\n", len(rs.Rules), st.Team, time.UnixMilli(rs.FetchedAt).Format("2006-01-02 15:04"))
			for _, r := range rs.Rules {
				scope := "every repository"
				if len(r.Repos) > 0 {
					scope = strings.Join(r.Repos, ", ")
				}
				fmt.Fprintf(out, "\n%s (%s)\n  %s\n", r.Title, scope, strings.ReplaceAll(r.Text, "\n", "\n  "))
			}
			return nil
		},
	}
	cmd.AddCommand(teamRulesImportCmd())
	return cmd
}
