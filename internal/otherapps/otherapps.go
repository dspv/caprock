// Package otherapps answers "what did Caprock already bring over from the
// other agent tools on this computer": for each tool (Orca, Claude Code, the
// Claude and Codex apps, Codex, OpenCode, Cursor, T3 Code, Conductor, cmux),
// whether it is installed, how many of its sessions Caprock already holds,
// how many from the last seven days, and the most recent ones, with whether
// each is still running in the other app (.ai/28-other-apps.md).
//
// The rules it keeps:
//
//   - Read-only. It opens other tools' files for reading only (SQLite with
//     immutable=1, so not even a -shm file is made) and writes nothing
//     anywhere; Caprock's own database is only queried.
//   - A session is attributed to an app only where that app's own data, or
//     the marker the agent wrote into its own transcript, says so. Nothing is
//     inferred from a folder name.
//   - Never a secret. Each tool's file is decoded into the few fields named
//     here (session ids, worktree paths, an originator, project names and
//     folders); everything else in it
//     — settings, environment values, cookies — is skipped by the decoder and
//     never held, logged or returned.
//   - What could not be read is counted and named on its source, never
//     dropped, and never a failure of the whole scan.
//   - Each app's reading can be switched off in Settings (Off).
package otherapps

import (
	"sort"
	"strings"
	"time"
)

// Source ids, stable: they are the keys of the Settings switch
// (other_apps_off) and of the card's rows.
const (
	Orca        = "orca"
	ClaudeCode  = "claude-code"
	ClaudeApp   = "claude-app"
	Codex       = "codex"
	CodexApp    = "codex-app"
	OpenCode    = "opencode"
	Cursor      = "cursor"
	Gemini      = "gemini"
	Antigravity = "antigravity"
	T3Code      = "t3code"
	Conductor   = "conductor"
	Cmux        = "cmux"
)

// Order is the order sources are reported in: the apps people move from
// first, then the agents underneath them.
var Order = []string{Orca, ClaudeCode, Codex, ClaudeApp, CodexApp, OpenCode, Cursor, Gemini, Antigravity, T3Code, Conductor, Cmux}

var names = map[string]string{
	Orca: "Orca", ClaudeCode: "Claude Code", ClaudeApp: "Claude app", Codex: "Codex", CodexApp: "Codex app",
	OpenCode: "OpenCode", Cursor: "Cursor", Gemini: "Gemini CLI", Antigravity: "Antigravity", T3Code: "T3 Code", Conductor: "Conductor", Cmux: "cmux",
}

// Name is a source's display name.
func Name(id string) string { return names[id] }

// Switchable reports whether a source has its own reading the Settings
// switch turns off. The agents' own sessions are Caprock's ordinary history;
// the switch is for what this scan reads in another tool's folder.
func Switchable(id string) bool {
	switch id {
	case Orca, ClaudeApp, Codex, CodexApp, T3Code, Conductor, Cmux:
		return true
	}
	return false
}

// agentSource is the source an agent's own sessions count under.
var agentSource = map[string]string{
	"claude": ClaudeCode, "": ClaudeCode, "codex": Codex, "opencode": OpenCode, "cursor": Cursor, "gemini": Gemini, "antigravity": Antigravity,
}

// Row is one session Caprock holds that it did not start itself.
type Row struct {
	SessionID      string
	NativeID       string
	Agent          string
	Cwd            string
	RepoPath       string
	Project        string
	Title          string
	Name           string
	Status         string
	TranscriptPath string
	LastEventAt    int64 // unix ms
}

// Env is everything a scan reads from outside: the folders, the clock, the
// switches and Caprock's own rows. Tests build one over a fake HOME.
type Env struct {
	Home string
	// GOOS picks the per-OS folders ("darwin", "windows", "linux").
	GOOS string
	// AppData, LocalAppData and ConfigHome are %APPDATA%, %LOCALAPPDATA%
	// and $XDG_CONFIG_HOME; empty falls back to the usual place under Home.
	AppData, LocalAppData, ConfigHome string
	// Applications is where macOS apps are installed (/Applications).
	Applications string
	Now          time.Time
	Off          map[string]bool
	Rows         []Row
	// Origins remembers what a transcript's head said, across scans: the
	// marker is written once, at the top, and never changes.
	Origins *OriginCache
	// Procs is the agents' live processes (live.go); nil when the table is
	// not available, and then a Codex, OpenCode, Cursor or Hermes session not
	// ended counts as running while its agent wrote in the last ten minutes.
	Procs *Procs
	// Root is the folder a project at dir would have (its repository's root,
	// as Add a project lists it); nil keeps dir. Known reports a folder
	// Caprock has a project for, listed or removed; nil knows none. Both
	// serve the projects offer (projects.go).
	Root  func(dir string) string
	Known func(root string) bool
}

