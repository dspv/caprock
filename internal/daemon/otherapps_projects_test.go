package daemon

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// The projects offer never brings back a project the person removed: a
// listed or removed project's folder, or a member repository, is known.
func TestProjectFoldersKnowsListedAndRemovedProjects(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	base := t.TempDir()
	dir := func(n string) string {
		p := filepath.Join(base, n)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	listed, removed, member, fresh := dir("listed"), dir("removed"), dir("member"), dir("fresh")
	link := filepath.Join(base, "link-to-removed")
	if err := os.Symlink(removed, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	db := st.DB()
	if _, _, err := store.InsertProject(ctx, db, store.Project{Root: listed, Name: "listed", Kind: store.ProjectKindFolder, Source: store.ProjectSourceFolder, AddedAt: 1}); err != nil {
		t.Fatal(err)
	}
	p, _, err := store.InsertProject(ctx, db, store.Project{Root: removed, Name: "removed", Kind: store.ProjectKindFolder, Source: store.ProjectSourceFolder, AddedAt: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ArchiveProject(ctx, db, p.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetProjectRepos(ctx, db, p.ID, []string{member}, 3); err != nil {
		t.Fatal(err)
	}
	root, known := projectFolders(ctx, db)
	for path, want := range map[string]bool{listed: true, removed: true, link: true, member: true, fresh: false} {
		if got := known(root(path)); got != want {
			t.Errorf("known(%s) = %v, want %v", filepath.Base(path), got, want)
		}
	}
}
