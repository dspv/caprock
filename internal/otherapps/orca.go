package otherapps

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Orca (github.com/stablyai/orca) runs Claude Code, Codex, OpenCode and
// others in terminals it opens, each in a worktree it can create. The agents
// save their sessions in their own folders, which Caprock reads already; what
// only Orca knows is which of them it started, what it calls them, and how
// they are organised. Its state file,
// <userData>/profiles/<profile>/orca-data.json (seen with Orca 1.4.224, schema
// version 1; field meanings from its source, src/shared/worktree/meta-types.ts
// and src/shared/workspace-layout/terminal-tab-types.ts), says that in four
// places, each read here on its own so a change to one does not lose the
// others:
//
//   - workspaceSession.tabsByWorktree[worktree id][]: the open tabs, each with
//     the agent session it shows (aiVaultTitle.sessionId), Orca's name for it
//     (customTitle, the user's; else aiVaultTitle.title) and isPinned;
//   - workspaceSession.sleepingAgentSessionsByPaneKey[*]: the agent session a
//     pane of a tab held (providerSession), with its tab and transcript path;
//   - claudeLivePtySessionIds: Claude Code sessions live in an Orca pane now;
//   - worktreeMeta[worktree id]: displayName, isPinned, isArchived and, on the
//     worktrees Orca created itself, orcaCreatedAt. The id is
//     "<repo id>::<path>".
//
// The file also holds Orca's settings, among them environment values and a
// cookie, and each pane's launch environment. Nothing of those is decoded:
// the decoder is given only the fields above and skips the rest. Orca's
// format changes often, so every part is optional and a part that no longer
// parses is named, not fatal.
//
// Since Orca 1.4.214 the same state lives in SQLite (orcadb.go) and the JSON
// file, where there still is one, is the copy Orca imported once: a profile
// with a profile-state.db is read from it alone.

// maxOrcaFile bounds the state file read (seen at under 1 MB).
const maxOrcaFile = 64 << 20

type orcaState struct {
	sessions    map[string]struct{}
	transcripts map[string]string
	live        map[string]struct{}
	worktrees   []string // paths of the worktrees Orca created
	// tabs is each session an open tab or one of its panes holds, with
	// what Orca calls it and the workspace it sits in.
	tabs map[string]orcaTab
	// repos is Orca's local repositories, for the projects offer.
	repos    []orcaRepo
	problems []string
}

type orcaTab struct {
	name, group, groupID string
	pinned, archived     bool
	// closed: no tab shows it now (a chat of Orca's, or an earlier
	// conversation of one).
	closed bool
	order  int
}

type orcaFile struct {
	WorkspaceSession json.RawMessage `json:"workspaceSession"`
	WorktreeMeta     json.RawMessage `json:"worktreeMeta"`
	LivePty          json.RawMessage `json:"claudeLivePtySessionIds"`
	// Repos and Projects are Orca's repositories and the projects grouping
	// them (src/shared/repository/repo-types.ts, project/project-types.ts):
	// only ids, paths, names, kind, host and hidden are decoded (projects.go).
	Repos    json.RawMessage `json:"repos"`
	Projects json.RawMessage `json:"projects"`
}

type orcaTabRow struct {
	ID           string  `json:"id"`
	WorktreeID   string  `json:"worktreeId"`
	CustomTitle  *string `json:"customTitle"`
	IsPinned     bool    `json:"isPinned"`
	SortOrder    float64 `json:"sortOrder"`
	AIVaultTitle *struct {
		SessionID string `json:"sessionId"`
		Title     string `json:"title"`
	} `json:"aiVaultTitle"`
}

type orcaWorkspace struct {
	TabsByWorktree map[string][]orcaTabRow `json:"tabsByWorktree"`
	Sleeping       map[string]struct {
		TabID           string `json:"tabId"`
		ProviderSession *struct {
			ID             string `json:"id"`
			TranscriptPath string `json:"transcriptPath"`
		} `json:"providerSession"`
	} `json:"sleepingAgentSessionsByPaneKey"`
}

type orcaWorktree struct {
	DisplayName   string      `json:"displayName"`
	IsPinned      bool        `json:"isPinned"`
	IsArchived    bool        `json:"isArchived"`
	OrcaCreatedAt json.Number `json:"orcaCreatedAt"`
}

func readOrca(env Env) orcaState {
	st := orcaState{sessions: map[string]struct{}{}, transcripts: map[string]string{}, live: map[string]struct{}{}, tabs: map[string]orcaTab{}}
	for _, dir := range orcaDirs(env) {
		profiles, _ := filepath.Glob(filepath.Join(dir, "profiles", "*"))
		sort.Strings(profiles)
		wts := map[string]orcaWorktree{}
		for _, p := range append(profiles, dir) {
			var got map[string]orcaWorktree
			switch {
			case exists(p, orcaProfileDB):
				got = readOrcaProfileDB(filepath.Join(p, orcaProfileDB), &st)
			case exists(p, "orca-data.json"):
				got = readOrcaFile(filepath.Join(p, "orca-data.json"), &st)
			}
			for k, w := range got {
				wts[k] = w
			}
		}
		if exists(dir, orcaChatsDB) {
			readOrcaChats(filepath.Join(dir, orcaChatsDB), wts, &st)
		}
	}
	return st
}

