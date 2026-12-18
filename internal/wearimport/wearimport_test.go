package wearimport

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

const lifelogMD = "# Planning the Lisbon trip\n\n## Flights compared\n\n### The morning one is cheaper\n\n> [1](#startMs=1736933400000&endMs=1736933405000): secret words said aloud\n> [2](#startMs=1736933406000&endMs=1736933407000): yes\n"

const beeConversationMD = `# Conversation 41

- start_time: 2026-05-02T10:00:00.000Z
- end_time: n/a
- device_type: bee
- state: COMPLETED
- created_at: 2026-05-02T10:00:00.000Z
- updated_at: 2026-05-02T10:30:00.000Z

## Short Summary

The roofer's quote for the repair

## Summary

## Key points
The roofer can start in June and wants half of the money first.

## Primary Location

- 1 Secret Street (10.0000, 20.0000)

## Suggested Links

- (none)

## Transcriptions

### Transcription 7
- realtime: false

- Speaker 1: secret words said aloud
`

const beeFactsMD = "# Facts\n\n## Confirmed\n\n- Plays the cello [music, home] (2026-04-01T08:00:00.000Z, id 5)\n- Has two sons (Ben, Tom) (2026-04-02T08:00:00.000Z, id 6)\n\n## Pending\n\n- Might like jazz (2026-04-03T08:00:00.000Z, id 7)\n"

func archive(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "export.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, text := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParse(t *testing.T) {
	src, items := Parse("lifelogs/2025/01/15/2025-01-15_09h30m00s_Old-title.md", []byte(lifelogMD))
	if src != store.ImportedFromLimitless || len(items) != 1 || items[0] != (store.ImportItem{ID: "2025-01-15T09:30:00", Title: "Planning the Lisbon trip",
		Body: "Flights compared\n- The morning one is cheaper", At: 1736933400000}) {
		t.Fatalf("lifelog %s %+v", src, items)
	}
	src, items = Parse(`bee-sync\conversations\2026-05-02\41.md`, []byte(strings.ReplaceAll(beeConversationMD, "\n", "\r\n")))
	if src != store.ImportedFromBee || len(items) != 1 || items[0].ID != "c41" || items[0].Title != "The roofer's quote for the repair" ||
		!strings.HasSuffix(items[0].Body, "half of the money first.") || strings.Contains(items[0].Body, "ecret") ||
		items[0].At != time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("bee conversation %s %+v", src, items)
	}
	src, items = Parse("facts.md", []byte(beeFactsMD))
	if src != store.ImportedFromBee || len(items) != 2 || items[0].Title != "Plays the cello" || items[0].ID != "f5" || items[1].Title != "Has two sons (Ben, Tom)" {
		t.Fatalf("bee facts %s %+v", src, items)
	}
	for _, other := range []string{"# Todos\n\n## Open\n\n- Call\n", "# Notes\n\nHello", ""} {
		if _, items := Parse("todos.md", []byte(other)); len(items) != 0 {
			t.Fatalf("%q read as %+v", other, items)
		}
	}
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	all := map[string]string{
		"e/lifelogs/2025-01-15_09h30m00s_A.md":   lifelogMD,
		"__MACOSX/e/._2025-01-15_09h30m00s_A.md": "junk",
		"e/lifelogs/2025-01-16_09h30m00s_B.md":   "# Hi\n",
		"e/bee-sync/conversations/d/41.md":       beeConversationMD,
		"e/bee-sync/facts.md":                    beeFactsMD,
		"e/audio/1.ogg":                          "OggS",
	}
	run := func(files map[string]string) Result {
		t.Helper()
		r, err := Import(ctx, st, archive(t, files), "export.zip", now)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := run(all)
	if r.Sources["limitless"] != (store.ImportSaved{Added: 1, Skipped: 1}) || r.Sources["bee"] != (store.ImportSaved{Added: 3}) {
		t.Fatalf("first %+v", r)
	}
	var leaked int
	if err := st.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM brain_nodes WHERE title || summary || search LIKE '%secret%') + (SELECT COUNT(*) FROM brain_imports WHERE body LIKE '%secret%')`).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("what was said, or where, was stored: %d %v", leaked, err)
	}
	// Again: nothing new. Retitled: updated. Deleted in Caprock: stays so.
	if r := run(all); r.Sources["limitless"] != (store.ImportSaved{Unchanged: 1, Skipped: 1}) || r.Sources["bee"].Unchanged != 3 {
		t.Fatalf("again %+v", r)
	}
	var fact int64
	if err := st.DB().QueryRow(`SELECT node_id FROM brain_imports WHERE item_id = 'f5'`).Scan(&fact); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteBrainNode(ctx, st.DB(), fact); err != nil {
		t.Fatal(err)
	}
	r = run(map[string]string{"2025-01-15_09h30m00s_New.md": strings.Replace(lifelogMD, "Planning the", "The", 1), "facts.md": beeFactsMD})
	if r.Sources["limitless"].Updated != 1 || r.Sources["bee"] != (store.ImportSaved{Unchanged: 1, Deleted: 1}) {
		t.Fatalf("later %+v", r)
	}
	var project, from string
	if err := st.DB().QueryRow(`SELECT project, imported_from FROM brain_nodes WHERE title = 'The Lisbon trip'`).Scan(&project, &from); err != nil || project != "Limitless" || from != "limitless" {
		t.Fatalf("%s %s %v", project, from, err)
	}
	if n, err := store.DeleteImports(ctx, st.DB(), "bee"); err != nil || n != 2 {
		t.Fatalf("removed %d %v", n, err)
	}
	if n, err := store.CountImports(ctx, st.DB()); err != nil || n["limitless"] != 1 || n["bee"] != 0 {
		t.Fatalf("left %v %v", n, err)
	}
	if _, err := Import(ctx, st, archive(t, map[string]string{"a.md": "# Notes"}), "a.zip", now); !errors.Is(err, ErrNotExport) {
		t.Fatalf("another archive: %v", err)
	}
}
