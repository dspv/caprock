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
// only Orca knows is which of them it started. Its state file,
// <userData>/profiles/<profile>/orca-data.json (seen with Orca 1.4.224, schema
// version 1), says that in four places, each read here on its own so a
// change to one does not lose the others:
//
//   - workspaceSession.tabsByWorktree[*][*].aiVaultTitle.sessionId: the agent
//     session an open tab shows;
//   - workspaceSession.sleepingAgentSessionsByPaneKey[*].providerSession: the
//     agent session a pane held, with its transcript path;
//   - claudeLivePtySessionIds: Claude Code sessions live in an Orca pane now;
//   - worktreeMeta: keyed "<repo id>::<path>", with orcaCreatedAt on the
//     worktrees Orca created itself.
//
// The file also holds Orca's settings, among them environment values and a
// cookie. Nothing of those is decoded: the decoder is given only the fields
// above and skips the rest. Orca's format changes often, so every part is
// optional and a part that no longer parses is named, not fatal.

// maxOrcaFile bounds the state file read (seen at under 1 MB).
const maxOrcaFile = 64 << 20

type orcaState struct {
	sessions    map[string]struct{}
	transcripts map[string]string
	live        map[string]struct{}
	worktrees   []string
	problems    []string
}

type orcaFile struct {
	WorkspaceSession json.RawMessage `json:"workspaceSession"`
	WorktreeMeta     json.RawMessage `json:"worktreeMeta"`
	LivePty          json.RawMessage `json:"claudeLivePtySessionIds"`
}

type orcaWorkspace struct {
	TabsByWorktree map[string][]struct {
		AIVaultTitle *struct {
			SessionID string `json:"sessionId"`
		} `json:"aiVaultTitle"`
	} `json:"tabsByWorktree"`
	Sleeping map[string]struct {
		ProviderSession *struct {
			ID             string `json:"id"`
			TranscriptPath string `json:"transcriptPath"`
		} `json:"providerSession"`
	} `json:"sleepingAgentSessionsByPaneKey"`
}

type orcaWorktree struct {
	OrcaCreatedAt json.Number `json:"orcaCreatedAt"`
}

func readOrca(env Env) orcaState {
	st := orcaState{sessions: map[string]struct{}{}, transcripts: map[string]string{}, live: map[string]struct{}{}}
	for _, dir := range orcaDirs(env) {
		files, _ := filepath.Glob(filepath.Join(dir, "profiles", "*", "orca-data.json"))
		if exists(dir, "orca-data.json") {
			files = append(files, filepath.Join(dir, "orca-data.json"))
		}
		sort.Strings(files)
		for _, f := range files {
			readOrcaFile(f, &st)
		}
	}
	return st
}

func readOrcaFile(path string, st *orcaState) {
	name := "Orca's " + filepath.Base(path)
	fi, err := os.Stat(path)
	if err != nil {
		st.problems = append(st.problems, name+": "+plainErr(err))
		return
	}
	if fi.Size() > maxOrcaFile {
		st.problems = append(st.problems, fmt.Sprintf("%s: larger than %d MB, not read", name, maxOrcaFile>>20))
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		st.problems = append(st.problems, name+": "+plainErr(err))
		return
	}
	var f orcaFile
	if err := json.Unmarshal(b, &f); err != nil {
		st.problems = append(st.problems, name+": not in a format Caprock knows")
		return
	}
	if len(f.WorkspaceSession) > 0 {
		var ws orcaWorkspace
		if err := json.Unmarshal(f.WorkspaceSession, &ws); err != nil {
			st.problems = append(st.problems, name+": its open tabs are in a format Caprock does not know")
		} else {
			for _, tabs := range ws.TabsByWorktree {
				for _, t := range tabs {
					if t.AIVaultTitle != nil && t.AIVaultTitle.SessionID != "" {
						st.sessions[t.AIVaultTitle.SessionID] = struct{}{}
					}
				}
			}
			for _, s := range ws.Sleeping {
				if p := s.ProviderSession; p != nil && p.ID != "" {
					st.sessions[p.ID] = struct{}{}
					if p.TranscriptPath != "" {
						st.transcripts[p.ID] = p.TranscriptPath
					}
				}
			}
		}
	}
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
	if len(f.WorktreeMeta) > 0 {
		var meta map[string]json.RawMessage
		if err := json.Unmarshal(f.WorktreeMeta, &meta); err != nil {
			st.problems = append(st.problems, name+": its worktrees are in a format Caprock does not know")
		}
		for key, raw := range meta {
			var w orcaWorktree
			if json.Unmarshal(raw, &w) != nil || w.OrcaCreatedAt == "" {
				continue // a worktree Orca did not create: no claim on it
			}
			i := strings.LastIndex(key, "::")
			if i < 0 {
				continue
			}
			if p := key[i+2:]; filepath.IsAbs(p) {
				st.worktrees = append(st.worktrees, p)
			}
		}
	}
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
