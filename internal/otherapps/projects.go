package otherapps

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Projects from other apps: the folders Orca and the Codex app list as
// projects, offered to become Caprock projects (.ai/28-other-apps.md
// § Projects). Nothing is added here: the offer lists them, and the person's
// one click adds them through POST /v1/projects, the same call "Add a
// project" makes. Only a name and a folder are read; never a setup command,
// a hook, an environment value or an account.
//
// What is offered:
//
//   - a folder that exists on this computer, and is not already a Caprock
//     project, listed or removed (Env.Known): a project the person removed in
//     Caprock is never offered again;
//   - from Orca, each local repository (repos[], kind git or folder), named as
//     Orca's project holding it names it (projects[].sourceRepoIds), else as
//     the repository; pinned when Orca pins its main workspace (the repository's
//     own folder, which is what a Caprock project is). A repository Orca hid,
//     or one on an SSH or other remote host, is not offered. Orca's other
//     workspaces are worktrees, which Caprock lists from git under the project;
//     Caprock has no pin or archive for a worktree, so those marks stay in Orca;
//   - from the Codex app, each row of its projects table (state_<n>.sqlite,
//     projects and project_roots), in its order, named as Codex names it; one
//     with several folders becomes one project of those repositories.
//
// A folder two apps both list is offered once, from the first (Orca).

// ProjectOffer is one project another app lists that Caprock does not have.
type ProjectOffer struct {
	Source     string `json:"source"`
	SourceName string `json:"source_name"`
	Name       string `json:"name"`
	// Path is the folder POST /v1/projects {"path"} adds; with Repos (two or
	// more), the repositories of one project, the first its home
	// (POST /v1/projects {"repos", "name"}).
	Path   string   `json:"path"`
	Repos  []string `json:"repos,omitempty"`
	Pinned bool     `json:"pinned,omitempty"`
}

// ProjectsMax bounds the offer.
const ProjectsMax = 200

type orcaRepoRow struct {
	ID              string          `json:"id"`
	Path            string          `json:"path"`
	DisplayName     string          `json:"displayName"`
	Kind            string          `json:"kind"`
	ConnectionID    *string         `json:"connectionId"`
	ExecutionHostID *string         `json:"executionHostId"`
	HiddenAt        json.RawMessage `json:"hiddenAt"`
}

type orcaProjectRow struct {
	DisplayName   string   `json:"displayName"`
	SourceRepoIDs []string `json:"sourceRepoIds"`
}

// orcaRepo is one local repository Orca lists, as the offer needs it.
type orcaRepo struct {
	name, path string
	pinned     bool
}

