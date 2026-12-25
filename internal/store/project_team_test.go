package store

import (
	"context"
	"testing"
)

// A team is kept in its order and replaced whole; an empty list removes it.
// Team sessions are live until their session ends; one not yet in sessions
// counts as live (it is starting).
func TestProjectTeam(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	db := s.DB()
	p, _, err := InsertProject(ctx, db, Project{Root: "/w/site", Name: "site", Kind: "folder", Source: "folder", AddedAt: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ProjectTeam(ctx, db, p.ID); err != nil || len(got) != 0 {
		t.Fatalf("no team yet: %v %v", got, err)
	}
	team := []TeamMember{{Agent: "codex", Role: " data scraping, content "}, {Agent: "claude", Role: "landing pages and deploy", Lead: true}}
	if err := SetProjectTeam(ctx, db, p.ID, team); err != nil {
		t.Fatal(err)
	}
	got, err := ProjectTeam(ctx, db, p.ID)
	if err != nil || len(got) != 2 || got[0].Agent != "codex" || got[0].Role != "data scraping, content" || got[0].Lead || !got[1].Lead {
		t.Fatalf("team: %+v %v", got, err)
	}
	if err := SetProjectTeam(ctx, db, 9999, team); err == nil {
		t.Fatal("a team for a project that does not exist")
	}

	if err := AddTeamSession(ctx, db, TeamSession{SessionID: "lead-1", ProjectID: p.ID, Agent: "claude", Kind: TeamLead, StartedAt: 10}); err != nil {
		t.Fatal(err)
	}
	if err := AddTeamSession(ctx, db, TeamSession{SessionID: "mate-1", ProjectID: p.ID, Agent: "codex", Role: "content", Kind: TeamTeammate, StartedBy: "lead-1", StartedAt: 20}); err != nil {
		t.Fatal(err)
	}
	if err := AddTeamSession(ctx, db, TeamSession{SessionID: "x", ProjectID: p.ID, Kind: "boss"}); err == nil {
		t.Fatal("a kind that is neither lead nor teammate")
	}
	if err := UpsertSession(ctx, db, "lead-1", SessionPatch{Cwd: "/w/site"}); err != nil {
		t.Fatal(err)
	}
	live, err := LiveTeamSessions(ctx, db, p.ID)
	if err != nil || len(live) != 2 || live[0].SessionID != "lead-1" || live[1].StartedBy != "lead-1" {
		t.Fatalf("live: %+v %v", live, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE sessions SET status = 'ended' WHERE session_id = 'lead-1'`); err != nil {
		t.Fatal(err)
	}
	live, _ = LiveTeamSessions(ctx, db, p.ID)
	if len(live) != 1 || live[0].SessionID != "mate-1" {
		t.Fatalf("an ended lead is not live: %+v", live)
	}
	ts, ok, err := GetTeamSession(ctx, db, "mate-1")
	if err != nil || !ok || ts.Kind != TeamTeammate || ts.Role != "content" {
		t.Fatalf("get: %+v %v %v", ts, ok, err)
	}
	if _, ok, err := GetTeamSession(ctx, db, "nobody"); ok || err != nil {
		t.Fatalf("unknown session: %v %v", ok, err)
	}

	if err := SetProjectTeam(ctx, db, p.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := ProjectTeam(ctx, db, p.ID); len(got) != 0 {
		t.Fatalf("an empty list removes the team: %+v", got)
	}
}
