package otherapps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Every name and path here is made up; nothing comes from a real HOME.

// projectsHome lays out a macOS HOME whose Orca and Codex app list projects.
func projectsHome(t *testing.T) (home string, dir func(string) string) {
	t.Helper()
	home = t.TempDir()
	dir = func(name string) string { return filepath.Join(home, "dev", name) }
	for _, n := range []string{"lantern", "kiln", "heron", "loom", "otter", "quarry", "mill-api", "mill-web"} {
		if err := os.MkdirAll(dir(n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	support := filepath.Join(home, "Library", "Application Support")
	orcaData := map[string]any{
		"schemaVersion": 1,
		"settings":      map[string]any{"agentDefaultEnv": map[string]any{"API_TOKEN": "TOKEN-SHOULD-NEVER-SHOW"}},
		"repos": []any{
			map[string]any{"id": "r-kiln", "path": dir("kiln"), "displayName": "kiln", "kind": "git",
				"hookSettings": map[string]any{"scripts": map[string]any{"setup": "SETUP-SHOULD-NEVER-SHOW"}}},
			map[string]any{"id": "r-lantern", "path": dir("lantern"), "displayName": "lantern", "kind": "git", "connectionId": nil},
			map[string]any{"id": "r-notes", "path": dir("heron"), "displayName": "Heron notes", "kind": "folder"},
			map[string]any{"id": "r-hidden", "path": dir("otter"), "displayName": "otter", "kind": "git", "hiddenAt": 1790000000000},
			map[string]any{"id": "r-remote", "path": "/srv/remote/quarry", "displayName": "quarry", "connectionId": "ssh-1"},
			map[string]any{"id": "r-gone", "path": dir("gone"), "displayName": "gone"},
			"not a repository",
		},
		"projects": []any{
			map[string]any{"id": "p-1", "displayName": "Lantern site", "sourceRepoIds": []string{"r-lantern", "r-remote"}},
		},
		"worktreeMeta": map[string]any{
			"r-lantern::" + dir("lantern"):                               map[string]any{"displayName": "lantern", "isPinned": true},
			"r-kiln::" + filepath.Join(home, "orca", "workspaces", "k1"): map[string]any{"isPinned": true, "orcaCreatedAt": 1},
		},
	}
	b, _ := json.Marshal(orcaData)
	write(t, filepath.Join(support, "orca", "profiles", "local-default", "orca-data.json"), string(b))
	// The Codex app's projects, as its state_5 migrations make the two tables.
	sqliteFile(t, filepath.Join(home, ".codex", "state_5.sqlite"),
		`CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT NOT NULL, metadata TEXT NOT NULL DEFAULT '{}', position INTEGER NOT NULL,
			created_at_ms INTEGER NOT NULL, updated_at_ms INTEGER NOT NULL)`,
		`CREATE TABLE project_roots (project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE, position INTEGER NOT NULL,
			path TEXT NOT NULL, PRIMARY KEY (project_id, position))`,
		`INSERT INTO projects VALUES ('c-mill', 'Mill', '{}', 2, 1, 1)`,
		`INSERT INTO projects VALUES ('c-loom', 'Loom', '{}', 0, 1, 1)`,
		`INSERT INTO projects VALUES ('c-kiln', 'Kiln (Codex)', '{}', 1, 1, 1)`,
		`INSERT INTO projects VALUES ('c-gone', 'Gone', '{}', 3, 1, 1)`,
		`INSERT INTO project_roots VALUES ('c-mill', 1, '`+dir("mill-web")+`')`,
		`INSERT INTO project_roots VALUES ('c-mill', 0, '`+dir("mill-api")+`')`,
		`INSERT INTO project_roots VALUES ('c-loom', 0, '`+dir("loom")+`')`,
		`INSERT INTO project_roots VALUES ('c-kiln', 0, '`+dir("kiln")+`')`,
		`INSERT INTO project_roots VALUES ('c-gone', 0, '`+dir("gone")+`')`,
	)
	return home, dir
}

func TestProjectsOffer(t *testing.T) {
	home, dir := projectsHome(t)
	rep := Scan(Env{Home: home, GOOS: "darwin", Now: now})
	want := []ProjectOffer{
		{Source: Orca, SourceName: "Orca", Name: "Lantern site", Path: dir("lantern"), Pinned: true},
		{Source: Orca, SourceName: "Orca", Name: "kiln", Path: dir("kiln")},
		{Source: Orca, SourceName: "Orca", Name: "Heron notes", Path: dir("heron")},
		{Source: CodexApp, SourceName: "Codex app", Name: "Loom", Path: dir("loom")},
		{Source: CodexApp, SourceName: "Codex app", Name: "Mill", Path: dir("mill-api"), Repos: []string{dir("mill-api"), dir("mill-web")}},
	}
	if !reflect.DeepEqual(rep.Projects, want) {
		t.Fatalf("offer:\n got %+v\nwant %+v", rep.Projects, want)
	}
	if p := source(t, rep, Orca).Problems; len(p) != 1 || !strings.Contains(p[0], "1 of its repositories") {
		t.Fatalf("Orca problems = %v, want the one broken repository named", p)
	}
	b, _ := json.Marshal(rep)
	for _, secret := range []string{"TOKEN-SHOULD-NEVER-SHOW", "SETUP-SHOULD-NEVER-SHOW", "/srv/remote"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("the report carries %q", secret)
		}
	}
}

// A folder Caprock has a project for, listed or removed, is not offered:
// removing a project is never undone by the offer. Root maps a folder to the
// one a project would have.
func TestProjectsOfferSkipsWhatCaprockHas(t *testing.T) {
	home, dir := projectsHome(t)
	removed := map[string]bool{dir("lantern"): true, dir("loom"): true}
	env := Env{Home: home, GOOS: "darwin", Now: now,
		Known: func(root string) bool { return removed[root] },
		Root: func(d string) string {
			if d == dir("heron") {
				return dir("loom") // as if heron sat inside loom's repository
			}
			return d
		},
	}
	var got []string
	for _, p := range Scan(env).Projects {
		got = append(got, p.Name)
	}
	if want := []string{"kiln", "Mill"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("offer = %v, want %v", got, want)
	}
}

// Each switch turns its offer off; Codex's own switch turns off the Codex
// app's too, since the table is in Codex's folder.
func TestProjectsOfferFollowsTheSwitches(t *testing.T) {
	home, _ := projectsHome(t)
	for _, c := range []struct {
		off  string
		want []string
	}{
		{Orca, []string{CodexApp, CodexApp, CodexApp}}, // kiln now from Codex
		{CodexApp, []string{Orca, Orca, Orca}},
		{Codex, []string{Orca, Orca, Orca}},
	} {
		var got []string
		for _, p := range Scan(Env{Home: home, GOOS: "darwin", Now: now, Off: map[string]bool{c.off: true}}).Projects {
			got = append(got, p.Source)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s off: offer from %v, want %v", c.off, got, c.want)
		}
	}
}

func TestProjectsOfferToleratesChangedFiles(t *testing.T) {
	home := t.TempDir()
	support := filepath.Join(home, "Library", "Application Support", "orca")
	write(t, filepath.Join(support, "orca-data.json"), `{"repos": {"not": "a list"}, "projects": 3}`)
	sqliteFile(t, filepath.Join(home, ".codex", "state_5.sqlite"), `CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT)`)
	rep := Scan(Env{Home: home, GOOS: "darwin", Now: now})
	if len(rep.Projects) != 0 {
		t.Fatalf("offer = %+v, want none", rep.Projects)
	}
	if p := source(t, rep, Orca).Problems; len(p) != 1 || !strings.Contains(p[0], "repositories") {
		t.Fatalf("Orca problems = %v", p)
	}
	if p := source(t, rep, CodexApp).Problems; len(p) != 0 {
		t.Fatalf("a Codex without project_roots is no problem; got %v", p)
	}
	if rep.Projects == nil {
		t.Fatal("projects must be an empty list, not null")
	}
}