// readOrcaRepos reads Orca's repositories and projects (each element on its
// own, so one Orca changed does not lose the rest). wts is worktreeMeta.
func readOrcaRepos(name string, f orcaFile, wts map[string]orcaWorktree, st *orcaState) {
	if len(f.Repos) == 0 {
		return
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(f.Repos, &raws); err != nil {
		st.problems = append(st.problems, name+": its repositories are in a format Caprock does not know")
		return
	}
	projectName := map[string]string{}
	if len(f.Projects) > 0 {
		var prs []json.RawMessage
		if json.Unmarshal(f.Projects, &prs) == nil {
			for _, raw := range prs {
				var p orcaProjectRow
				if json.Unmarshal(raw, &p) != nil || strings.TrimSpace(p.DisplayName) == "" {
					continue
				}
				for _, id := range p.SourceRepoIDs {
					projectName[id] = strings.TrimSpace(p.DisplayName)
				}
			}
		}
	}
	bad := 0
	for _, raw := range raws {
		var r orcaRepoRow
		if json.Unmarshal(raw, &r) != nil {
			bad++
			continue
		}
		if r.Path == "" || !filepath.IsAbs(r.Path) || remoteHost(r) || hidden(r.HiddenAt) {
			continue
		}
		if r.Kind != "" && r.Kind != "git" && r.Kind != "folder" {
			continue
		}
		pinned := false
		for key, w := range wts {
			if w.IsPinned && !w.IsArchived && strings.HasPrefix(key, r.ID+"::") && samePath(worktreePath(key), r.Path) {
				pinned = true
			}
		}
		st.repos = append(st.repos, orcaRepo{
			name:   firstNonEmpty(projectName[r.ID], strings.TrimSpace(r.DisplayName)),
			path:   r.Path,
			pinned: pinned,
		})
	}
	if bad > 0 {
		st.problems = append(st.problems, fmt.Sprintf("%s: %d of its repositories are in a format Caprock does not know", name, bad))
	}
}

// remoteHost reports a repository Orca runs on another host.
func remoteHost(r orcaRepoRow) bool {
	if r.ConnectionID != nil && *r.ConnectionID != "" {
		return true
	}
	return r.ExecutionHostID != nil && *r.ExecutionHostID != "" && *r.ExecutionHostID != "local"
}

// hidden reports Orca's hiddenAt set to a time.
func hidden(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != "0"
}

// codexProject is one row of the Codex app's projects table.
type codexProject struct {
	name  string
	roots []string
}

// readCodexProjects reads the Codex app's projects, in its order. A Codex too
// old to have the table has none, which is not a problem.
func readCodexProjects(env Env) ([]codexProject, []string) {
	path := newest(filepath.Join(env.Home, ".codex", "state_*.sqlite"))
	if path == "" {
		return nil, nil
	}
	db, err := openReadOnly(path)
	if err != nil {
		return nil, []string{"Codex's project list: could not be opened"}
	}
	defer db.Close()
	ctx, cancel := queryCtx()
	defer cancel()
	var n int
	if db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('projects', 'project_roots')`).Scan(&n) != nil || n < 2 {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT p.id, COALESCE(p.name, ''), r.path FROM projects p
		JOIN project_roots r ON r.project_id = p.id
		ORDER BY p.position, p.id, r.position LIMIT ?`, ProjectsMax*4)
	if err != nil {
		return nil, []string{"Codex's project list: not in a format Caprock knows"}
	}
	defer rows.Close()
	var out []codexProject
	last := ""
	for rows.Next() {
		var id, name, root string
		if rows.Scan(&id, &name, &root) != nil {
			continue
		}
		if id != last || len(out) == 0 {
			out = append(out, codexProject{name: strings.TrimSpace(name)})
			last = id
		}
		if root != "" {
			out[len(out)-1].roots = append(out[len(out)-1].roots, root)
		}
	}
	var problems []string
	if rows.Err() != nil {
		problems = append(problems, "Codex's project list: stopped part way")
	}
	return out, problems
}

// offers is the projects to offer, from what was read, in order: Orca's
// pinned first, then Orca's, then the Codex app's.
func offers(env Env, orca []orcaRepo, codex []codexProject) []ProjectOffer {
	seen := map[string]bool{}
	take := func(dir string) (string, bool) {
		if !isDir(dir) {
			return "", false
		}
		root := filepath.Clean(dir)
		if env.Root != nil {
			if r := env.Root(root); r != "" {
				root = r
			}
		}
		key := root
		if env.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] || env.Known != nil && env.Known(root) {
			return "", false
		}
		seen[key] = true
		return root, true
	}
	var out []ProjectOffer
	for _, pass := range []bool{true, false} {
		for _, r := range orca {
			if r.pinned != pass {
				continue
			}
			if root, ok := take(r.path); ok {
				out = append(out, ProjectOffer{Source: Orca, SourceName: names[Orca], Name: firstNonEmpty(r.name, filepath.Base(root)), Path: root, Pinned: r.pinned})
			}
		}
	}
	for _, p := range codex {
		var roots []string
		for _, r := range p.roots {
			if root, ok := take(r); ok {
				roots = append(roots, root)
			}
		}
		if len(roots) == 0 {
			continue
		}
		o := ProjectOffer{Source: CodexApp, SourceName: names[CodexApp], Name: firstNonEmpty(p.name, filepath.Base(roots[0])), Path: roots[0]}
		if len(roots) > 1 {
			o.Repos = roots
		}
		out = append(out, o)
	}
	if len(out) > ProjectsMax {
		out = out[:ProjectsMax]
	}
	return out
}

func isDir(p string) bool {
	if p == "" || !filepath.IsAbs(p) {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
