package mcp

import (
	"context"
	"path"
	"strings"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// The team's layer of an answer (contract 1.6): what a Caprock Teams server's
// maintainers approved, beside the user's own memories and never among them.
// Nothing of it appears on a computer in no team.

// teamHits is how many team memories an answer carries: each is whole, there
// being no second call to read one in full.
const teamHits = 5

type teamMemory struct {
	Kind         string   `json:"kind"`
	Title        string   `json:"title"`
	Text         string   `json:"text"`
	AppliesTo    []string `json:"applies_to,omitempty"` // repositories; absent: every one
	ChangedAt    string   `json:"changed_at"`
	SupersededBy string   `json:"superseded_by,omitempty"` // the title of what replaced it
	// Conflicts are the team memories that say otherwise, whole: a maintainer
	// has not settled which holds.
	Conflicts []teamConflict `json:"conflicts,omitempty"`
}

type teamConflict struct {
	Title  string `json:"title"`
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

type teamAnswer struct {
	Team     string
	Memories []teamMemory
}

// teamLayer is the enrolment and its memories; ok false in no team, with
// Receive off, or in a folder the user excluded from the team.
func (t *tools) teamLayer() (st team.State, all []teamapi.Memory, ok bool) {
	if t.dataDir == nil {
		return st, nil, false
	}
	dir, err := t.dataDir()
	if err != nil {
		return st, nil, false
	}
	st, err = team.Load(dir)
	if err != nil || !st.Receive || team.ExcludedHere(st, "", t.cwd) {
		return st, nil, false
	}
	ms, err := team.LoadMemories(dir)
	return st, ms.Memories, err == nil && len(ms.Memories) > 0
}

func teamOut(st team.State, all, hits []teamapi.Memory) teamAnswer {
	by := map[string]teamapi.Memory{}
	for _, m := range all {
		by[m.ID] = m
	}
	a := teamAnswer{Team: st.Team}
	for _, m := range hits {
		o := teamMemory{Kind: m.Kind, Title: m.Title, Text: m.Text, AppliesTo: m.Repos, ChangedAt: when(m.UpdatedAt)}
		if m.SupersededBy != "" {
			if o.SupersededBy = by[m.SupersededBy].Title; o.SupersededBy == "" {
				o.SupersededBy = "a newer team memory"
			}
		}
		for _, c := range m.Conflicts {
			if x, ok := by[c.Memory]; ok {
				o.Conflicts = append(o.Conflicts, teamConflict{Title: x.Title, Text: x.Text, Reason: c.Reason})
			}
		}
		a.Memories = append(a.Memories, o)
	}
	return a
}

// ofProject reports whether m names a repository called project, or every
// repository.
func ofProject(m teamapi.Memory, project string) bool {
	if project == "" || len(m.Repos) == 0 {
		return true
	}
	for _, r := range m.Repos {
		if strings.EqualFold(strings.TrimSuffix(path.Base(strings.TrimSuffix(r, "/")), ".git"), project) {
			return true
		}
	}
	return false
}

func only(in []teamapi.Memory, keep func(teamapi.Memory) bool) []teamapi.Memory {
	var out []teamapi.Memory
	for _, m := range in {
		if keep(m) {
			out = append(out, m)
		}
	}
	return out
}

func (t *tools) teamFound(query, project string) teamAnswer {
	st, all, ok := t.teamLayer()
	if !ok {
		return teamAnswer{}
	}
	mine := only(all, func(m teamapi.Memory) bool { return ofProject(m, project) })
	return teamOut(st, all, team.SearchMemories(mine, query, teamHits))
}

// teamDecisions are the team's current decisions and conventions for a
// project: by its repository's address where the server was started, by name
// for one the caller named.
func (t *tools) teamDecisions(ctx context.Context, project string, named bool) teamAnswer {
	st, all, ok := t.teamLayer()
	if !ok {
		return teamAnswer{}
	}
	in := func(m teamapi.Memory) bool { return ofProject(m, project) }
	if !named {
		if root := store.RepoFromCwd(t.cwd).Root; root != "" {
			repo := team.RealGit().Remote(ctx, root)
			if team.ExcludedHere(st, repo, t.cwd) {
				return teamAnswer{}
			}
			in = func(m teamapi.Memory) bool { return team.AppliesIn(m, repo) }
		}
	}
	hits := only(team.CurrentMemories(all), func(m teamapi.Memory) bool { return m.Kind != teamapi.MemoryFinding && in(m) })
	return teamOut(st, all, hits[:min(len(hits), 4*teamHits)])
}

func noteTeam(res map[string]any, a teamAnswer) {
	if len(a.Memories) == 0 {
		return
	}
	out := map[string]any{"layer": "team", "team": a.Team, "memories": a.Memories}
	for _, m := range a.Memories {
		if len(m.Conflicts) > 0 {
			out["note"] = "Some of these contradict each other (conflicts) and the team has not settled which holds. Ask the user; do not pick one."
			break
		}
	}
	res["team_memories"] = out
}