func readOrcaFile(path string, st *orcaState) map[string]orcaWorktree {
	name := "Orca's " + filepath.Base(path)
	fi, err := os.Stat(path)
	if err != nil {
		st.problems = append(st.problems, name+": "+plainErr(err))
		return nil
	}
	if fi.Size() > maxOrcaFile {
		st.problems = append(st.problems, fmt.Sprintf("%s: larger than %d MB, not read", name, maxOrcaFile>>20))
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		st.problems = append(st.problems, name+": "+plainErr(err))
		return nil
	}
	var f orcaFile
	if err := json.Unmarshal(b, &f); err != nil {
		st.problems = append(st.problems, name+": not in a format Caprock knows")
		return nil
	}
	return readOrcaState(name, f, st)
}

// readOrcaState takes what Caprock uses out of one profile's state, and
// returns its worktrees by id.
func readOrcaState(name string, f orcaFile, st *orcaState) map[string]orcaWorktree {
	// Worktrees first: a tab takes its workspace's name, pin and archive.
	wts := map[string]orcaWorktree{}
	if len(f.WorktreeMeta) > 0 {
		var meta map[string]json.RawMessage
		if err := json.Unmarshal(f.WorktreeMeta, &meta); err != nil {
			st.problems = append(st.problems, name+": its worktrees are in a format Caprock does not know")
		}
		bad := 0
		for key, raw := range meta {
			var w orcaWorktree
			if json.Unmarshal(raw, &w) != nil {
				bad++
				continue
			}
			wts[key] = w
			if w.OrcaCreatedAt == "" {
				continue // a worktree Orca did not create: no claim on it
			}
			if p := worktreePath(key); filepath.IsAbs(p) {
				st.worktrees = append(st.worktrees, p)
			}
		}
		if bad > 0 {
			st.problems = append(st.problems, fmt.Sprintf("%s: %d of its worktrees are in a format Caprock does not know", name, bad))
		}
	}
	if len(f.WorkspaceSession) > 0 {
		var ws orcaWorkspace
		if err := json.Unmarshal(f.WorkspaceSession, &ws); err != nil {
			st.problems = append(st.problems, name+": its open tabs are in a format Caprock does not know")
		} else {
			readOrcaTabs(ws, wts, st)
		}
	}
	readOrcaRepos(name, f, wts, st)
	if len(f.LivePty) > 0 {
		var ids []string
		if err := json.Unmarshal(f.LivePty, &ids); err != nil {
			st.problems = append(st.problems, name+": its live sessions are in a format Caprock does not know")
		}
		for _, id := range ids {
			if id != "" {
				st.live[id] = struct{}{}
				st.sessions[id] = struct{}{}
			}
		}
	}
	return wts
}

func readOrcaTabs(ws orcaWorkspace, wts map[string]orcaWorktree, st *orcaState) {
	byTab := map[string]orcaTab{}
	keys := make([]string, 0, len(ws.TabsByWorktree))
	for k := range ws.TabsByWorktree {
		keys = append(keys, k)
	}
	// Pinned workspaces first, as Orca's sidebar shows them; then by id so
	// the order is the same at every scan.
	sort.Slice(keys, func(i, j int) bool {
		pi, pj := wts[keys[i]].IsPinned, wts[keys[j]].IsPinned
		if pi != pj {
			return pi
		}
		return keys[i] < keys[j]
	})
	n := 0
	for _, key := range keys {
		for _, t := range ws.TabsByWorktree[key] {
			wid := firstNonEmpty(t.WorktreeID, key)
			w := wts[wid]
			tab := orcaTab{
				group:    firstNonEmpty(w.DisplayName, filepath.Base(worktreePath(wid))),
				groupID:  wid,
				pinned:   t.IsPinned,
				archived: w.IsArchived,
				order:    n,
			}
			n++
			if t.CustomTitle != nil {
				tab.name = strings.TrimSpace(*t.CustomTitle)
			}
			if t.AIVaultTitle != nil {
				if tab.name == "" {
					tab.name = strings.TrimSpace(t.AIVaultTitle.Title)
				}
				if id := t.AIVaultTitle.SessionID; id != "" {
					st.sessions[id] = struct{}{}
					st.tabs[id] = tab
				}
			}
			if t.ID != "" {
				byTab[t.ID] = tab
			}
		}
	}
	for _, s := range ws.Sleeping {
		p := s.ProviderSession
		if p == nil || p.ID == "" {
			continue
		}
		st.sessions[p.ID] = struct{}{}
		if p.TranscriptPath != "" {
			st.transcripts[p.ID] = p.TranscriptPath
		}
		if tab, ok := byTab[s.TabID]; ok {
			if _, named := st.tabs[p.ID]; !named {
				st.tabs[p.ID] = tab
			}
		}
	}
}

// worktreePath is the path part of Orca's "<repo id>::<path>" worktree id.
func worktreePath(id string) string {
	if i := strings.LastIndex(id, "::"); i >= 0 {
		return id[i+2:]
	}
	return id
}

// plainErr is an error without the path, which the caller names already.
func plainErr(err error) string {
	switch {
	case os.IsPermission(err):
		return "no permission to read it"
	case os.IsNotExist(err):
		return "gone while reading"
	}
	return "could not be read"
}
