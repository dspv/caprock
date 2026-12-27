package obsidian

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/store"
)

func (f *fixture) memory(kind, title, summary, project, session string) store.BrainNode {
	f.t.Helper()
	n, _, err := store.InsertBrainNode(f.ctx, f.st.DB(), store.BrainNode{Kind: kind, Title: title, Summary: summary,
		Source: store.BrainSource{Project: project, SessionID: session}}, f.now.UnixMilli())
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) link(from, to int64, kind string) {
	f.t.Helper()
	if err := store.LinkBrain(f.ctx, f.st.DB(), from, to, kind, 1, f.now.UnixMilli()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) exporter() *Exporter {
	return &Exporter{Store: f.st, Now: func() time.Time { return f.now }}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func keptPaths(k []store.BrainExportKept, why string) []string {
	var out []string
	for _, x := range k {
		if x.Why == why {
			out = append(out, x.Path)
		}
	}
	return out
}

func TestExportWritesOnlyItsSubfolderAndLeavesTheUsersFilesAlone(t *testing.T) {
	f := newFixture(t)
	vault := t.TempDir()
	write(t, vault, "Journal.md", "My own note.")
	a := f.memory(store.BrainDecision, "Use WAL mode", "SQLite runs in WAL.", "caprock", "")
	b := f.memory(store.BrainFinding, "Readers never block", "Measured.", "caprock", "")
	f.link(b.ID, a.ID, store.EdgeRelates)
	topic, err := store.EnsureBrainEntity(f.ctx, f.st.DB(), store.BrainTopic, "SQLite", store.BrainSource{}, true, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	f.link(a.ID, topic, store.EdgePartOf)

	x := f.exporter()
	e, r, err := x.Add(f.ctx, vault, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if e.Subfolder != store.BrainExportSubfolder || !e.On || e.Memories != 2 || r.Memories != 2 || r.Index != 2 || r.Written != 4 {
		t.Fatalf("first write: %+v %+v", e, r)
	}
	if got := readFile(t, filepath.Join(vault, "Journal.md")); got != "My own note." {
		t.Fatalf("user's note changed: %q", got)
	}
	sub := filepath.Join(vault, store.BrainExportSubfolder)
	memA := filepath.Join(sub, "Memories", "Use WAL mode ("+itoa(a.ID)+").md")
	text := readFile(t, memA)
	for _, want := range []string{"caprock: true\n", "id: " + itoa(a.ID) + "\n", `kind: "decision"`, `project: "caprock"`, `topics: ["SQLite"]`,
		"# Use WAL mode", "SQLite runs in WAL.", "[[Caprock 2nd Brain/Topics/SQLite|SQLite]]", "[[Caprock 2nd Brain/Projects/caprock|caprock]]",
		"[[Caprock 2nd Brain/Memories/Readers never block (" + itoa(b.ID) + ")|Readers never block]]", "caprock_hash: "} {
		if !strings.Contains(text, want) {
			t.Fatalf("memory file lacks %q:\n%s", want, text)
		}
	}
	if own([]byte(text)) != ownYes {
		t.Fatal("a file just written is not Caprock's own")
	}
	if !strings.Contains(readFile(t, filepath.Join(sub, "Topics", "SQLite.md")), "Use WAL mode") {
		t.Fatal("topic index lacks its memory")
	}

	// Nothing changed: nothing is written again.
	if _, r, err = x.Write(f.ctx, e.ID); err != nil || r.Written != 0 || r.Unchanged != 4 {
		t.Fatalf("second write: %+v %v", r, err)
	}
	// A new daemon (no memory of what it wrote) reads and finds them right.
	if _, r, err = f.exporter().Write(f.ctx, e.ID); err != nil || r.Written != 0 || r.Unchanged != 4 {
		t.Fatalf("fresh write: %+v %v", r, err)
	}

	// The user edits one file, drops an own note in the subfolder; then
	// both memories change.
	edited := strings.Replace(text, "SQLite runs in WAL.", "SQLite runs in WAL. My remark.", 1)
	write(t, vault, "Caprock 2nd Brain/Memories/Use WAL mode ("+itoa(a.ID)+").md", edited)
	write(t, vault, "Caprock 2nd Brain/Mine.md", "---\ntitle: mine\n---\nmine")
	for _, id := range []int64{a.ID, b.ID} {
		s := "Changed."
		if _, err := store.UpdateBrainNode(f.ctx, f.st.DB(), id, store.BrainPatch{Summary: &s}, 5); err != nil {
			t.Fatal(err)
		}
	}
	_, r, err = x.Write(f.ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Written != 1 || !slices.Contains(keptPaths(r.Kept, "edited"), "Caprock 2nd Brain/Memories/Use WAL mode ("+itoa(a.ID)+").md") ||
		!slices.Contains(keptPaths(r.Kept, "not_caprock"), "Caprock 2nd Brain/Mine.md") {
		t.Fatalf("edited and unmarked files: %+v", r)
	}
	if readFile(t, memA) != edited {
		t.Fatal("an edited file was rewritten")
	}
	if readFile(t, filepath.Join(sub, "Mine.md")) != "---\ntitle: mine\n---\nmine" {
		t.Fatal("an unmarked file was touched")
	}

	// A deleted memory: its unchanged file goes, the edited one stays.
	for _, id := range []int64{a.ID, b.ID} {
		if err := store.DeleteBrainNode(f.ctx, f.st.DB(), id); err != nil {
			t.Fatal(err)
		}
	}
	_, r, err = x.Write(f.ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	memB := filepath.Join(sub, "Memories", "Readers never block ("+itoa(b.ID)+").md")
	if exists(memB) || !exists(memA) || r.Removed != 3 {
		t.Fatalf("deleted memories: %+v b=%v a=%v", r, exists(memB), exists(memA))
	}

	// Remove copy: only Caprock's unchanged files; the folder stays while
	// the user's files are in it.
	f.memory(store.BrainIdea, "Fresh idea", "x", "", "")
	if _, _, err := x.Write(f.ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	rr, err := x.Remove(f.ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rr.Removed != 1 || len(rr.Kept) != 2 || !exists(memA) || !exists(filepath.Join(sub, "Mine.md")) || exists(filepath.Join(sub, "Topics")) {
		t.Fatalf("remove copy: %+v", rr)
	}
	if list, _ := store.ListBrainExports(f.ctx, f.st.DB()); len(list) != 0 {
		t.Fatalf("setting kept: %+v", list)
	}
	if got := readFile(t, filepath.Join(vault, "Journal.md")); got != "My own note." {
		t.Fatalf("user's note changed: %q", got)
	}
}

// A question something answered says so, and by what, in both notes.
func TestExportSaysWhatAnsweredAQuestion(t *testing.T) {
	f := newFixture(t)
	q := f.memory(store.BrainQuestion, "Which cache", "Open.", "app", "s1")
	a := f.memory(store.BrainDecision, "Use the small cache", "Now.", "app", "s1")
	f.link(a.ID, q.ID, store.EdgeSupersedes)
	vault := t.TempDir()
	if _, _, err := f.exporter().Add(f.ctx, vault, "Brain", false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(vault, "Brain", "Memories")
	asked := readFile(t, filepath.Join(dir, "Which cache ("+itoa(q.ID)+").md"))
	if !strings.Contains(asked, "[!success] Answered") || !strings.Contains(asked, "- Answered by [[") || strings.Contains(asked, "No longer current") {
		t.Errorf("the question's note:\n%s", asked)
	}
	if text := readFile(t, filepath.Join(dir, "Use the small cache ("+itoa(a.ID)+").md")); !strings.Contains(text, "- Answers [[") {
		t.Errorf("the answer's note:\n%s", text)
	}
}

func TestExportMarksSupersededAndLeavesOutPersonalAndExcluded(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO sessions (session_id, cwd) VALUES ('s-home', '/home/me/diary'), ('s-work', '/work/app')`)
	if err := store.SetFolderLabel(f.ctx, f.st.DB(), "/home/me", store.FolderLabelPersonal, 1); err != nil {
		t.Fatal(err)
	}
	old := f.memory(store.BrainDecision, "Old plan", "Then.", "app", "s-work")
	nu := f.memory(store.BrainDecision, "New plan", "Now.", "app", "s-work")
	f.link(nu.ID, old.ID, store.EdgeSupersedes)
	f.memory(store.BrainIdea, "Diary thought", "Private.", "diary", "s-home")
	f.memory(store.BrainIdea, "Scout chatter", "Noise.", "scout", "")
	vault := t.TempDir()
	x := f.exporter()
	x.Exclude = func() []string { return []string{"scout"} }
	e, r, err := x.Add(f.ctx, vault, "Brain", false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Memories != 2 {
		t.Fatalf("personal and excluded memories copied: %+v", r)
	}
	text := readFile(t, filepath.Join(vault, "Brain", "Memories", "Old plan ("+itoa(old.ID)+").md"))
	if !strings.Contains(text, "superseded_by: "+itoa(nu.ID)+"\n") || !strings.Contains(text, "[!warning] Superseded") ||
		!strings.Contains(text, "|New plan]]") || !strings.Contains(text, `source_session: "s-work"`) {
		t.Fatalf("superseded memory:\n%s", text)
	}
	// Personal included on request.
	on := true
	if _, res, err := x.Set(f.ctx, e.ID, nil, &on); err != nil || res == nil || res.Memories != 3 {
		t.Fatalf("personal on: %+v %v", res, err)
	}
	// Switched off: nothing is written.
	off := false
	if _, res, err := x.Set(f.ctx, e.ID, &off, nil); err != nil || res != nil {
		t.Fatalf("off: %+v %v", res, err)
	}
}

func TestImportIgnoresTheCopy(t *testing.T) {
	f := newFixture(t)
	vault := t.TempDir()
	write(t, vault, "Note.md", "A note of mine.")
	f.memory(store.BrainDecision, "Use WAL mode", "SQLite runs in WAL.", "caprock", "")
	x := f.exporter()
	if _, _, err := x.Add(f.ctx, vault, "", false); err != nil {
		t.Fatal(err)
	}
	// A copied file moved elsewhere in the vault keeps its marker.
	moved := readFile(t, filepath.Join(vault, store.BrainExportSubfolder, "Projects", "caprock.md"))
	write(t, vault, "Elsewhere/caprock copy.md", moved)
	v, r, err := f.svc.Add(f.ctx, vault, false)
	if err != nil {
		t.Fatal(err)
	}
	if v.Notes != 1 || r.Added != 1 {
		t.Fatalf("the copy came back in: %+v %+v", v, r)
	}
	var notes int
	if err := f.st.DB().QueryRowContext(f.ctx, `SELECT COUNT(*) FROM brain_nodes WHERE kind = 'note'`).Scan(&notes); err != nil || notes != 1 {
		t.Fatalf("note nodes: %d %v", notes, err)
	}
	// Walk alone skips the subfolder by name.
	files, err := Walk(f.ctx, vault, filepath.Join(vault, store.BrainExportSubfolder))
	if err != nil {
		t.Fatal(err)
	}
	for _, fl := range files {
		if strings.HasPrefix(fl.rel, store.BrainExportSubfolder+"/") {
			t.Fatalf("walk listed %s", fl.rel)
		}
	}
}

func TestExportKeepsAnUnmarkedFileWhereAMemoryWouldGo(t *testing.T) {
	f := newFixture(t)
	m := f.memory(store.BrainIdea, "Taken", "x", "", "")
	vault := t.TempDir()
	rel := store.BrainExportSubfolder + "/Memories/Taken (" + itoa(m.ID) + ").md"
	write(t, vault, rel, "the user's own")
	_, r, err := f.exporter().Add(f.ctx, vault, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(keptPaths(r.Kept, "not_caprock"), rel) || readFile(t, filepath.Join(vault, filepath.FromSlash(rel))) != "the user's own" {
		t.Fatalf("unmarked file: %+v", r)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"CON":                   "_CON",
		"con.txt":               "_con.txt",
		"LPT1":                  "_LPT1",
		"COM¹":                  "_COM¹",
		"Console":               "Console",
		"a/b\\c:d*e?f\"g<h>i|j": "a b c d e f g h i j",
		"Heading #1 [x] ^b":     "Heading 1 x b",
		"trailing dots...":      "trailing dots",
		"  .hidden":             "hidden",
		"":                      "Untitled",
		"...":                   "Untitled",
		"tab\there\x00":         "tab here",
		"Καλημέρα κόσμε":        "Καλημέρα κόσμε",
		"日本語のメモ":                "日本語のメモ",
		"café 🚀":                "café 🚀",
	} {
		if got := SafeName(in, nameBytes); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("日", 100)
	got := SafeName(long, nameBytes)
	if len(got) > nameBytes || !utf8.ValidString(got) || got == "" {
		t.Fatalf("long name: %d bytes, valid %v", len(got), utf8.ValidString(got))
	}
	if got := SafeName(strings.Repeat("a", 95)+" .b", nameBytes); strings.HasSuffix(got, ".") || strings.HasSuffix(got, " ") {
		t.Fatalf("a cut left a trailing dot or space: %q", got)
	}
	for _, bad := range []string{"a/b", ".obsidian", "x:y", "trail."} {
		if _, err := CleanSubfolder(bad); err == nil {
			t.Errorf("subfolder %q accepted", bad)
		}
	}
	if s, err := CleanSubfolder(""); err != nil || s != store.BrainExportSubfolder {
		t.Fatalf("default subfolder: %q %v", s, err)
	}
}

func TestExportNamesCollideFoldedAndStayStable(t *testing.T) {
	f := newFixture(t)
	for _, title := range []string{"SQ Lite", "sq/lite", "Plan: A"} {
		id, err := store.EnsureBrainEntity(f.ctx, f.st.DB(), store.BrainTopic, title, store.BrainSource{}, true, 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		m := f.memory(store.BrainIdea, "About "+title, "x", "", "")
		f.link(m.ID, id, store.EdgePartOf)
	}
	data, err := store.ReadBrainExport(f.ctx, f.st.DB())
	if err != nil {
		t.Fatal(err)
	}
	files, _ := Render(data, RenderOptions{Subfolder: "B"})
	again, _ := Render(data, RenderOptions{Subfolder: "B"})
	var topics []string
	for p, c := range files {
		if again[p] != c {
			t.Fatalf("render is not stable for %s", p)
		}
		if strings.HasPrefix(p, "B/Topics/") {
			topics = append(topics, p)
		}
	}
	slices.Sort(topics)
	if want := []string{"B/Topics/Plan A.md", "B/Topics/SQ Lite.md", "B/Topics/sq lite (2).md"}; !slices.Equal(topics, want) {
		t.Fatalf("topic files: %v", topics)
	}
}

func TestOwnership(t *testing.T) {
	sealed := seal([]string{`title: "x"`}, "# x\n")
	if own([]byte(sealed)) != ownYes {
		t.Fatal("sealed")
	}
	if own([]byte(strings.Replace(sealed, `"x"`, `"y"`, 1))) != ownEdited {
		t.Fatal("edited frontmatter")
	}
	if own([]byte(sealed+"more")) != ownEdited {
		t.Fatal("edited body")
	}
	if own([]byte("---\ntitle: x\n---\n# x\n")) != ownNo || own([]byte("plain")) != ownNo {
		t.Fatal("unmarked")
	}
	if own([]byte("---\ncaprock: true\n---\n")) != ownEdited {
		t.Fatal("marked without a hash")
	}
	if own([]byte(strings.ReplaceAll(sealed, "\n", "\r\n"))) != ownEdited {
		t.Fatal("line ends changed")
	}
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// An Omi memory is a finding like any other: it is in the copy, under the
// project Omi (docs/omi.md says so).
func TestExportHoldsOmiMemories(t *testing.T) {
	f := newFixture(t)
	if _, err := store.SaveOmiMemories(f.ctx, f.st.DB(), []store.OmiMemory{{ID: "m1", Content: "Prefers trains to planes", At: 1}}, f.now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	vault := t.TempDir()
	e, _, err := f.exporter().Add(f.ctx, vault, "", false)
	if err != nil || e.Memories != 1 {
		t.Fatalf("%+v %v", e, err)
	}
	found, err := filepath.Glob(filepath.Join(vault, store.BrainExportSubfolder, "Memories", "Prefers trains*.md"))
	if err != nil || len(found) != 1 {
		t.Fatalf("files %v %v", found, err)
	}
	if text := readFile(t, found[0]); !strings.Contains(text, `project: "Omi"`) {
		t.Errorf("no project in:\n%s", text)
	}
}
