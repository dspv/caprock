package main

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// `caprock cost --by pr`: what the Pipeline shows for each pull request, in a
// table of its own, since a pull request has a title and a state and its cost
// is not bounded by the range.

// prCostRow is one row of GET /v1/usage?by=pr.
type prCostRow struct {
	Repo       string   `json:"repo"`
	Number     int      `json:"number"`
	URL        string   `json:"url"`
	Title      string   `json:"title,omitempty"`
	State      string   `json:"state,omitempty"`
	At         int64    `json:"at"`
	Agents     []string `json:"agents"`
	TokensIn   int64    `json:"tokens_in"`
	TokensOut  int64    `json:"tokens_out"`
	CacheWrite int64    `json:"cache_write"`
	CacheRead  int64    `json:"cache_read"`
	CostUSD    float64  `json:"cost_usd"`
	Sessions   int      `json:"sessions"`
	OwnFigure  bool     `json:"own_figure,omitempty"`
	CloudAgent string   `json:"cloud_agent,omitempty"`
}

type prCostUsage struct {
	By              string      `json:"by"`
	FromMs          int64       `json:"from_ms"`
	RecordsFromMs   int64       `json:"records_from_ms"`
	Pricing         string      `json:"pricing_version"`
	Rows            []prCostRow `json:"rows"`
	Total           costRow     `json:"total"`
	NoPR            costRow     `json:"no_pr"`
	GitHubConnected bool        `json:"github_connected"`
	Reading         bool        `json:"reading"`
}

// prCostReport is `caprock cost --by pr --json`.
type prCostReport struct {
	By              string      `json:"by"`
	From            string      `json:"from,omitempty"`
	RecordsFrom     string      `json:"records_from,omitempty"`
	Note            string      `json:"note"`
	PricingVersion  string      `json:"pricing_version,omitempty"`
	ReadingHistory  bool        `json:"reading_history,omitempty"`
	GitHubConnected bool        `json:"github_connected"`
	ReadingGitHub   bool        `json:"reading_github,omitempty"`
	Rows            []prCostRow `json:"rows"`
	// Total is everything the agents cost in the range, NoPR the part by
	// sessions that worked on no pull request. The rows add up to neither.
	Total costRow `json:"total"`
	NoPR  costRow `json:"no_pr"`
}

const prCostNote = costNote + " A pull request's cost is all the agent work recorded for it, from before the range too."

func costByPR(out io.Writer, port int, q url.Values, reading, asJSON bool) error {
	var u prCostUsage
	if err := askDaemon(port, "/v1/usage?"+q.Encode(), &u); err != nil {
		if strings.HasPrefix(err.Error(), `by "pr"`) { // a daemon from before pull requests
			return errDaemonOlder
		}
		return err
	}
	base := newCostReport(costUsage{By: u.By, FromMs: u.FromMs, RecordsFromMs: u.RecordsFromMs}, reading, time.Local)
	r := prCostReport{By: u.By, From: base.From, RecordsFrom: base.RecordsFrom, Note: prCostNote, PricingVersion: u.Pricing, ReadingHistory: reading,
		GitHubConnected: u.GitHubConnected, ReadingGitHub: u.Reading, Rows: u.Rows, Total: u.Total, NoPR: u.NoPR}
	if asJSON {
		return printJSON(out, r)
	}
	return writePRCost(out, r, q.Get("project"), time.Local)
}

func writePRCost(out io.Writer, r prCostReport, project string, loc *time.Location) error {
	var b strings.Builder
	if r.ReadingHistory {
		fmt.Fprintf(&b, "%s\n\n", stillReading)
	}
	if r.ReadingGitHub {
		b.WriteString("Caprock is still reading these repositories' pull requests from GitHub. Ask again in a minute for all of them.\n\n")
	}
	if len(r.Rows) == 0 && r.Total == (costRow{}) {
		costReportEmpty(&b, r.RecordsFrom, project)
		_, err := io.WriteString(out, b.String())
		return err
	}

	table := [][]string{{"PULL REQUEST", "TITLE", "STATE", "COST"}}
	var own bool
	var rest costRow
	for i, x := range r.Rows {
		own = own || x.OwnFigure
		if i >= costSessionRows {
			rest.CostUSD += x.CostUSD
			rest.OwnFigure = rest.OwnFigure || x.OwnFigure
			continue
		}
		table = append(table, []string{prName(x), clip(oneLine(x.Title), 48), prState(x, loc),
			costCell(costRow{CostUSD: x.CostUSD, OwnFigure: x.OwnFigure, TokensIn: 1})})
	}
	if n := len(r.Rows) - costSessionRows; n > 0 {
		table = append(table, []string{commas(int64(n)) + " more", "(--json has them)", "", costCell(rest)})
	}
	// No total of the rows: a pull request's cost is not bounded by the range,
	// and the period's own figures, which do add up, are said below.
	table = append(table, []string{"No pull request", "sessions linked to none", "", costCell(r.NoPR)})
	writeColumns(&b, table, 3)

	b.WriteString("\n")
	if len(r.Rows) == 0 {
		fmt.Fprintf(&b, "No pull request with agent work recorded was merged, closed or active since %s.\n", r.From)
	} else {
		fmt.Fprintf(&b, "Pull requests merged, closed or active since %s, each with all the agent work recorded for it", r.From)
		if r.From != r.RecordsFrom {
			b.WriteString(", from before that day too")
		}
		b.WriteString(".\n")
	}
	fmt.Fprintf(&b, "Since %s agents cost %s in all: %s in sessions linked to a pull request, %s in the rest.\n%s\n",
		r.From, fmtUSD2(r.Total.CostUSD), fmtUSD2(max(0, r.Total.CostUSD-r.NoPR.CostUSD)), fmtUSD2(r.NoPR.CostUSD), costNote)
	if !r.GitHubConnected {
		b.WriteString("GitHub is not connected, so a pull request is known here when an agent opened, pushed to or merged it, or GitHub was read before.\n")
	}
	if own || r.NoPR.OwnFigure {
		b.WriteString("* Includes the agent's own cost figure (OpenCode, Hermes, Cursor), not worked out by Caprock.\n")
	}
	if n := r.Total.UnpricedTokens; n > 0 {
		fmt.Fprintf(&b, "+ %s tokens in the range have no known price and are in no cost here.\n", commas(n))
	}
	var cloud []string
	for i, x := range r.Rows {
		if x.CloudAgent != "" && i < costSessionRows {
			cloud = append(cloud, prName(x))
		}
	}
	if len(cloud) > 0 {
		fmt.Fprintf(&b, "A cloud agent opened %s: what it spent there is not included.\n", strings.Join(cloud, ", "))
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// prName is a pull request as its host writes it: owner/name#12, or
// group/name!12 on GitLab.
func prName(x prCostRow) string {
	mark := "#"
	if strings.Contains(x.URL, "/merge_requests/") {
		mark = "!"
	}
	return fmt.Sprintf("%s%s%d", oneLine(x.Repo), mark, x.Number)
}

// prState is a pull request's state, with the day it was merged or closed.
func prState(x prCostRow, loc *time.Location) string {
	switch x.State {
	case "merged", "closed":
		return x.State + " " + time.UnixMilli(x.At).In(loc).Format("2006-01-02")
	case "open":
		return "open"
	}
	return "not known"
}
