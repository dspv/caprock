package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// The Jarvis reads (ADR-078, amended 2026-11-29): one main agent that sees
// the whole fleet — which session it is itself, every live session across
// projects and what each waits on the person for, one project's state, the
// plan windows and a session's own task list. Read-only like every other
// tool: nothing here can type into a session, and the digest's
// `controllable` only says where the person could.

// Bounds on the fleet answers.
const (
	fleetAgentsShort = 60
	fleetAgentsLong  = 100
	fleetNeeds       = 50
	fleetLineRunes   = 120
	planItems        = 50
	// ancestorDepth is how many processes up whoami looks for the agent: the
	// parent normally, its parent when a launcher sits between (the plugin's
	// caprock-mcp.cmd runs under cmd.exe on Windows).
	ancestorDepth = 3
	// shortDecisions and longDecisions bound project_state's decisions;
	// shortQuestions and longQuestions its open questions.
	shortDecisions = 10
	longDecisions  = 30
	shortQuestions = 5
	longQuestions  = 20
	// questionScan is how many of a project's newest memories are read to
	// find its open questions.
	questionScan = 200
)

// caprockOffers is whoami's paragraph about what this server can tell the
// agent that calls it.
const caprockOffers = "Caprock records every coding-agent session on this computer (Claude Code, Codex, OpenCode, Gemini and others) and keeps the user's 2nd Brain, one memory shared by every project. " +
	"From here you can see the whole fleet with fleet (every live session across projects, what it is doing now and what it waits on the person for), " +
	"one project's state with project_state (current decisions, open questions, the newest passage written there, live sessions, CI), " +
	"the plan's usage windows with limits, a session's own task list with session_plan, " +
	"earlier decisions and findings with search_memories and current_decisions, past sessions with recent_sessions, session_prose and search_prose, " +
	"cost, ci_status and loop_alerts, and with module_docs and module_doc the documents the user's Caprock modules publish to agents. The other sessions in this repository, on any subscription, are your neighbours: neighbours lists them, " +
	"tell_session leaves one a short message and inbox reads yours; tell_session also reaches a session in another repository on this computer by its id or name " +
	"(neighbours with scope \"computer\" lists them). Every other tool is read-only, and none can start or stop a session or change a setting."

func detailArg() map[string]any {
	return map[string]any{"type": "string", "enum": []string{"short", "long"},
		"description": "\"short\" (the default): one line per item. \"long\": times, today's cost, the plan and each wait's full text."}
}

func (t *tools) jarvisTools() []Tool {
	return []Tool{
		{
			Name:  "whoami",
			Title: "Which session am I",
			Description: "This session as Caprock sees it: its id, project, repository, branch and agent, and whether Caprock started it and holds its terminal (controllable), " +
				"with a paragraph on what these tools offer. Call it first when you need your own session id (for session_plan or session_summary) " +
				"or when the user asks what Caprock can tell you. matched_by says how the session was found: parent_pid (certain), directory (a guess: the newest live session here) or none.",
			Schema: obj(map[string]any{}),
			Call:   t.whoami,
		},
		{
			Name:  "fleet",
			Title: "Every live agent",
			Description: "Every live coding-agent session on this computer across all projects: its state (working, waiting, stuck, idle), what it is doing now, " +
				"what it waits on the person for (a permission, a question, a plan, an approval, a loop), its plan, and whether Caprock can type into it (controllable). " +
				"Call it first when asked what is happening across projects, who needs the user, which agent is stuck, or before starting work another session may already be doing. " +
				"needs_you lists the waits, most urgent first.",
			Schema: obj(map[string]any{
				"project": str("Keep one project's sessions (its name, as fleet's projects list names it). Omit for every project."),
				"detail":  detailArg(),
			}),
			Call: t.fleet,
		},
		{
			Name:  "project_state",
			Title: "One project's state",
			Description: "Where one project stands: its current decisions (short), open questions from 2nd Brain, the newest passage an agent wrote there, " +
				"its live sessions and what they wait for, and CI. Call it when asked how a project is going, before picking up work in a project you are not in, " +
				"or after fleet names a project that needs attention.",
			Schema: obj(map[string]any{
				"project": str("The project's name (the repository folder's name, as fleet names it). Omit for the repository this server was started in."),
				"repo":    str("A directory inside the repository, instead of project."),
				"detail":  detailArg(),
			}),
			OpenWorld: true,
			Call:      t.projectState,
		},
		{
			Name:  "limits",
			Title: "Plan limits",
			Description: "The subscription plan's usage windows Caprock last saw: Claude Code's five-hour and seven-day windows and Codex's, each with the share used, when it resets, " +
				"and a forecast when the current pace reaches the limit before the reset. Call it before starting long or parallel work, or when asked how much is left.",
			Schema: obj(map[string]any{}),
			Call:   t.limits,
		},
		{
			Name:  "session_plan",
			Title: "A session's task list",
			Description: "The task list a session's agent keeps for itself (TodoWrite, TaskCreate/TaskUpdate, update_plan): each item and its status, how many are done, and the one in progress. " +
				"Call it to see how far another session has got, or what it will do next, before handing it work or doing the same work.",
			Schema: obj(map[string]any{"session_id": str("The session's id, from fleet, whoami or recent_sessions.")}, "session_id"),
			Call:   t.sessionPlan,
		},
	}
}