// Report is the answer of GET /v1/other-apps.
type Report struct {
	// Sessions is how many sessions from other tools Caprock holds, each
	// counted once; Recent7d how many of them moved in the last seven days.
	Sessions int       `json:"sessions"`
	Recent7d int       `json:"recent_7d"`
	Sources  []Source  `json:"sources"`
	Recent   []Session `json:"recent"`
	// Open is what was open in Orca's tabs, workspace by workspace, in
	// Orca's order: the set "Open what was open in Orca" brings back.
	Open []Session `json:"open"`
	// History is Codex's threads whose transcript files are gone: readable
	// from Codex's own history store, never continued.
	History []HistoryThread `json:"history"`
	// Projects is what Orca and the Codex app list as projects that Caprock
	// has no project for: offered, never added without the person's click.
	Projects []ProjectOffer `json:"projects"`
	// Home is the home folder the scan looked in, so a client can show a
	// project's folder as ~/….
	Home string `json:"home,omitempty"`
	At   int64  `json:"at"`
	// Names is each session another app names, for the daemon to carry
	// into Caprock (store.CarryOtherAppNames); not part of the answer.
	Names []NameCarry `json:"-"`
}

// NameCarry is one session's name in another app.
type NameCarry struct {
	SessionID, Source, Name string
}

// sessionMeta is what another app keeps about one of its sessions.
type sessionMeta struct {
	source, name     string
	pinned, archived bool
	open             bool // a tab open in Orca
	group, groupID   string
	order            int
}

// Source is one tool.
type Source struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is "agent" (its sessions are its own files, which Caprock reads)
	// or "app" (it runs agents; its sessions are counted by attribution).
	Kind      string `json:"kind"`
	Installed bool   `json:"installed"`
	// Switchable says Settings has a switch for this source; Off that it is
	// turned off, in which case nothing in its folder was read.
	Switchable bool `json:"switchable"`
	Off        bool `json:"off"`
	Sessions   int  `json:"sessions"`
	Recent7d   int  `json:"recent_7d"`
	// CountedSince (unix ms) is set when only sessions from then on were
	// looked at for this source (the apps attributed by transcript marker);
	// 0 means all of them.
	CountedSince int64 `json:"counted_since,omitempty"`
	// NotRead is how many sessions the tool itself lists that Caprock does
	// not hold, and NotReadWhy why, in a few words.
	NotRead    int    `json:"not_read,omitempty"`
	NotReadWhy string `json:"not_read_why,omitempty"`
	// Imported is false for a tool whose own chats are not brought over at
	// all yet; Note says so in a sentence.
	Imported bool   `json:"imported"`
	Note     string `json:"note,omitempty"`
	// Problems names each file that was there and could not be read.
	Problems []string `json:"problems,omitempty"`
}

