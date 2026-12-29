package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// teamDaemon is the running daemon of a computer in a team; proposing goes
// through it, so the dashboard and the command line are one path.
func teamDaemon() (config.Runtime, error) {
	dir, err := config.DataDir()
	if err != nil {
		return config.Runtime{}, err
	}
	if !team.Enrolled(dir) {
		return config.Runtime{}, errors.New("this computer has not joined a Caprock Teams server")
	}
	rt, err := config.ReadRuntime(dir)
	if err != nil || !daemonAlive(rt) {
		return config.Runtime{}, errors.New("the daemon is not running; start it with: caprock up")
	}
	return rt, nil
}

func teamMemoriesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "memories",
		Short: "Teams: what your team decided and found out, as agents on this computer find it, and what you proposed",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rt, err := teamDaemon()
			if err != nil {
				return err
			}
			var v team.Shared
			if err := daemonJSON(rt, http.MethodGet, "/v1/team/memories", nil, &v); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch {
			case !v.Receive:
				fmt.Fprintln(out, "Team memories are off on this computer. Turn them on: caprock team set receive on")
			case len(v.Memories) == 0:
				fmt.Fprintf(out, "%s has no memories yet. Propose one of yours: caprock team propose <memory id>\n", v.Team)
			default:
				fmt.Fprintf(out, "%d from %s:\n", len(v.Memories), v.Team)
			}
			for _, m := range v.Memories {
				scope := "every repository"
				if len(m.Repos) > 0 {
					scope = strings.Join(m.Repos, ", ")
				}
				fmt.Fprintf(out, "\n%s (%s, %s)\n  %s\n", m.Title, m.Kind, scope, strings.ReplaceAll(m.Text, "\n", "\n  "))
			}
			if len(v.Proposals) > 0 {
				fmt.Fprintln(out, "\nYou proposed:")
				for _, p := range v.Proposals {
					line := p.State
					if p.State == teamapi.ProposalPending {
						line = "waiting"
					}
					if p.Reason != "" {
						line += ": " + p.Reason
					}
					fmt.Fprintf(out, "  %s  %s (%s)\n", time.UnixMilli(p.SentAt).Format("2006-01-02"), p.Title, line)
				}
			}
			return nil
		},
	}
}

func teamProposeCmd() *cobra.Command {
	var yes, everywhere bool
	cmd := &cobra.Command{
		Use:   "propose <memory id>",
		Short: "Teams: propose one 2nd Brain memory to your team, after showing exactly what is sent",
		Long: "Shows the memory's kind, title and text and the repository it is about, and\n" +
			"sends them to your team's server when you say yes. A maintainer there approves,\n" +
			"edits or rejects it. Your own memory stays as it is either way.\n\n" +
			"The id is the number agents know a memory by.\n" +
			"To edit the text first, open the memory in Caprock and press Propose to team.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(strings.TrimPrefix(args[0], "#"), 10, 64)
			if err != nil || id <= 0 {
				return errors.New("the memory's id is a number")
			}
			rt, err := teamDaemon()
			if err != nil {
				return err
			}
			var d team.Draft
			if err := daemonJSONWait(rt, http.MethodGet, "/v1/team/proposal?memory="+strconv.FormatInt(id, 10), nil, &d, 40*time.Second); err != nil {
				return err
			}
			if everywhere {
				d.Repo = ""
			}
			about := d.Repo
			if about == "" {
				about = "every repository"
			}
			out := cmd.OutOrStdout()
			in := team.Proposing{Memory: id, Kind: d.Kind, Title: d.Title, Text: d.Text, Everywhere: everywhere}
			// The user's own agent reads it beside the team's; without one, or
			// past the daily limit, it goes without this.
			var v team.Rivals
			if err := daemonJSONWait(rt, http.MethodPost, "/v1/team/proposal/compare", in, &v, 3*time.Minute); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Not compared with the team's memories: %v\n", err)
			}
			fmt.Fprintf(out, "This goes to %s at %s, and nothing else:\n\n  Kind:   %s\n  About:  %s\n  Title:  %s\n  Text:   %s\n\n",
				d.Team, d.Server, d.Kind, about, d.Title, strings.ReplaceAll(d.Text, "\n", "\n          "))
			for _, f := range v.Found {
				switch f.Class {
				case team.Contradicts:
					in.Conflicts = append(in.Conflicts, teamapi.Conflict{Memory: f.Memory, Reason: f.Reason})
					fmt.Fprintf(out, "  Contradicts the team's “%s”: %s\n  (this line goes with it)\n\n", f.Title, f.Reason)
				default:
					fmt.Fprintf(out, "  The team has “%s” on the same matter. To replace it, propose this one in Caprock.\n\n", f.Title)
				}
			}
			if !yes && !askNo(cmd, "Propose it? [y/N] ") {
				fmt.Fprintln(out, "Not sent.")
				return nil
			}
			if err := daemonJSONWait(rt, http.MethodPost, "/v1/team/proposals", in, nil, 40*time.Second); err != nil {
				return err
			}
			fmt.Fprintln(out, "Proposed. caprock team memories shows what became of it.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "do not ask")
	cmd.Flags().BoolVar(&everywhere, "everywhere", false, "about every repository, not only its own")
	return cmd
}