func detailOf(s string) (bool, error) {
	switch strings.TrimSpace(s) {
	case "", "short":
		return false, nil
	case "long":
		return true, nil
	}
	return false, fmt.Errorf("detail is \"short\" or \"long\", not %q", s)
}

// --- whoami ---

// ancestors is the processes above this one, nearest first: the agent that
// started the server, and its parents in case a launcher sits between. It
// stops at pid 1 and at the first parent it cannot read, which is where it
// stops on a system that will not say (an empty list is "unknown").
func ancestors() []int {
	var out []int
	pid := os.Getppid()
	for pid > 1 && len(out) < ancestorDepth {
		out = append(out, pid)
		p, err := process.NewProcess(int32(pid))
		if err != nil {
			break
		}
		pp, err := p.Ppid()
		if err != nil {
			break
		}
		pid = int(pp)
	}
	return out
}

type liveSession struct {
	sessionIn
	Owned    bool `json:"owned"`
	Detached bool `json:"detached"`
	// PID is read to check a match, never returned: a daemon older than
	// ?pid= ignores the filter and answers its whole list.
	PID int `json:"pid"`
}

func (s liveSession) controllable() bool {
	return s.Owned && s.Status != "ended" && !s.Detached
}

func (t *tools) whoami(ctx context.Context, _ json.RawMessage) (any, error) {
	root, project, rerr := t.repoOf("")
	var found *liveSession
	matched := "none"
	for _, pid := range t.parents() {
		var list []liveSession
		if err := t.c.get(ctx, "/v1/sessions", url.Values{"pid": {strconv.Itoa(pid)}, "limit": {"1"}}, &list); err != nil {
			return nil, err
		}
		if len(list) > 0 && list[0].PID == pid {
			found, matched = &list[0], "parent_pid"
			break
		}
	}
	liveHere := 0
	if found == nil && rerr == nil {
		var list []liveSession
		if err := t.c.get(ctx, "/v1/sessions", url.Values{"dir": {root}, "limit": {"20"}}, &list); err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].Status == "ended" {
				continue
			}
			liveHere++
			if found == nil {
				found, matched = &list[i], "directory"
			}
		}
	}
	out := map[string]any{"session_id": "", "matched_by": matched, "project": project, "repo": root, "cwd": t.cwd, "caprock_offers": caprockOffers}
	if found == nil {
		out["controllable"] = false
		out["started_by_caprock"] = false
		out["note"] = "Caprock does not know this session yet: it may have started before Caprock, run without its hooks, or on a system where the parent process cannot be read. The other tools work all the same."
		return lead(out, "title", "session_id"), nil
	}
	o := sessionOf(found.sessionIn)
	out["session_id"] = o.ID
	out["agent"] = o.Agent
	// The name its card shows now (the user's rename first, as neighbours
	// and delivered messages name it), then the agent's own title.
	out["title"] = o.Title
	if d := clipRunes(strings.TrimSpace(found.Description), 200); d != "" {
		out["title"] = d
	}
	out["status"] = o.Status
	out["branch"] = o.Branch
	out["model"] = o.Model
	out["started_at"] = o.StartedAt
	if o.Project != "" {
		out["project"] = o.Project
	}
	if o.Cwd != "" {
		out["cwd"] = o.Cwd
	}
	out["started_by_caprock"] = found.Owned
	out["controllable"] = found.controllable()
	switch {
	case matched == "directory" && liveHere > 1:
		out["note"] = fmt.Sprintf("A guess: %d live sessions in this repository and the parent process matched none; this is the newest.", liveHere)
	case matched == "directory":
		out["note"] = "A guess: the parent process matched no session; this is the one live session in this repository."
	case found.controllable():
		out["note"] = "Caprock started this session and holds its terminal: the person can type into it from Caprock's dashboard or phone."
	}
	return lead(out, "title", "session_id"), nil
}