// Session is one of the recent sessions the card offers to continue.
type Session struct {
	SessionID    string `json:"session_id"`
	Title        string `json:"title"`
	Repo         string `json:"repo,omitempty"`
	Cwd          string `json:"cwd,omitempty"`
	Agent        string `json:"agent"`
	Source       string `json:"source"`
	SourceName   string `json:"source_name"`
	LastActivity int64  `json:"last_activity"`
	// Running says the session looks alive in another app: its agent wrote
	// to it moments ago and it has not ended, or the app lists it as live.
	// RunningIn names that app.
	Running   bool   `json:"running"`
	RunningIn string `json:"running_in,omitempty"`
	// Name is what the app that started it calls it (an Orca tab's name, a
	// Codex thread's, a T3 Code chat's); Pinned and Archived are its marks
	// there; Group and GroupID the Orca workspace it sits in; Open that an
	// Orca tab shows it.
	Name     string `json:"name,omitempty"`
	Pinned   bool   `json:"pinned,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	Group    string `json:"group,omitempty"`
	GroupID  string `json:"group_id,omitempty"`
	Open     bool   `json:"open,omitempty"`
}

const (
	day = 24 * time.Hour
	// RecentWindow is "the last seven days" of the card.
	RecentWindow = 7 * day
	// MarkerWindow bounds the transcripts whose heads are read for an app's
	// marker: a session older than this is counted under its agent only.
	MarkerWindow = 30 * day
	// maxMarkerReads caps the heads one scan reads for the first time.
	maxMarkerReads = 3000
	// liveWindow: a session not ended whose agent wrote within this long is
	// taken to be running where it was started: Claude Code's (whose live
	// copy is a fork), and the others' only when the process table cannot
	// be read (Env.Procs).
	liveWindow = 10 * time.Minute
	// RecentMax is how many sessions the card lists.
	RecentMax = 8
)

// Scan builds the report. It never fails: what it could not read is in the
// sources' Problems and NotRead.
func Scan(env Env) Report {
	if env.Origins == nil {
		env.Origins = NewOriginCache()
	}
	now := env.Now
	weekAgo := now.Add(-RecentWindow).UnixMilli()
	byID := make(map[string]int, len(env.Rows))
	for i, r := range env.Rows {
		byID[r.SessionID] = i
		if r.NativeID != "" {
			byID[r.NativeID] = i
		}
	}
	srcs := map[string]*Source{}
	for _, id := range Order {
		srcs[id] = &Source{ID: id, Name: names[id], Kind: "agent", Imported: true, Switchable: Switchable(id), Off: env.Off[id]}
	}
	for _, id := range []string{Orca, ClaudeApp, CodexApp, T3Code, Conductor, Cmux} {
		srcs[id].Kind = "app"
	}

	// Which app each row belongs to, where the app's data proves it, and
	// what that app keeps about it.
	app := make([]string, len(env.Rows))
	live := map[int]string{}
	metas := map[int]sessionMeta{}
	// merge adds what an app keeps about a session; the first app to name,
	// mark or group it keeps that field.
	merge := func(i int, m sessionMeta) {
		cur, ok := metas[i]
		if !ok {
			metas[i] = m
			return
		}
		if cur.name == "" {
			cur.name = m.name
		}
		cur.pinned = cur.pinned || m.pinned
		cur.archived = cur.archived || m.archived
		metas[i] = cur
	}

	// The agents: every session they wrote is theirs.
	for _, r := range env.Rows {
		if s, ok := srcs[agentSource[r.Agent]]; ok {
			s.Sessions++
			if r.LastEventAt >= weekAgo {
				s.Recent7d++
			}
		}
	}
	srcs[ClaudeCode].Installed = srcs[ClaudeCode].Sessions > 0 || exists(env.Home, ".claude")
	srcs[Codex].Installed = srcs[Codex].Sessions > 0 || exists(env.Home, ".codex")
	srcs[OpenCode].Installed = srcs[OpenCode].Sessions > 0 || anyExists(openCodeDirs(env))
	srcs[Cursor].Installed = srcs[Cursor].Sessions > 0 || anyExists(cursorDirs(env))
	srcs[Gemini].Installed = srcs[Gemini].Sessions > 0 || exists(env.Home, ".gemini")
	srcs[Antigravity].Installed = srcs[Antigravity].Sessions > 0 || anyExists(antigravityDirs(env))

	// Orca: the sessions its tabs name and the worktrees it created.
	o := srcs[Orca]
	o.Installed = anyExists(orcaDirs(env)) || exists(env.Applications, "Orca.app")
	var orcaRepos []orcaRepo
	if o.Installed && !o.Off {
		st := readOrca(env)
		o.Problems = st.problems
		orcaRepos = st.repos
		missing, gone := 0, 0
		for id := range st.sessions {
			i, ok := byID[id]
			if !ok {
				missing++
				if p := st.transcripts[id]; p != "" && !exists(p) {
					gone++
				}
				continue
			}
			app[i] = Orca
		}
		for i, r := range env.Rows {
			if app[i] == "" && underAny(r.Cwd, st.worktrees) {
				app[i] = Orca
			}
		}
		for id := range st.live {
			if i, ok := byID[id]; ok {
				live[i] = Orca
			}
		}
		for id, t := range st.tabs {
			if i, ok := byID[id]; ok {
				merge(i, sessionMeta{source: Orca, name: t.name, pinned: t.pinned, archived: t.archived, open: !t.closed, group: t.group, groupID: t.groupID, order: t.order})
			}
		}
		if missing > 0 {
			o.NotRead = missing
			o.NotReadWhy = "listed in Orca's tabs, not in the agents' files"
			if gone == missing {
				o.NotReadWhy = "listed in Orca's tabs; their transcripts were deleted"
			}
		}
	}

	// T3 Code: the chats its store binds to the agents' own sessions.
	t3 := srcs[T3Code]
	t3.Installed = anyExists(t3Dirs(env)) || exists(env.Applications, "T3 Code (Alpha).app") || exists(env.Applications, "T3 Code.app")
	if t3.Installed && !t3.Off {
		st := readT3(env)
		t3.Problems = st.problems
		if !st.found {
			t3.Imported = false
			t3.Note = "T3 Code's store (userdata/statev2.sqlite) was not found, so its chats are not told apart yet. Sessions it ran through Codex or Claude Code are counted under them."
		}
		for id, m := range st.meta {
			if i, ok := byID[id]; ok {
				if app[i] == "" {
					app[i] = T3Code
				}
				merge(i, m)
			}
		}
	}

	ca, xa := srcs[ClaudeApp], srcs[CodexApp]
	ca.Installed = anyExists(claudeAppDirs(env)) || exists(env.Applications, "Claude.app")
	xa.Installed = anyExists(codexAppDirs(env)) || exists(env.Applications, "Codex.app")

	// Codex's own thread list: names, pins and archive of the threads Caprock
	// holds, which of them the Codex app started, and the threads whose
	// transcript is gone, which Caprock can only show as history.
	var history []HistoryThread
	if x := srcs[Codex]; !x.Off && x.Installed {
		cs := readCodexThreads(env, byID)
		x.Problems = append(x.Problems, cs.problems...)
		for id, m := range cs.meta {
			i := byID[id]
			if m.source == CodexApp && !xa.Off {
				if app[i] == "" {
					app[i] = CodexApp
				}
			} else {
				m.source = Codex
			}
			merge(i, m)
		}
		for _, h := range cs.gone {
			if h.Source == CodexApp && xa.Off {
				h.Source, h.SourceName = Codex, names[Codex]
			}
			history = append(history, h)
		}
		if n := len(cs.gone); n > 0 {
			x.NotRead = n
			x.NotReadWhy = "kept only in Codex's own database; their transcript files were deleted (shown as read-only history)"
		}
		if cs.desktop > 0 && !xa.Off {
			xa.NotRead = cs.desktop
			xa.NotReadWhy = x.NotReadWhy
			xa.Installed = true
		}
		if len(history) > HistoryMax {
			history = history[:HistoryMax]
		}
	}
	// The Codex app's projects: its table, in ~/.codex beside the threads, so
	// both switches must be on.
	var codexProjects []codexProject
	if x := srcs[Codex]; !x.Off && !xa.Off && x.Installed {
		var problems []string
		codexProjects, problems = readCodexProjects(env)
		xa.Problems = append(xa.Problems, problems...)
		if len(codexProjects) > 0 {
			xa.Installed = true
		}
	}

	// The Claude and Codex apps: the marker their agent wrote at the top of
	// its own transcript (Claude Code's entrypoint, Codex's originator).
	since := now.Add(-MarkerWindow).UnixMilli()
	if !ca.Off || !xa.Off {
		reads := 0
		for i, r := range env.Rows {
			if app[i] != "" || r.LastEventAt < since || r.TranscriptPath == "" {
				continue
			}
			want := (r.Agent == "claude" || r.Agent == "") && !ca.Off || r.Agent == "codex" && !xa.Off
			if !want {
				continue
			}
			origin, fresh := env.Origins.get(r.TranscriptPath)
			if !fresh {
				if reads >= maxMarkerReads {
					continue
				}
				reads++
				origin = env.Origins.read(r.TranscriptPath)
			}
			switch origin {
			case originClaudeDesktop:
				app[i] = ClaudeApp
			case originCodexDesktop:
				app[i] = CodexApp
			}
		}
		ca.CountedSince, xa.CountedSince = since, since
	}
	// Conductor and cmux: detected, not read.
	cd := srcs[Conductor]
	cd.Installed = anyExists(conductorDirs(env)) || exists(env.Applications, "Conductor.app")
	cd.Imported = false
	cd.Note = "Conductor keeps its own chat history, which Caprock does not read yet. Sessions it ran through Claude Code or Codex that those agents saved themselves are counted under them."
	cm := srcs[Cmux]
	cm.Installed = exists(env.Applications, "cmux.app") || anyExists(cmuxDirs(env))
	cm.Note = "A terminal: the agents it runs save their own sessions, and those are counted under each agent."
	for _, id := range []string{T3Code, Conductor, Cmux} {
		if srcs[id].Off {
			srcs[id].Installed = false
		}
	}

	for i, a := range app {
		if a == "" {
			continue
		}
		s := srcs[a]
		s.Sessions++
		s.Installed = true
		if env.Rows[i].LastEventAt >= weekAgo {
			s.Recent7d++
		}
	}

	rep := Report{At: now.UnixMilli(), Home: env.Home}
	for _, id := range Order {
		rep.Sources = append(rep.Sources, *srcs[id])
	}
	rep.Sessions = len(env.Rows)
	for _, r := range env.Rows {
		if r.LastEventAt >= weekAgo {
			rep.Recent7d++
		}
	}
	rep.Recent = recent(env, app, live, metas, weekAgo)
	rep.Open = openInOrca(env, app, live, metas)
	rep.History = history
	if rep.History == nil {
		rep.History = []HistoryThread{}
	}
	rep.Projects = offers(env, orcaRepos, codexProjects)
	if rep.Projects == nil {
		rep.Projects = []ProjectOffer{}
	}
	for i, m := range metas {
		if m.name != "" {
			rep.Names = append(rep.Names, NameCarry{SessionID: env.Rows[i].SessionID, Source: m.source, Name: m.name})
		}
	}
	sort.Slice(rep.Names, func(a, b int) bool { return rep.Names[a].SessionID < rep.Names[b].SessionID })
	return rep
}

// session is row i as the card shows it.
func session(env Env, i int, app []string, live map[int]string, metas map[int]sessionMeta) (Session, bool) {
	r := env.Rows[i]
	src := app[i]
	if src == "" {
		src = agentSource[r.Agent]
	}
	if src == "" {
		return Session{}, false
	}
	s := Session{
		SessionID: r.SessionID, Title: firstNonEmpty(r.Name, r.Title), Repo: firstNonEmpty(r.RepoPath, r.Project),
		Cwd: r.Cwd, Agent: firstNonEmpty(r.Agent, "claude"), Source: src, SourceName: names[src], LastActivity: r.LastEventAt,
	}
	if in, ok := live[i]; ok {
		s.Running, s.RunningIn = true, names[in]
	} else if ChecksProcess(s.Agent) && env.Procs != nil {
		// The same evidence the resume rule uses (api.resumeOther), so the
		// card and Continue never disagree: a process on it, or one that
		// could hold it while it has not ended.
		l := env.Procs.Check(s.Agent, r.Cwd, r.SessionID, r.NativeID)
		if l.State == Running || (l.State == CannotTell && r.Status != "ended") {
			s.Running, s.RunningIn = true, names[src]
		}
	} else if r.Status != "ended" && env.Now.UnixMilli()-r.LastEventAt < liveWindow.Milliseconds() {
		s.Running, s.RunningIn = true, names[src]
	}
	if m, ok := metas[i]; ok {
		s.Name, s.Pinned, s.Archived, s.Open, s.Group, s.GroupID = m.name, m.pinned, m.archived, m.open, m.group, m.groupID
	}
	return s, true
}

// recent is the card's list, all from the last seven days and none archived
// in the app that started it: what is running elsewhere first, then what is
// pinned there, then the newest.
func recent(env Env, app []string, live map[int]string, metas map[int]sessionMeta, weekAgo int64) []Session {
	var out []Session
	for i, r := range env.Rows {
		if r.LastEventAt < weekAgo || metas[i].archived {
			continue
		}
		if s, ok := session(env, i, app, live, metas); ok {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Running != out[b].Running {
			return out[a].Running
		}
		if out[a].Pinned != out[b].Pinned {
			return out[a].Pinned
		}
		if out[a].LastActivity != out[b].LastActivity {
			return out[a].LastActivity > out[b].LastActivity
		}
		return out[a].SessionID < out[b].SessionID
	})
	if len(out) > RecentMax {
		out = out[:RecentMax]
	}
	return out
}

// OpenMax bounds the set "Open what was open in Orca" brings back.
const OpenMax = 24

// openInOrca is what Orca's tabs showed, held by Caprock, workspace by
// workspace in Orca's own order, pinned tabs first in each.
func openInOrca(env Env, app []string, live map[int]string, metas map[int]sessionMeta) []Session {
	type item struct {
		s     Session
		order int
	}
	var items []item
	for i, m := range metas {
		if !m.open {
			continue
		}
		if s, ok := session(env, i, app, live, metas); ok {
			items = append(items, item{s, m.order})
		}
	}
	first := map[string]int{} // a workspace sits where its first tab does
	for _, it := range items {
		if o, ok := first[it.s.GroupID]; !ok || it.order < o {
			first[it.s.GroupID] = it.order
		}
	}
	sort.SliceStable(items, func(a, b int) bool {
		x, y := items[a], items[b]
		if x.s.GroupID != y.s.GroupID {
			return first[x.s.GroupID] < first[y.s.GroupID]
		}
		if x.s.Pinned != y.s.Pinned {
			return x.s.Pinned
		}
		return x.order < y.order
	})
	out := make([]Session, 0, len(items))
	for _, it := range items {
		out = append(out, it.s)
	}
	if len(out) > OpenMax {
		out = out[:OpenMax]
	}
	return out
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
