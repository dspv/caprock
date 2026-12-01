package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

func TestTeamMCPToolOnlyInATeam(t *testing.T) {
	dir := t.TempDir()
	if got := teamMCPTools(dir, dir); got != nil {
		t.Fatalf("a solo install has Teams tools: %v", got)
	}
	if err := team.Save(dir, team.State{Server: "https://t.example", MachineID: "m", Team: "Platform", Receive: true}); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(team.Rules{Version: "v", Rules: []teamapi.Rule{{ID: "r", Title: "T", Text: "Rule text."}}})
	_ = os.WriteFile(filepath.Join(dir, team.RulesFile), b, 0o600)
	tools := teamMCPTools(dir, dir)
	if len(tools) != 1 || tools[0].Name != "team_rules" {
		t.Fatalf("tools = %v", tools)
	}
	out, err := tools[0].Call(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	var v struct {
		Team  string `json:"team"`
		Rules []struct {
			Text string `json:"text"`
		} `json:"rules"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.Team != "Platform" || len(v.Rules) != 1 || v.Rules[0].Text != "Rule text." {
		t.Errorf("answer = %s", raw)
	}
}