// --- fleet ---

type digestIn struct {
	GeneratedAt int64 `json:"generated_at"`
	Headline    struct {
		Working       int     `json:"working"`
		WaitingYou    int     `json:"waiting_you"`
		Stuck         int     `json:"stuck"`
		Live          int     `json:"live"`
		SessionsToday int     `json:"sessions_today"`
		CostTodayUSD  float64 `json:"cost_today_usd"`
	} `json:"headline"`
	NeedsYou []needIn  `json:"needs_you"`
	Agents   []agentIn `json:"agents"`
	Projects []struct {
		Name    string `json:"name"`
		Live    int    `json:"live"`
		Waiting int    `json:"waiting"`
	} `json:"projects"`
}

type needIn struct {
	Kind         string `json:"kind"`
	SessionID    string `json:"session_id"`
	Project      string `json:"project"`
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	Since        int64  `json:"since"`
	ApprovalID   string `json:"approval_id"`
	Controllable bool   `json:"controllable"`
}

type agentIn struct {
	SessionID string `json:"session_id"`
	Project   string `json:"project"`
	Dir       string `json:"dir"`
	Agent     string `json:"agent"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Now       string `json:"now"`
	Plan      *struct {
		Done    int    `json:"done"`
		Total   int    `json:"total"`
		Current string `json:"current"`
	} `json:"plan"`
	CostTodayUSD   float64 `json:"cost_today_usd"`
	StartedAt      int64   `json:"started_at"`
	LastActivityAt int64   `json:"last_activity_at"`
	Controllable   bool    `json:"controllable"`
}

func (t *tools) digest(ctx context.Context) (digestIn, error) {
	var d digestIn
	err := t.c.get(ctx, "/v1/jarvis", nil, &d)
	return d, err
}

func needOf(n needIn, long bool) map[string]any {
	m := map[string]any{"kind": n.Kind, "session_id": n.SessionID, "project": n.Project, "title": clipRunes(n.Title, fleetLineRunes),
		"since": when(n.Since), "controllable": n.Controllable}
	if n.ApprovalID != "" {
		m["approval_id"] = n.ApprovalID
	}
	if long && n.Detail != "" {
		m["detail"] = clipRunes(n.Detail, summaryRunes)
	}
	return m
}

// agentOf is one live session; waitsFor is the first thing it waits on the
// person for, "" when nothing.
func agentOf(a agentIn, waitsFor string, long bool) map[string]any {
	m := map[string]any{"session_id": a.SessionID, "project": a.Project, "agent": a.Agent, "title": clipRunes(a.Title, fleetLineRunes),
		"state": a.State, "now": clipRunes(a.Now, fleetLineRunes), "waits_on_you": a.State == "waiting", "stuck": a.State == "stuck",
		"controllable": a.Controllable}
	if waitsFor != "" {
		m["waits_for"] = clipRunes(waitsFor, fleetLineRunes)
	}
	if a.Plan != nil {
		m["plan"] = map[string]any{"done": a.Plan.Done, "total": a.Plan.Total, "current": clipRunes(a.Plan.Current, fleetLineRunes)}
	}
	if long {
		m["dir"] = clipRunes(a.Dir, 300)
		m["started_at"] = when(a.StartedAt)
		m["last_activity_at"] = when(a.LastActivityAt)
		m["cost_today_usd"] = round2(a.CostTodayUSD)
	}
	return m
}

// fleetOf shapes the digest's agents and needs, kept to one project when
// project is set.
func fleetOf(d digestIn, project string, long bool) (agents, needs []map[string]any, agentsLeft, needsLeft int) {
	waits := map[string]string{}
	agents, needs = []map[string]any{}, []map[string]any{}
	for _, n := range d.NeedsYou {
		if project != "" && n.Project != project {
			continue
		}
		if _, ok := waits[n.SessionID]; !ok && n.SessionID != "" {
			waits[n.SessionID] = n.Title
		}
		if len(needs) == fleetNeeds {
			needsLeft++
			continue
		}
		needs = append(needs, needOf(n, long))
	}
	maxAgents := fleetAgentsShort
	if long {
		maxAgents = fleetAgentsLong
	}
	for _, a := range d.Agents {
		if project != "" && a.Project != project {
			continue
		}
		if len(agents) == maxAgents {
			agentsLeft++
			continue
		}
		agents = append(agents, agentOf(a, waits[a.SessionID], long))
	}
	return agents, needs, agentsLeft, needsLeft
}

func (t *tools) fleet(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		Project string `json:"project"`
		Detail  string `json:"detail"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	long, err := detailOf(a.Detail)
	if err != nil {
		return nil, err
	}
	d, err := t.digest(ctx)
	if err != nil {
		return nil, err
	}
	project := strings.TrimSpace(a.Project)
	agents, needs, agentsLeft, needsLeft := fleetOf(d, project, long)
	h := d.Headline
	out := map[string]any{
		"generated_at": when(d.GeneratedAt),
		"headline": map[string]any{"live": h.Live, "working": h.Working, "waiting_you": h.WaitingYou, "stuck": h.Stuck,
			"sessions_today": h.SessionsToday, "cost_today_usd": round2(h.CostTodayUSD)},
		"needs_you": needs,
		"agents":    agents,
	}
	projects := []map[string]any{}
	known := false
	for _, p := range d.Projects {
		if p.Name == project {
			known = true
		}
		projects = append(projects, map[string]any{"name": p.Name, "live": p.Live, "waiting": p.Waiting})
	}
	out["projects"] = projects
	if project != "" {
		out["project"] = project
		if !known {
			names := make([]string, 0, len(d.Projects))
			for _, p := range d.Projects {
				names = append(names, p.Name)
			}
			out["note"] = fmt.Sprintf("No live session in a project named %q. Projects with live sessions: %s.", project, strings.Join(names, ", "))
		}
	} else if len(agents) == 0 {
		out["note"] = "No coding-agent session is live on this computer."
	}
	if agentsLeft > 0 {
		out["agents_not_shown"] = agentsLeft
	}
	if needsLeft > 0 {
		out["needs_not_shown"] = needsLeft
	}
	fitAnswer(out, [2]string{"agents", "agents_not_shown"}, [2]string{"needs_you", "needs_not_shown"})
	return out, nil
}

