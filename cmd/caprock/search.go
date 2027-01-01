package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// searchHit is one reply of GET /v1/search.
type searchHit struct {
	SessionID string `json:"session_id"`
	Ts        int64  `json:"ts"`
	Agent     string `json:"agent"`
	Project   string `json:"project"`
	Title     string `json:"title"`
	Line      string `json:"line"`
	MatchedIn string `json:"matched_in"`
	Resume    string `json:"resume"`
	NoResume  string `json:"no_resume"`
}

// searchJSON is one reply of `caprock search --json`.
type searchJSON struct {
	Time      string `json:"time"` // RFC 3339, local
	Agent     string `json:"agent"`
	Project   string `json:"project"`
	SessionID string `json:"session_id"`
	Title     string `json:"title,omitempty"`
	Line      string `json:"line"`
	MatchedIn string `json:"matched_in"` // reply or question
	Resume    string `json:"resume,omitempty"`
	NoResume  string `json:"no_resume,omitempty"`
}

func searchCmd() *cobra.Command {
	var (
		agent, project, since string
		limit                 int
		asJSON                bool
	)
	c := &cobra.Command{
		Use:   `search "words"`,
		Short: "Find the session where an agent said something, and the command that resumes it",
		Long: "Searches what your coding agents wrote, in every project and every agent Caprock reads on this\n" +
			"computer, newest first — the search of the app's Memory screen. A reply is found by its own words\n" +
			"or by those of the question it answers. Read from the running Caprock; nothing leaves the machine.",
		Example: "  caprock search \"rate limit\"\n" +
			"  caprock search \"SSO redirect\" --project shop --since 30d\n" +
			"  caprock search migration --agent codex --limit 5\n" +
			"  caprock search \"flaky test\" --json",
		Args: func(_ *cobra.Command, args []string) error {
			if strings.TrimSpace(strings.Join(args, " ")) == "" {
				return errors.New(`say what to look for: caprock search "words"`)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := daemonToAsk()
			if err != nil {
				return err
			}
			words := strings.Join(args, " ")
			q := url.Values{"q": {words}, "limit": {strconv.Itoa(limit)}}
			for k, v := range map[string]string{"agent": agent, "project": project, "since": since} {
				if v != "" {
					q.Set(k, v)
				}
			}
			reading := readingHistory(rt.Port) // before the search, as caprock cost asks it
			var hits []searchHit
			if err := askDaemon(rt.Port, "/v1/search?"+q.Encode(), &hits); err != nil {
				return err
			}
			if asJSON {
				rows := make([]searchJSON, 0, len(hits))
				for _, h := range hits {
					rows = append(rows, searchJSON{
						Time: time.UnixMilli(h.Ts).Format(time.RFC3339), Agent: h.Agent, Project: h.Project,
						SessionID: h.SessionID, Title: h.Title, Line: h.Line, MatchedIn: h.MatchedIn,
						Resume: h.Resume, NoResume: h.NoResume,
					})
				}
				return printJSON(cmd.OutOrStdout(), rows)
			}
			return writeSearch(cmd.OutOrStdout(), hits, words, limit, reading, time.Local)
		},
	}
	c.Flags().StringVar(&agent, "agent", "", "Only one agent: claude, codex, opencode, gemini, deepseek, antigravity, grok, hermes or cursor")
	c.Flags().StringVar(&project, "project", "", "Only this project, by the name this command prints")
	c.Flags().StringVar(&since, "since", "", "Only from this point: 7d, 30d, 12h, today, or a day like 2026-12-01")
	c.Flags().IntVar(&limit, "limit", 20, "The most replies to show, up to 200")
	c.Flags().BoolVar(&asJSON, "json", false, "Machine-readable, one entry for each reply")
	return c
}

// writeSearch prints the replies under the session each is from, sessions in
// the order of their newest one, so a session that said it five times is one
// resume command and not five.
func writeSearch(out io.Writer, hits []searchHit, words string, limit int, reading bool, loc *time.Location) error {
	var b strings.Builder
	if reading {
		fmt.Fprintf(&b, "%s\n\n", stillReading)
	}
	if len(hits) == 0 {
		fmt.Fprintf(&b, "Nothing found for %q.\n", words)
	}
	var order []string
	bySession := map[string][]searchHit{}
	for _, h := range hits {
		if _, ok := bySession[h.SessionID]; !ok {
			order = append(order, h.SessionID)
		}
		bySession[h.SessionID] = append(bySession[h.SessionID], h)
	}
	for i, id := range order {
		if i > 0 {
			b.WriteByte('\n')
		}
		found := bySession[id]
		h := found[0]
		head := []string{h.Agent}
		for _, s := range []string{oneLine(h.Project), clip(oneLine(h.Title), 60)} {
			if s != "" {
				head = append(head, s)
			}
		}
		fmt.Fprintf(&b, "%s\n", strings.Join(head, " · "))
		for _, h := range found {
			line := h.Line
			if h.MatchedIn == "question" {
				line = "(answers your question) " + line
			}
			fmt.Fprintf(&b, "  %s  %s\n", time.UnixMilli(h.Ts).In(loc).Format("2006-01-02 15:04"), line)
		}
		fmt.Fprintf(&b, "  session  %s\n", id)
		if h.Resume != "" {
			fmt.Fprintf(&b, "  resume   %s\n", h.Resume)
		} else if h.NoResume != "" {
			fmt.Fprintf(&b, "  resume   not possible: %s\n", h.NoResume)
		}
	}
	if len(hits) == limit {
		fmt.Fprintf(&b, "\nThe newest %s. --limit shows more; --project, --agent and --since narrow it.\n", commas(int64(limit)))
	}
	_, err := io.WriteString(out, b.String())
	return err
}
