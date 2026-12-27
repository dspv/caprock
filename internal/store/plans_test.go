package store

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

const (
	// plansDir holds one file per statement, named by planFile, so two pull
	// requests that each add a query add two files and never touch the same
	// one (a single file broke three PRs on 2026-12-01).
	plansDir = "testdata/query-plans"
	// envPlansFrom names the directory a `go test ./...` run recorded into
	// (EnvPlanLog); envPlansUpdate rewrites the golden files from it.
	envPlansFrom   = "CAPROCK_PLANS_FROM"
	envPlansUpdate = "CAPROCK_PLANS_UPDATE"
)

// scanAllowed is every caller whose statement may read every row of events,
// and why.
var scanAllowed = map[string]string{
	"store.eventBreakdown": "the storage measurement sizes every row, once, on request",
	"store.CountEvents":    "the status figure counts every event, and its callers cache it",
	"store.readGhPosts":    "the year card's results with no recorded call: the covering tool.post index alone, 2 MB of a 305 MB database, no row but the ones it finds",
	"store.scanEventParts": "a range's first read: past seekSessionsWithin the whole index is cheaper than a seek per session, and PartsCache then reads only the sessions that moved",
	"store.countBySession": "the first count, then kept per session by EventCounter",
}

// Every statement the test suite runs outside test files keeps its plan in
// its own file under testdata/query-plans/, and none reads all of events unless scanAllowed
// says why. With no ANALYZE statistics, SQLite plans the same on an empty
// database as on a user's, so a lost index shows here (#675, #676).
func TestQueryPlans(t *testing.T) {
	dir := os.Getenv(envPlansFrom)
	if dir == "" {
		t.Skip("make plans records the statements first")
	}
	stmts, err := readPlanLogs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(stmts) < 100 {
		t.Fatalf("only %d statements recorded in %s", len(stmts), dir)
	}
	ctx := context.Background()
	st, err := Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	// The tables migration 0073's move reads exist only while it runs; the
	// temporary one lives on a single connection.
	st.DB().SetMaxOpenConns(1)
	for _, q := range []string{
		`CREATE TABLE events_legacy (id INTEGER PRIMARY KEY, ts INTEGER NOT NULL, session_id TEXT NOT NULL,
			source TEXT NOT NULL, kind TEXT NOT NULL, tool TEXT, payload TEXT NOT NULL, tokens_in INTEGER,
			tokens_out INTEGER, cache_read INTEGER, cache_write INTEGER, cost_usd REAL, key TEXT, model TEXT,
			cache_write_1h INTEGER, agent_id TEXT, msg_id TEXT, touch_dir TEXT, tool_bytes INTEGER NOT NULL DEFAULT 0,
			internal INTEGER NOT NULL DEFAULT 0, inner_tool TEXT)`,
		`CREATE UNIQUE INDEX idx_events_session_key ON events_legacy(session_id, key) WHERE key IS NOT NULL`,
		`CREATE TEMP TABLE events_moving AS SELECT * FROM events_legacy WHERE false`,
	} {
		if _, err := st.DB().ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	got := map[string]string{} // file name -> contents
	queryOf := map[string]string{}
	for _, s := range stmts {
		name := planFile(s.query)
		if other, ok := queryOf[name]; ok {
			t.Fatalf("two statements share the plan file %s; lengthen planFile's hash:\n  %s\n  %s", name, other, s.query)
		}
		queryOf[name] = s.query
		plan, err := explain(ctx, st, s)
		var b strings.Builder
		fmt.Fprintf(&b, "%s%s\n%s\n", callersPrefix, strings.Join(s.callers, ", "), s.query)
		if err != nil {
			fmt.Fprintf(&b, "    (not explained: %v)\n", err)
		} else {
			b.WriteString(plan)
		}
		got[name] = b.String()
		for _, line := range strings.Split(plan, "\n") {
			if scansEvents(strings.TrimSpace(line), s.query) && !slices.ContainsFunc(s.callers, isScanAllowed) {
				t.Errorf("reads every row of events: %s\n  %s\n  called from %s", strings.TrimSpace(line), s.query, strings.Join(s.callers, ", "))
			}
		}
	}

	have, err := readPlanFiles(plansDir)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(envPlansUpdate) != "" {
		if err := writePlanFiles(plansDir, got, have); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, d := range planDiff(have, got) {
		t.Error(d)
	}
}

// callersPrefix starts a plan file's first line, which names the callers. It
// is kept current by `make plans` but not compared: a new caller of the same
// statement moves no plan.
const callersPrefix = "-- callers: "

// planFile names a statement's golden file: its verb and first table, for a
// reader, and a hash of the whole statement, so the name stays put whoever
// calls it and two statements never share one.
func planFile(query string) string {
	verb, _, _ := strings.Cut(query, " ")
	parts := []string{strings.ToLower(nonWord.ReplaceAllString(verb, ""))}
	if m := planTable.FindStringSubmatch(query); m != nil {
		parts = append(parts, strings.ToLower(m[1]))
	}
	sum := sha256.Sum256([]byte(query))
	parts = append(parts, hex.EncodeToString(sum[:])[:12])
	return strings.Join(parts, "-") + ".txt"
}

var (
	planTable = regexp.MustCompile(`(?i)\b(?:FROM|INTO|UPDATE)\s+([a-z_][a-z0-9_]*)`)
	nonWord   = regexp.MustCompile(`[^A-Za-z]`)
)

// readPlanFiles reads every golden file in dir, by name.
func readPlanFiles(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".txt" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		// A Windows checkout may turn the newlines into CRLF.
		out[e.Name()] = strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	return out, nil
}

// writePlanFiles writes each file whose contents changed and deletes each one
// no statement names any more.
func writePlanFiles(dir string, got, have map[string]string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, body := range got {
		if have[name] == body {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	for name := range have {
		if _, ok := got[name]; !ok {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// planDiff names each statement whose plan changed, has no golden file yet,
// or whose golden file no statement matches any more. The callers line is
// not compared.
func planDiff(have, got map[string]string) []string {
	var out []string
	for name, g := range got {
		h, ok := have[name]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s/%s is missing for a statement the tests run; run `make plans` and commit it:\n%s", plansDir, name, g))
		case planBody(h) != planBody(g):
			out = append(out, fmt.Sprintf("%s/%s: the plan changed; check it and run `make plans` to update it\n  was:\n%s  now:\n%s", plansDir, name, planBody(h), planBody(g)))
		}
	}
	for name := range have {
		if _, ok := got[name]; !ok {
			out = append(out, fmt.Sprintf("%s/%s matches no statement the tests run; run `make plans` to delete it", plansDir, name))
		}
	}
	sort.Strings(out)
	return out
}

// planBody is a plan file without its callers line: the statement and its plan.
func planBody(s string) string {
	if strings.HasPrefix(s, callersPrefix) {
		_, s, _ = strings.Cut(s, "\n")
	}
	return strings.TrimRight(s, "\n") + "\n"
}

type plannedQuery struct {
	query   string
	callers []string
	args    []any
}

// readPlanLogs reads every log in dir and keeps each distinct statement once,
// with all its callers. Schema changes, transaction control and the
// migrations are not plans.
func readPlanLogs(dir string) ([]plannedQuery, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return nil, err
	}
	byQuery := map[string]*plannedQuery{}
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(nil, 16<<20)
		for sc.Scan() {
			var p PlannedStatement
			dec := json.NewDecoder(strings.NewReader(sc.Text()))
			dec.UseNumber()
			if err := dec.Decode(&p); err != nil {
				_ = f.Close()
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			q := tempLiteral.ReplaceAllLiteralString(oneLineSQL(stripComments(p.Query)), "'<temp>'")
			if !explainable(q) || strings.HasSuffix(p.Caller, ".migrate") {
				continue
			}
			caller := strings.TrimPrefix(p.Caller, "github.com/dspv/caprock/internal/")
			pq := byQuery[q]
			if pq == nil {
				pq = &plannedQuery{query: q, args: numbersToGo(p.Args)}
				byQuery[q] = pq
			}
			if !slices.Contains(pq.callers, caller) {
				pq.callers = append(pq.callers, caller)
			}
		}
		_ = f.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	out := make([]plannedQuery, 0, len(byQuery))
	for _, pq := range byQuery {
		sort.Strings(pq.callers)
		out = append(out, *pq)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].callers[0] != out[j].callers[0] {
			return out[i].callers[0] < out[j].callers[0]
		}
		return out[i].query < out[j].query
	})
	return out, nil
}

// stripComments drops `--` comments, which would swallow the rest of a
// statement put on one line. Quoted text is kept as it is.
func stripComments(q string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(q); i++ {
		switch {
		case q[i] == '\'':
			quoted = !quoted
		case !quoted && strings.HasPrefix(q[i:], "--"):
			for i < len(q) && q[i] != '\n' {
				i++
			}
		}
		if i < len(q) {
			b.WriteByte(q[i])
		}
	}
	return b.String()
}

// tempLiteral is a quoted path in the temporary directory, which the week's
// hand-run filter writes into its statement: a new one every run, on every OS.
var tempLiteral = regexp.MustCompile(`'` + regexp.QuoteMeta(strings.TrimRight(os.TempDir(), `/\`)) + `[^']*'`)

var notPlanned = regexp.MustCompile(`(?i)^(?:--[^\n]*\s*)*(?:PRAGMA|BEGIN|COMMIT|END|ROLLBACK|SAVEPOINT|RELEASE|CREATE|DROP|ALTER|VACUUM|ANALYZE|ATTACH|DETACH|REINDEX)\b`)

func explainable(q string) bool { return q != "" && !notPlanned.MatchString(q) }

func numbersToGo(args []any) []any {
	for i, a := range args {
		if n, ok := a.(json.Number); ok {
			if v, err := n.Int64(); err == nil {
				args[i] = v
			} else if v, err := n.Float64(); err == nil {
				args[i] = v
			}
		}
	}
	return args
}

// explain renders a statement's plan as an indented tree, one step a line.
func explain(ctx context.Context, st *Store, s plannedQuery) (string, error) {
	rows, err := st.DB().QueryContext(ctx, "EXPLAIN QUERY PLAN "+s.query, s.args...)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	depth := map[int]int{0: 0}
	var b strings.Builder
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			return "", err
		}
		depth[id] = depth[parent] + 1
		fmt.Fprintf(&b, "%s%s\n", strings.Repeat("    ", depth[id]), detail)
	}
	return b.String(), rows.Err()
}

var eventsAlias = regexp.MustCompile(`(?i)\bevents\s+(?:AS\s+)?([a-z_][a-z0-9_]*)`)

// scansEvents is a plan step that reads every row of the events table, or of
// one of its indexes, under its own name or the alias the statement gave it.
func scansEvents(step, query string) bool {
	rest, ok := strings.CutPrefix(step, "SCAN ")
	if !ok {
		return false
	}
	name, _, _ := strings.Cut(rest, " ")
	if name == "events" {
		return true
	}
	for _, m := range eventsAlias.FindAllStringSubmatch(query, -1) {
		if strings.EqualFold(m[1], name) && !sqlKeyword[strings.ToUpper(m[1])] {
			return true
		}
	}
	return false
}

var sqlKeyword = map[string]bool{
	"WHERE": true, "JOIN": true, "LEFT": true, "INNER": true, "CROSS": true, "ON": true, "USING": true,
	"INDEXED": true, "NOT": true, "GROUP": true, "ORDER": true, "LIMIT": true, "UNION": true,
	"EXCEPT": true, "INTERSECT": true, "SET": true, "VALUES": true, "WINDOW": true, "RETURNING": true,
}

func isScanAllowed(caller string) bool { _, ok := scanAllowed[caller]; return ok }