// answerBudget is what fitAnswer keeps an answer under: the result cap less
// room for redaction placeholders, so the cut falls between whole items and
// the answer stays JSON.
const answerBudget = DefaultMaxText - 4<<10

// fitAnswer drops items from the end of the named lists, each by its share
// of the excess, until the answer's JSON fits answerBudget, adding each drop
// to the list's not-shown count. A fleet of long titles in a script written
// in two bytes a letter is past the cap at 60 lines.
func fitAnswer(out map[string]any, lists ...[2]string) {
	for {
		b, _ := json.Marshal(out)
		size := len(b)
		if size <= answerBudget {
			return
		}
		dropped := false
		for _, l := range lists {
			items, _ := out[l[0]].([]map[string]any)
			if len(items) == 0 {
				continue
			}
			// The excess's share of the list at once, not one item per
			// marshal, which would be quadratic on a long list.
			drop := min(len(items), len(items)*(size-answerBudget)/size+1)
			out[l[0]] = items[:len(items)-drop]
			n, _ := out[l[1]].(int)
			out[l[1]] = n + drop
			dropped = true
		}
		if !dropped {
			return
		}
	}
}

// --- project_state ---

func (t *tools) projectState(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		Project string `json:"project"`
		Repo    string `json:"repo"`
		Detail  string `json:"detail"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	long, err := detailOf(a.Detail)
	if err != nil {
		return nil, err
	}
	d, err := t.digest(ctx)
	if err != nil {
		return nil, err
	}
	project, root := strings.TrimSpace(a.Project), ""
	named := project != "" && strings.TrimSpace(a.Repo) == ""
	if !named {
		if root, project, err = t.repoOf(a.Repo); err != nil {
			return nil, err
		}
	} else if root, err = t.rootOfProject(ctx, d, project); err != nil {
		return nil, err
	}
	out := map[string]any{"project": project, "repo": root}

	nDec, nQ, sumRunes := shortDecisions, shortQuestions, fleetLineRunes
	if long {
		nDec, nQ, sumRunes = longDecisions, longQuestions, candidateRunes
	}
	var decs struct {
		Decisions []brainNode `json:"decisions"`
	}
	if err := t.c.get(ctx, "/v1/brain/decisions", url.Values{"project": {project}, "limit": {strconv.Itoa(nDec)}}, &decs); err != nil {
		return nil, err
	}
	decisions := make([]map[string]any, 0, len(decs.Decisions))
	for _, n := range decs.Decisions {
		decisions = append(decisions, briefMemory(n, sumRunes))
	}
	out["decisions"] = decisions

	var g brainGraph
	if err := t.c.get(ctx, "/v1/brain", url.Values{"project": {project}, "summaries": {"1"}, "limit": {strconv.Itoa(questionScan)}}, &g); err != nil {
		return nil, err
	}
	questions := []map[string]any{}
	for _, n := range g.Nodes {
		if n.Kind != "question" || n.SupersededBy != 0 || len(questions) == nQ {
			continue
		}
		questions = append(questions, briefMemory(n, sumRunes))
	}
	out["open_questions"] = questions

	agents, needs, agentsLeft, _ := fleetOf(d, project, long)
	out["live_sessions"] = agents
	out["needs_you"] = needs
	if agentsLeft > 0 {
		out["live_not_shown"] = agentsLeft
	}

	if root != "" {
		passage, err := t.newestPassage(ctx, root, project, long)
		if err != nil {
			return nil, err
		}
		if passage != nil {
			out["newest_passage"] = passage
		}
		out["ci"] = t.ciBrief(ctx, root, long)
	}
	if named && root == "" && len(decisions) == 0 && len(questions) == 0 && len(agents) == 0 {
		if err := t.knownProject(ctx, project); err != nil {
			return nil, err
		}
	}
	if root == "" {
		out["note"] = "Caprock has recorded no session of this project, so there is no passage or CI to read."
	}
	fitAnswer(out, [2]string{"live_sessions", "live_not_shown"}, [2]string{"needs_you", "needs_not_shown"})
	return out, nil
}

func briefMemory(n brainNode, runes int) map[string]any {
	m := map[string]any{"id": n.ID, "title": n.Title, "created_at": when(n.CreatedAt)}
	if n.Summary != "" {
		m["summary"] = clipRunes(n.Summary, runes)
	}
	return m
}

// rootOfProject is the repository a project name stands for: a live
// session's directory, else a recorded session's; "" when Caprock has seen
// no session of it.
func (t *tools) rootOfProject(ctx context.Context, d digestIn, project string) (string, error) {
	dir := ""
	for _, a := range d.Agents {
		if a.Project == project && a.Dir != "" {
			dir = a.Dir
			break
		}
	}
	if dir == "" {
		var list []sessionIn
		if err := t.c.get(ctx, "/v1/sessions", url.Values{"chats": {"exclude"}, "limit": {"100"}}, &list); err != nil {
			return "", err
		}
		for _, s := range list {
			if s.Project == project && s.Cwd != "" {
				dir = s.Cwd
				break
			}
		}
	}
	if dir == "" {
		return "", nil
	}
	root, _, err := t.repoOf(dir)
	return root, err
}

// newestPassage is the last passage a session in the repository wrote: what
// the SessionStart handoff would quote.
func (t *tools) newestPassage(ctx context.Context, root, project string, long bool) (map[string]any, error) {
	var list []sessionIn
	if err := t.c.get(ctx, "/v1/sessions", url.Values{"dir": {root}, "limit": {"3"}}, &list); err != nil {
		return nil, err
	}
	// A folder outside git is matched by its stored spelling, which on
	// Windows can differ from the normalised root (a short 8.3 name, the
	// case of the drive); the project name finds the same sessions.
	if len(list) == 0 && project != "" {
		var all []sessionIn
		if err := t.c.get(ctx, "/v1/sessions", url.Values{"chats": {"exclude"}, "limit": {"100"}}, &all); err != nil {
			return nil, err
		}
		for _, s := range all {
			if s.Project == project && len(list) < 3 {
				list = append(list, s)
			}
		}
	}
	runes := summaryRunes
	if long {
		runes = noteRunes
	}
	for _, s := range list {
		p, err := sessionPath(s.SessionID)
		if err != nil {
			continue
		}
		var notes []noteIn
		if err := t.c.get(ctx, p+"/notes", url.Values{"limit": {"1"}}, &notes); err != nil {
			return nil, err
		}
		if len(notes) == 0 {
			continue
		}
		n := notes[0]
		m := map[string]any{"session_id": s.SessionID, "at": when(n.Ts), "text": clipRunes(n.Text, runes)}
		if n.Fragment {
			m["fragment"] = true
		}
		return m, nil
	}
	return nil, nil
}

// ciBrief is ci_status for the repository; short, the state of the default
// branch, the workflows failing there and the pull request's. A failure is
// the answer's error, not the tool's: CI is one part of the state.
func (t *tools) ciBrief(ctx context.Context, root string, long bool) map[string]any {
	v, err := t.ciStatus(ctx, mustArgs(map[string]any{"repo": root}))
	if err != nil {
		return map[string]any{"error": clipRunes(err.Error(), 300)}
	}
	full, _ := v.(map[string]any)
	if long || full == nil {
		return full
	}
	out := map[string]any{"github_connected": full["github_connected"]}
	if n, ok := full["note"]; ok {
		out["note"] = n
	}
	if def, ok := full["default_branch"].(map[string]any); ok {
		out["branch"], out["state"] = def["branch"], def["state"]
		if e, ok := def["error"]; ok {
			out["error"] = e
		}
		failing := []string{}
		if runs, ok := def["runs"].([]any); ok {
			for _, r := range runs {
				if rm, ok := r.(map[string]any); ok && failed(fmt.Sprint(rm["conclusion"])) {
					failing = append(failing, fmt.Sprint(rm["workflow"]))
				}
			}
		}
		out["failing_workflows"] = failing
	}
	if pr, ok := full["pull_request"].(map[string]any); ok {
		p := map[string]any{"number": pr["number"], "title": pr["title"], "state": pr["state"]}
		if c, ok := pr["checks"].(map[string]any); ok {
			p["checks_state"] = c["state"]
		}
		out["pull_request"] = p
	}
	return out
}

func mustArgs(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// --- limits ---

type windowIn struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
	Forecast       string  `json:"forecast"`
	LimitAt        int64   `json:"limit_at"`
	ObservedAt     int64   `json:"observed_at"`
}

type limitsIn struct {
	RateLimits *struct {
		FiveHour *windowIn `json:"five_hour"`
		SevenDay *windowIn `json:"seven_day"`
	} `json:"rate_limits"`
	CodexRateLimits *struct {
		FiveHour *windowIn `json:"five_hour"`
		SevenDay *windowIn `json:"seven_day"`
	} `json:"codex_rate_limits"`
}

func (t *tools) windowOf(w *windowIn) map[string]any {
	if w == nil {
		return nil
	}
	m := map[string]any{"used_percent": round2(w.UsedPercentage)}
	if w.ResetsAt > 0 {
		at := time.Unix(w.ResetsAt, 0)
		m["resets_at"] = at.Format(time.RFC3339)
		if left := at.Sub(t.now()); left > 0 {
			m["resets_in_min"] = int(left.Minutes())
		} else {
			m["note"] = "This window has reset since the figure was written; the next session's report will refresh it."
		}
	}
	if w.Forecast != "" {
		m["forecast"] = w.Forecast
	}
	if w.LimitAt > 0 {
		m["limit_at"] = when(w.LimitAt)
	}
	if w.ObservedAt > 0 {
		m["observed_at"] = when(w.ObservedAt)
	}
	return m
}

func (t *tools) limits(ctx context.Context, _ json.RawMessage) (any, error) {
	var l limitsIn
	if err := t.c.get(ctx, "/v1/stats/limits", nil, &l); err != nil {
		return nil, err
	}
	out := map[string]any{}
	if r := l.RateLimits; r != nil && (r.FiveHour != nil || r.SevenDay != nil) {
		c := map[string]any{}
		if w := t.windowOf(r.FiveHour); w != nil {
			c["five_hour"] = w
		}
		if w := t.windowOf(r.SevenDay); w != nil {
			c["seven_day"] = w
		}
		out["claude"] = c
	}
	if r := l.CodexRateLimits; r != nil && (r.FiveHour != nil || r.SevenDay != nil) {
		c := map[string]any{}
		if w := t.windowOf(r.FiveHour); w != nil {
			c["five_hour"] = w
		}
		if w := t.windowOf(r.SevenDay); w != nil {
			c["seven_day"] = w
		}
		out["codex"] = c
	}
	if len(out) == 0 {
		out["note"] = "Caprock has seen no plan window yet: Claude Code and Codex report them during a session on a subscription plan (Pro, Max, Plus), not on an API key."
	} else {
		out["note"] = "used_percent is the share of the window used, as the agent reported it; forecast and limit_at appear only when the current pace reaches the limit before the reset."
	}
	return out, nil
}

// --- session_plan ---

func (t *tools) sessionPlan(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		SessionID string `json:"session_id"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	p, err := sessionPath(a.SessionID)
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []struct {
			Text       string `json:"text"`
			Status     string `json:"status"`
			ActiveForm string `json:"active_form"`
		} `json:"items"`
		UpdatedAt int64 `json:"updated_at"`
	}
	if err := t.c.get(ctx, p+"/todos", nil, &list); err != nil {
		return nil, err
	}
	items := []map[string]any{}
	done, total, current, pending := 0, 0, "", ""
	for _, it := range list.Items {
		text := it.Text
		if text == "" {
			text = it.ActiveForm
		}
		if it.Status != "cancelled" {
			total++
		}
		switch it.Status {
		case "completed":
			done++
		case "in_progress":
			if current == "" {
				current = text
			}
		case "pending", "":
			if pending == "" {
				pending = text
			}
		}
		if len(items) < planItems {
			items = append(items, map[string]any{"text": clipRunes(text, 300), "status": it.Status})
		}
	}
	if current == "" {
		current = pending
	}
	out := map[string]any{"session_id": strings.TrimSpace(a.SessionID), "items": items, "done": done, "total": total,
		"current": clipRunes(current, 300), "updated_at": when(list.UpdatedAt)}
	if n := len(list.Items) - len(items); n > 0 {
		out["items_not_shown"] = n
	}
	if len(list.Items) == 0 {
		out["note"] = "This session keeps no task list, or Caprock does not know the id."
	}
	return out, nil
}
