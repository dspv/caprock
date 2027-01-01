package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/export"
	"github.com/dspv/caprock/internal/team"
)

// exportTeamLine follows a sessions export on the terminal (sayExportTeamLine);
// `ref=cli-export` is its only attribution (rule 4: nothing is counted or sent).
const exportTeamLine = "This export is from this computer's Caprock only. " +
	"A whole team in one table, on a server you run, free for up to 5 developers: " +
	"https://caprock.dev/teams/?ref=cli-export#pricing"

// isTerminal reports whether a person reads what is written to w. A variable
// so a test can stand in for the terminal it does not have.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

// sayExportTeamLine reports whether exportTeamLine is said after an export
// that succeeded: sessions of every agent, a row or more, a person at
// standard error, the data gone elsewhere (a file, a pipe), and a computer
// known not to be in a Teams server. A state that cannot be read says nothing.
func sayExportTeamLine(cmd *cobra.Command, o export.Options, rows int64, toFile bool, dataDir string) bool {
	if o.Table != "sessions" || o.Agent != "" || rows < 1 {
		return false
	}
	if !isTerminal(cmd.ErrOrStderr()) || (!toFile && isTerminal(cmd.OutOrStdout())) {
		return false
	}
	_, err := team.Load(dataDir)
	return errors.Is(err, team.ErrNotEnrolled)
}

func exportCmd() *cobra.Command {
	var (
		format  string
		since   string
		agent   string
		outPath string
		payload bool
	)
	c := &cobra.Command{
		Use:   "export [events|sessions]",
		Short: "Write the normalized record out as TSV, CSV or JSON lines",
		Long: "Every agent Caprock reads — Claude Code, Codex, OpenCode, Gemini CLI, DeepSeek, Antigravity — " +
			"lands in the same tables. This writes one of them out with a stable column set " +
			"(docs/schema.md): events (one row per turn, tool call or lifecycle event) or " +
			"sessions. It reads the database read-only, so it works with the daemon stopped.",
		Example: "  caprock export --since 30d > events.tsv\n" +
			"  caprock export sessions --format csv --out sessions.csv\n" +
			"  caprock export --agent codex --format jsonl --payload",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: export.Tables,
		RunE: func(cmd *cobra.Command, args []string) error {
			o := export.Options{Table: "events", Format: format, Agent: agent, Payload: payload}
			if len(args) == 1 {
				o.Table = args[0]
			}
			t, err := export.ParseSince(since, time.Now())
			if err != nil {
				return err
			}
			o.Since = t

			dir, err := config.DataDir()
			if err != nil {
				return err
			}
			path := config.DBPath(dir)
			if _, err := os.Stat(path); err != nil {
				return fmt.Errorf("no Caprock database at %s — run `caprock up` once first", path)
			}
			db, err := export.OpenReadOnly(path)
			if err != nil {
				return err
			}
			defer db.Close()

			w := cmd.OutOrStdout()
			var f *os.File
			if outPath != "" && outPath != "-" {
				// 0600: the export carries what the agents did, which is the
				// owner's business — the same mode the database itself has.
				f, err = os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
				if err != nil {
					return err
				}
				w = f
			}
			bw := bufio.NewWriterSize(w, 1<<16)
			n, err := export.Write(cmd.Context(), db, bw, o)
			if ferr := bw.Flush(); err == nil {
				err = ferr
			}
			if f != nil {
				if cerr := f.Close(); err == nil {
					err = cerr
				}
			}
			if err != nil {
				return err
			}
			if f != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d %s rows → %s\n", n, o.Table, outPath)
			}
			if sayExportTeamLine(cmd, o, n, f != nil, dir) {
				fmt.Fprintln(cmd.ErrOrStderr(), exportTeamLine)
			}
			return nil
		},
	}
	c.Flags().StringVar(&format, "format", "tsv", "Output format: "+strings.Join(export.Formats, ", "))
	c.Flags().StringVar(&since, "since", "", "Only rows from this point: 30d, 12h or a date like 2026-09-01")
	c.Flags().StringVar(&agent, "agent", "", "Only one agent: "+strings.Join(export.Agents, ", "))
	c.Flags().StringVar(&outPath, "out", "", "Write to this file (mode 0600) instead of stdout")
	c.Flags().BoolVar(&payload, "payload", false, "Events as jsonl only: include each event's raw source payload (prompts, replies, tool output)")
	return c
}
