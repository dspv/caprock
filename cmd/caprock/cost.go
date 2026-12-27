package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/config"
)

// The parts of GET /v1/usage the table is made of.
type costRow struct {
	Project   string `json:"project,omitempty"`
	Dir       string `json:"dir,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Title     string `json:"title,omitempty"`
	Agent     string `json:"agent,omitempty"`
	Model     string `json:"model,omitempty"`
	Day       string `json:"day,omitempty"`

	TokensIn       int64   `json:"tokens_in"`
	TokensOut      int64   `json:"tokens_out"`
	CacheWrite     int64   `json:"cache_write"`
	CacheRead      int64   `json:"cache_read"`
	CostUSD        float64 `json:"cost_usd"`
	Sessions       int     `json:"sessions"`
	UnpricedTokens int64   `json:"unpriced_tokens,omitempty"`
	OwnFigure      bool    `json:"own_figure,omitempty"`
}

type costUsage struct {
	By            string    `json:"by"`
	FromMs        int64     `json:"from_ms"`
	RecordsFromMs int64     `json:"records_from_ms"`
	Pricing       string    `json:"pricing_version"`
	Rows          []costRow `json:"rows"`
	Total         costRow   `json:"total"`
}

// costReport is `caprock cost --json`.
type costReport struct {
	By string `json:"by"`
	// From is the first day the figures cover: the range's, or the day
	// Caprock's records start when that is later. Empty with no records.
	From           string    `json:"from,omitempty"`
	RecordsFrom    string    `json:"records_from,omitempty"`
	Note           string    `json:"note"`
	PricingVersion string    `json:"pricing_version,omitempty"`
	ReadingHistory bool      `json:"reading_history,omitempty"`
	Rows           []costRow `json:"rows"`
	Total          costRow   `json:"total"`
}

const costNote = "An estimate at API list prices, not a bill."

// costSessionRows is how many sessions the table shows; the rest are one line,
// so it still adds up. --json has every one.
const costSessionRows = 40

func costCmd() *cobra.Command {
	var (
		by, since, project string
		asJSON             bool
	)
	c := &cobra.Command{
		Use:   "cost",
		Short: "Print tokens and estimated cost per project, session, agent, model, day or pull request",
		Long: "Counts the tokens of every coding agent Caprock reads on this computer and what they come to\n" +
			"at API list prices. Read from the running Caprock, or straight from the agents' session files\n" +
			"when it is not running; nothing leaves the machine.",
		Example: "  caprock cost                              # each project, the last 30 days\n" +
			"  caprock cost --by day --since 7d\n" +
			"  caprock cost --by model --since 2026-12-01\n" +
			"  caprock cost --by session --project shop\n" +
			"  caprock cost --by pr --since 90d\n" +
			"  caprock cost --by agent --since all --json",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ask, reading, done, err := costSource(cmd)
			if err != nil {
				return err
			}
			defer done()
			q := url.Values{"by": {by}, "since": {since}}
			if project != "" {
				q.Set("project", project)
			}
			if by == "pr" {
				return costByPR(cmd.OutOrStdout(), ask, q, reading, asJSON)
			}
			var u costUsage
			if err := ask("/v1/usage?"+q.Encode(), &u); err != nil {
				return err
			}
			rep := newCostReport(u, reading, time.Local)
			if asJSON {
				return printJSON(cmd.OutOrStdout(), rep)
			}
			return writeCost(cmd.OutOrStdout(), rep, project)
		},
	}
	c.Flags().StringVar(&by, "by", "project", "One row for each: project, session, agent, model, day or pr (pull request)")
	c.Flags().StringVar(&since, "since", "30d", "Count from: 7d, 30d, 12h, today, all, or a day like 2026-12-01")
	c.Flags().StringVar(&project, "project", "", "Only this project, by the name this command prints")
	c.Flags().BoolVar(&asJSON, "json", false, "Machine-readable, every row")
	return c
}

func newCostReport(u costUsage, reading bool, loc *time.Location) costReport {
	day := func(ms int64) string { return time.UnixMilli(ms).In(loc).Format("2006-01-02") }
	r := costReport{By: u.By, Note: costNote, PricingVersion: u.Pricing, ReadingHistory: reading, Rows: u.Rows, Total: u.Total}
	if u.RecordsFromMs > 0 {
		r.RecordsFrom = day(u.RecordsFromMs)
		r.From = day(max(u.FromMs, u.RecordsFromMs))
	}
	return r
}

func writeCost(out io.Writer, r costReport, project string) error {
	var b strings.Builder
	if r.ReadingHistory {
		fmt.Fprintf(&b, "%s\n\n", stillReading)
	}
	if len(r.Rows) == 0 {
		costReportEmpty(&b, r.RecordsFrom, project)
		_, err := io.WriteString(out, b.String())
		return err
	}

	heads := []string{strings.ToUpper(r.By)}
	if r.By == "session" {
		heads = []string{"SESSION", "AGENT", "PROJECT"}
	}
	names := len(heads)
	heads = append(heads, "INPUT", "OUTPUT", "CACHE WRITE", "CACHE READ", "COST")
	if r.By == "session" {
		heads = append(heads, "ID")
	}
	table := [][]string{heads}
	row := func(first string, x costRow) []string {
		cells := []string{first}
		if r.By == "session" {
			cells = append(cells, x.Agent, oneLine(x.Project))
		}
		cells = append(cells, commas(x.TokensIn), commas(x.TokensOut), commas(x.CacheWrite), commas(x.CacheRead), costCell(x))
		if r.By == "session" {
			cells = append(cells, x.SessionID)
		}
		return cells
	}
	shown := r.Rows
	if r.By == "session" && len(shown) > costSessionRows {
		shown = shown[:costSessionRows]
	}
	for _, x := range shown {
		table = append(table, row(costName(r.By, x), x))
	}
	if rest := r.Rows[len(shown):]; len(rest) > 0 {
		var sum costRow
		for _, x := range rest {
			sum.TokensIn += x.TokensIn
			sum.TokensOut += x.TokensOut
			sum.CacheWrite += x.CacheWrite
			sum.CacheRead += x.CacheRead
			sum.CostUSD += x.CostUSD
			sum.UnpricedTokens += x.UnpricedTokens
			sum.OwnFigure = sum.OwnFigure || x.OwnFigure
		}
		table = append(table, row(fmt.Sprintf("%s more (--json has them)", commas(int64(len(rest)))), sum))
	}
	if len(r.Rows) > 1 {
		table = append(table, row("Total", r.Total))
	}
	writeColumns(&b, table, names)

	fmt.Fprintf(&b, "\n%s Counted from %s", costNote, r.From)
	if r.RecordsFrom == r.From {
		b.WriteString(", where Caprock's records start.\n")
	} else {
		fmt.Fprintf(&b, "; Caprock's records start %s.\n", r.RecordsFrom)
	}
	if r.Total.OwnFigure {
		b.WriteString("* Includes the agent's own cost figure (OpenCode, Hermes, Cursor), not worked out by Caprock.\n")
	}
	if n := r.Total.UnpricedTokens; n > 0 {
		fmt.Fprintf(&b, "+ %s tokens have no known price and are not in the cost.\n", commas(n))
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// costReportEmpty says why there is nothing to show.
func costReportEmpty(b *strings.Builder, recordsFrom, project string) {
	switch {
	case project != "" && recordsFrom != "":
		fmt.Fprintf(b, "Nothing recorded for %q since then. `caprock cost --since all` lists the projects Caprock knows.\n", project)
	case recordsFrom != "":
		fmt.Fprintf(b, "Nothing recorded since then. Caprock's records start %s.\n", recordsFrom)
	default:
		b.WriteString("Nothing recorded yet. Caprock counts sessions as your agents work.\n")
	}
}

// costCell is a row's cost with its marks: "*" for the agent's own figure,
// "+" for tokens it leaves out, and no dollars at all when it leaves out all.
func costCell(x costRow) string {
	if x.UnpricedTokens > 0 && x.UnpricedTokens == x.TokensIn+x.TokensOut+x.CacheWrite+x.CacheRead {
		return "no price+"
	}
	s := fmtUSD2(x.CostUSD)
	if x.OwnFigure {
		s += "*"
	}
	if x.UnpricedTokens > 0 {
		s += "+"
	}
	return s
}

func costName(by string, x costRow) string {
	var name string
	switch by {
	case "project":
		name = x.Project
		if name == "" {
			name = x.Dir
		}
	case "session":
		name = clip(oneLine(x.Title), 36)
	case "agent":
		name = x.Agent
	case "model":
		name = x.Model
	case "day":
		name = x.Day
	}
	if name = oneLine(name); name == "" {
		return "(no name)"
	}
	return name
}

// writeColumns prints rows as columns two spaces apart: the first `left` and
// a last one with no figures are aligned left, the figures right.
func writeColumns(b *strings.Builder, table [][]string, left int) {
	width := make([]int, len(table[0]))
	for _, cells := range table {
		for i, c := range cells {
			width[i] = max(width[i], utf8.RuneCountInString(c))
		}
	}
	figures := left + 5
	for _, cells := range table {
		var line strings.Builder
		for i, c := range cells {
			if i > 0 {
				line.WriteString("  ")
			}
			pad := strings.Repeat(" ", width[i]-utf8.RuneCountInString(c))
			if i >= left && i < figures {
				line.WriteString(pad + c)
			} else {
				line.WriteString(c + pad)
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
}

// oneLine makes a name safe to print in a row: no line breaks, no control
// characters.
func oneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }), " ")
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func printJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false) // a resume command holds "&&", to be copied as it is
	return enc.Encode(v)
}

// errDaemonOlder is a daemon from before the command that asks it: `brew
// upgrade` replaces the program and leaves the old one running.
var errDaemonOlder = errors.New("the running Caprock is older than this command: restart it (quit and open the app, or `caprock down` and `caprock up`)")

// daemonToAsk is the running daemon, or an error that says how to start one.
func daemonToAsk() (config.Runtime, error) {
	rt, err := runningDaemon()
	if err != nil {
		return rt, errors.New("caprock is not running: open the Caprock app, or start it with `caprock up`")
	}
	return rt, nil
}

// askDaemon is getJSON for an endpoint older daemons do not have, with the
// daemon's own words for a refusal instead of the request it was made with.
func askDaemon(port int, path string, v any) error { return plainRefusal(getJSON(port, path, v)) }

// plainRefusal is an API error in the API's own words.
func plainRefusal(err error) error {
	if err == nil {
		return nil
	}
	_, body, ok := strings.Cut(err.Error(), ": ")
	if !ok || !strings.HasPrefix(err.Error(), "GET ") {
		return err
	}
	var refusal struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(body), &refusal) == nil && refusal.Error != "" {
		if strings.HasPrefix(refusal.Error, "no such endpoint") {
			return errDaemonOlder
		}
		return errors.New(refusal.Error)
	}
	return err
}
