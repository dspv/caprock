package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/dspv/caprock/internal/mcp"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
)

// teamMCPInstructions is added to the MCP server's instructions on a computer
// in a team, and only there (ADR-120: nothing of Teams before enrolment).
const teamMCPInstructions = " This computer is in a Caprock Teams team: team_rules lists the rules its admin set for a repository; follow them. search_memories and current_decisions also return team_memories: what the team decided or found out, approved by a person on its server; where one disagrees with a memory of the user's own, ask the user which holds."

// teamMCPTools are the Teams tools, registered only while this computer is
// enrolled: a solo install's tool list is unchanged. The list is read when
// the agent starts `caprock mcp`, so a session begun before joining sees
// them from its next start.
func teamMCPTools(dataDir, cwd string) []mcp.Tool {
	if !team.Enrolled(dataDir) {
		return nil
	}
	return []mcp.Tool{{
		Name:  "team_rules",
		Title: "Team rules",
		Description: "The rules your Caprock Teams admin set for a repository, every one of them " +
			"(a session start carries only as many as fit). Rules naming this repository come first, then the team-wide ones.",
		Schema: map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
			"repo": map[string]any{"type": "string", "description": "A directory inside the repository; defaults to the directory this server was started in."},
		}},
		Call: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Repo string `json:"repo"`
			}
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &a)
			}
			dir := strings.TrimSpace(a.Repo)
			if dir == "" {
				dir = cwd
			}
			if !filepath.IsAbs(dir) && cwd != "" {
				dir = filepath.Join(cwd, dir)
			}
			st, err := team.Load(dataDir)
			if errors.Is(err, team.ErrNotEnrolled) {
				return map[string]any{"rules": []any{}, "note": "This computer is no longer in a team."}, nil
			}
			if err != nil {
				return nil, err
			}
			if !st.Receive {
				return map[string]any{"rules": []any{}, "note": "Team rules are switched off on this computer (caprock team set receive on)."}, nil
			}
			rs, err := team.LoadRules(dataDir)
			if err != nil {
				return nil, err
			}
			repo := ""
			if root := store.RepoFromCwd(dir).Root; root != "" {
				repo = team.RealGit().Remote(ctx, root)
			}
			if team.ExcludedHere(st, repo, dir) {
				return map[string]any{"rules": []any{}, "note": "This repository is excluded from the team on this computer."}, nil
			}
			out := []map[string]any{}
			for _, r := range team.RulesFor(rs.Rules, repo) {
				scope := "every repository"
				if len(r.Repos) > 0 {
					scope = "this repository"
				}
				out = append(out, map[string]any{"title": r.Title, "text": r.Text, "applies_to": scope, "author": r.Author})
			}
			return map[string]any{"team": st.Team, "repository": repo, "rules": out}, nil
		},
	}}
}
