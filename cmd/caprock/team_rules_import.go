package main

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/team"
)

func teamRulesImportCmd() *cobra.Command {
	var pick string
	var everywhere bool
	cmd := &cobra.Command{
		Use:   "import [folder]",
		Short: "Teams: propose rules from a repository's CLAUDE.md, AGENTS.md and the like",
		Long: "Reads the agents' instructions files at the root of the repository you are in\n" +
			"(AGENTS.md, CLAUDE.md, GEMINI.md, .cursor/rules, .cursorrules,\n" +
			".github/copilot-instructions.md), splits them into rules and shows each in full.\n" +
			"The ones you pick go to your team's server as proposals; a maintainer there\n" +
			"approves, edits or rejects each. Nothing is sent before you pick, and your files\n" +
			"stay as they are.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := os.Getwd()
			if len(args) == 1 {
				dir, err = filepath.Abs(args[0])
			}
			if err != nil {
				return err
			}
			rt, err := teamDaemon()
			if err != nil {
				return err
			}
			var d team.RuleDrafts
			if err := daemonJSONWait(rt, http.MethodGet, "/v1/team/rule-drafts?dir="+url.QueryEscape(dir), nil, &d, 40*time.Second); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(d.Drafts) == 0 {
				fmt.Fprintln(out, "No instructions files with rules in this repository.")
				return nil
			}
			about := d.Repo
			if about == "" || everywhere {
				about = "every repository"
			}
			var ids []string // by the number shown, from 1
			for _, r := range d.Drafts {
				n := "  -"
				if r.Skip == "" {
					ids = append(ids, r.ID)
					n = fmt.Sprintf("%3d", len(ids))
				}
				fmt.Fprintf(out, "%s  %s  (%s)\n", n, orUntitled(r.Title), r.File)
				if r.Skip != "" {
					fmt.Fprintf(out, "     Left out: %s.\n\n", r.Skip)
					continue
				}
				fmt.Fprintf(out, "     %s\n\n", strings.ReplaceAll(r.Text, "\n", "\n     "))
			}
			if len(ids) == 0 {
				fmt.Fprintln(out, "None of them can be proposed.")
				return nil
			}
			if pick == "" {
				fmt.Fprintf(out, "The ones you pick go to %s at %s as proposals, about %s.\nWhich? (1,3-5 or all; Enter for none) ", d.Team, d.Server, about)
				line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				pick = strings.TrimSpace(line)
			}
			chosen, err := pickIDs(pick, ids)
			if err != nil {
				return err
			}
			if len(chosen) == 0 {
				fmt.Fprintln(out, "Nothing sent.")
				return nil
			}
			body := map[string]any{"dir": dir, "ids": chosen, "everywhere": everywhere}
			if err := daemonJSONWait(rt, http.MethodPost, "/v1/team/rule-drafts", body, nil, 3*time.Minute); err != nil {
				return err
			}
			fmt.Fprintf(out, "Proposed %d. caprock team memories shows what became of them.\n", len(chosen))
			return nil
		},
	}
	cmd.Flags().StringVar(&pick, "pick", "", "propose these without asking: 1,3-5 or all")
	cmd.Flags().BoolVar(&everywhere, "everywhere", false, "for every repository, not only this one")
	return cmd
}

func orUntitled(s string) string {
	if s == "" {
		return "(no title)"
	}
	return s
}

// pickIDs reads "1,3-5" or "all" against the numbers shown.
func pickIDs(s string, ids []string) ([]string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "", "none":
		return nil, nil
	case "all":
		return ids, nil
	}
	on := make([]bool, len(ids))
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		a, b, ranged := strings.Cut(f, "-")
		from, err := strconv.Atoi(a)
		to := from
		if err == nil && ranged {
			to, err = strconv.Atoi(b)
		}
		if err != nil || from < 1 || to > len(ids) || from > to {
			return nil, errors.New(f + " is not one of the numbers shown")
		}
		for i := from; i <= to; i++ {
			on[i-1] = true
		}
	}
	var out []string
	for i, id := range ids {
		if on[i] {
			out = append(out, id)
		}
	}
	return out, nil
}
