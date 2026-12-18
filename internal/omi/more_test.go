package omi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/store"
)

func conv(id, title, overview, created string, extra ...any) map[string]any {
	m := map[string]any{"id": id, "created_at": created, "started_at": created, "finished_at": created, "discarded": false, "kind": "conversation",
		"structured": map[string]any{"title": title, "overview": overview, "category": "work"}}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i].(string)] = extra[i+1]
	}
	return m
}

func task(id, text string, done bool) map[string]any {
	return map[string]any{"id": id, "description": text, "completed": done, "created_at": "2026-12-01T10:00:00+00:00", "due_at": nil}
}

// moreRig is a rig whose Omi has conversations and to-dos, connected by key
// with both switched on.
type moreRig struct {
	*rig
	convs, tasks []map[string]any
	changed      []map[string]any // what get_action_items gives for updated_since
	deleted      []string
	lists        []map[string]any // get_conversations' arguments
}

func newMoreRig(t *testing.T) *moreRig {
	t.Helper()
	m := &moreRig{rig: newRig(t, 1)}
	m.convs = []map[string]any{
		conv("c4", "Roof repair quote", "The roofer offered to start in January and wants half of the money in advance.", "2026-12-04T10:00:00+00:00"),
		conv("c3", "Television", "A news programme about the weather was playing in the background of the room.", "2026-12-03T10:00:00+00:00", "kind", "media"),
		conv("c2", "Hello", "Hi there.", "2026-12-02T10:00:00+00:00"),
		conv("c1", "Planning the Lisbon trip", strings.Repeat("They compared flights and hotels for a week in Lisbon. ", 20), "2026-12-01T10:00:00+00:00"),
	}
	m.tasks = []map[string]any{task("t1", "Call the roofer back", false), task("t2", "call the roofer back.", false), task("t3", "Buy milk", true)}
	m.fake.tools = map[string]func(map[string]any) (map[string]any, error){
		"get_conversations": func(a map[string]any) (map[string]any, error) {
			m.lists = append(m.lists, a)
			if a["cursor"] == nil {
				return map[string]any{"conversations": m.convs[:2], "next_cursor": "2", "has_more": true}, nil
			}
			return map[string]any{"conversations": m.convs[2:], "next_cursor": nil, "has_more": false}, nil
		},
		"get_deleted_conversations": func(map[string]any) (map[string]any, error) {
			rows := []map[string]any{}
			for _, id := range m.deleted {
				rows = append(rows, map[string]any{"id": id, "deleted_at": "2026-12-05T10:00:00+00:00"})
			}
			return map[string]any{"deleted": rows, "has_more": false, "next_cursor": nil}, nil
		},
		"get_action_items": func(a map[string]any) (map[string]any, error) {
			if a["updated_since"] != nil {
				return map[string]any{"action_items": m.changed, "next_cursor": nil}, nil
			}
			return map[string]any{"action_items": m.tasks, "next_cursor": nil}, nil
		},
		"get_conversation_by_id": func(a map[string]any) (map[string]any, error) {
			if a["cursor"] == "p2" {
				return map[string]any{"conversation": map[string]any{"transcript": "[0:09] Me: deal"}, "next_cursor": nil}, nil
			}
			return map[string]any{"conversation": map[string]any{"transcript": fmt.Sprintf("[0:01] Speaker 1: about %v", a["conversation_id"])}, "next_cursor": "p2"}, nil
		},
	}
	if err := m.svc.SetKey(context.Background(), m.fake.key, true); err != nil {
		t.Fatal(err)
	}
	return m
}

func (m *moreRig) read(t *testing.T) {
	t.Helper()
	if _, err := m.svc.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (m *moreRig) node(t *testing.T, conv string) int64 {
	t.Helper()
	var id int64
	if err := m.st.DB().QueryRow(`SELECT COALESCE(node_id, 0) FROM brain_omi_conversations WHERE conv_id = ?`, conv).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConversationsAreReadSortedAndOpened(t *testing.T) {
	ctx := context.Background()
	m := newMoreRig(t)
	m.read(t)
	st := m.svc.Status(ctx)
	if !st.More.On || st.More.Conversations != 2 || st.More.Read != 4 || st.More.Skipped != 2 ||
		!reflect.DeepEqual(st.More.SkippedBy, map[string]int{store.OmiSkipBackground: 1, store.OmiSkipShort: 1}) {
		t.Fatalf("status %+v", st.More)
	}
	if st.Memories != 1 {
		t.Fatalf("conversations were counted as memories: %+v", st)
	}
	n, err := store.GetBrainNode(ctx, m.st.DB(), m.node(t, "c1"))
	if err != nil || n.Title != "Planning the Lisbon trip" || n.Source.Project != store.OmiProject || n.ImportedFrom != store.ImportedFromOmiConversation {
		t.Fatalf("memory %+v %v", n, err)
	}
	if at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).UnixMilli(); n.CreatedAt != at {
		t.Fatalf("memory is of %d, the conversation of %d", n.CreatedAt, at)
	}
	// What is not kept is not stored.
	if c := m.count(t, `SELECT COUNT(*) FROM brain_omi_conversations WHERE skipped != '' AND (title != '' OR overview != '')`); c != 0 {
		t.Fatal("a skipped conversation's words were stored")
	}
	// Opened: the whole summary, and the transcript only when asked for.
	c, err := m.svc.Conversation(ctx, n.ID, false, "")
	if err != nil || len(c.Overview) <= len(n.Summary) || c.Text != "" {
		t.Fatalf("opened %+v %v", c, err)
	}
	c, err = m.svc.Conversation(ctx, n.ID, true, "")
	if err != nil || c.Text != "[0:01] Speaker 1: about c1" || c.NextCursor != "p2" {
		t.Fatalf("transcript %+v %v", c, err)
	}
	if c, err = m.svc.Conversation(ctx, n.ID, true, "p2"); err != nil || c.Text != "[0:09] Me: deal" || c.NextCursor != "" {
		t.Fatalf("page 2 %+v %v", c, err)
	}
	var mem int64
	if err := m.st.DB().QueryRow(`SELECT node_id FROM brain_omi`).Scan(&mem); err != nil {
		t.Fatal(err)
	}
	if _, err := m.svc.Conversation(ctx, mem, false, ""); !errors.Is(err, store.ErrBrainNotFound) {
		t.Fatalf("a plain Omi memory opened as a conversation: %v", err)
	}
	// Neither people nor places are asked for.
	if f := fmt.Sprint(m.lists[0]["fields"]); strings.Contains(f, "participants") || strings.Contains(f, "geo") || !strings.Contains(f, "overview") {
		t.Fatalf("fields %s", f)
	}
}

func TestConversationsFollowOmi(t *testing.T) {
	ctx := context.Background()
	m := newMoreRig(t)
	m.read(t)
	roof, trip := m.node(t, "c4"), m.node(t, "c1")
	lists := len(m.lists)
	m.read(t)
	// The first page spans less than three days: the second is read too.
	if len(m.lists) != lists+2 {
		t.Fatalf("%d list calls", len(m.lists)-lists)
	}

	// Retitled in Omi; the other deleted in Caprock stays deleted.
	m.convs[0]["structured"].(map[string]any)["title"] = "Roof: quote accepted"
	if err := store.DeleteBrainNode(ctx, m.st.DB(), trip); err != nil {
		t.Fatal(err)
	}
	m.read(t)
	if n, err := store.GetBrainNode(ctx, m.st.DB(), roof); err != nil || n.Title != "Roof: quote accepted" {
		t.Fatalf("%+v %v", n, err)
	}
	if m.node(t, "c1") != 0 {
		t.Fatal("a conversation deleted in Caprock came back")
	}

	// Deleted in Omi: gone here, unless pinned.
	pin := true
	if _, err := store.UpdateBrainNode(ctx, m.st.DB(), roof, store.BrainPatch{Pinned: &pin}, 1); err != nil {
		t.Fatal(err)
	}
	m.deleted = []string{"c4"}
	m.read(t)
	if m.node(t, "c4") != roof {
		t.Fatal("a pinned conversation was taken out")
	}
	pin = false
	if _, err := store.UpdateBrainNode(ctx, m.st.DB(), roof, store.BrainPatch{Pinned: &pin}, 1); err != nil {
		t.Fatal(err)
	}
	m.convs = []map[string]any{m.convs[1], m.convs[2], m.convs[3]} // Omi lists it no more
	m.read(t)
	if m.node(t, "c4") != 0 {
		t.Fatal("a conversation deleted in Omi was kept")
	}
}

func TestToDosFollowOmi(t *testing.T) {
	ctx := context.Background()
	m := newMoreRig(t)
	m.read(t)
	list := func() []store.OmiTask {
		t.Helper()
		l, err := store.ListOmiTasks(ctx, m.st.DB())
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	// The same to-do heard twice is listed once; done ones come last.
	if l := list(); len(l) != 2 || l[0].Description != "Call the roofer back" || !l[1].Completed {
		t.Fatalf("to-dos %+v", l)
	}
	if st := m.svc.Status(ctx); st.More.TasksOpen != 1 || st.More.TasksDone != 1 {
		t.Fatalf("status %+v", st.More)
	}
	if n := m.count(t, `SELECT COUNT(*) FROM brain_nodes WHERE title LIKE '%roofer%' AND kind = 'finding' AND imported_from != 'omi_conversation'`); n != 0 {
		t.Fatal("a to-do became a memory")
	}
	// The next read asks for what changed: one done, one deleted.
	m.changed = []map[string]any{task("t1", "Call the roofer back", true), {"id": "t3", "description": "Buy milk", "deleted": true}}
	m.read(t)
	if l := list(); len(l) != 2 || l[0].OmiID != "t2" || l[1].OmiID != "t1" {
		t.Fatalf("after the change %+v", l)
	}
	// A day later everything is listed again: one deleted for good is gone.
	m.now = m.now.Add(25 * time.Hour)
	m.tasks = m.tasks[:1]
	m.read(t)
	if l := list(); len(l) != 1 || l[0].OmiID != "t1" {
		t.Fatalf("after the full read %+v", l)
	}
}

// Omi refusing conversations leaves the memories read and says so; off, they
// go when the user says so, and Omi is not asked again.
func TestMoreRefusedAndSwitchedOff(t *testing.T) {
	ctx := context.Background()
	m := newMoreRig(t)
	was := m.fake.tools["get_conversations"]
	m.fake.tools["get_conversations"] = func(map[string]any) (map[string]any, error) {
		return nil, errors.New("Insufficient scope: conversations.read")
	}
	m.read(t)
	st := m.svc.Status(ctx)
	if st.Memories != 1 || st.LastError != "" || !strings.Contains(st.More.Error, "did not allow") {
		t.Fatalf("refused: %+v", st)
	}
	m.fake.tools["get_conversations"] = was
	m.read(t)
	if st := m.svc.Status(ctx); st.More.Error != "" || st.More.Conversations != 2 {
		t.Fatalf("allowed again: %+v", st.More)
	}
	lists := len(m.lists)
	if n, err := m.svc.SetMore(ctx, false, true); err != nil || n != 2 {
		t.Fatalf("off: %d %v", n, err)
	}
	m.read(t)
	st = m.svc.Status(ctx)
	if len(m.lists) != lists || st.More.On || st.More.Read != 0 || st.More.TasksOpen != 0 || st.Memories != 1 {
		t.Fatalf("after off: %+v", st)
	}
	if _, err := m.svc.SetMore(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	m.read(t)
	if n, err := m.svc.Disconnect(ctx, true); err != nil || n != 3 {
		t.Fatalf("disconnect removed %d %v", n, err)
	}
	if m.count(t, `SELECT (SELECT COUNT(*) FROM brain_omi_conversations) + (SELECT COUNT(*) FROM omi_tasks) + (SELECT COUNT(*) FROM brain_nodes WHERE imported_from != '')`) != 0 {
		t.Fatal("something of Omi was left")
	}
}

// A sign-in made for memories alone starts nothing new: switching the rest
// on asks Omi's consent page again.
func TestMoreNeedsConsentAgain(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 1)
	signIn := func(more bool, granted string) url.Values {
		t.Helper()
		authURL, _ := r.svc.StartSignIn("1", more)
		u, _ := url.Parse(authURL)
		q := u.Query()
		r.fake.mu.Lock()
		r.fake.codes["code"], r.fake.scope = q.Get("code_challenge"), granted
		r.fake.mu.Unlock()
		if err := r.svc.Finish(ctx, q.Get("state"), "code", r.srv.URL, "", ""); err != nil {
			t.Fatal(err)
		}
		return q
	}
	signIn(false, Scope)
	if st := r.svc.Status(ctx); st.More.On || !st.More.NeedsSignIn {
		t.Fatalf("memories alone: %+v", st.More)
	}
	if _, err := r.svc.SetMore(ctx, true, false); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("switched on without consent: %v", err)
	}
	// Asked for, and not granted.
	if q := signIn(true, Scope); q.Get("scope") != MoreScope {
		t.Fatalf("scope %q", q.Get("scope"))
	}
	if st := r.svc.Status(ctx); st.More.On || !st.More.NeedsSignIn {
		t.Fatalf("not granted: %+v", st.More)
	}
	signIn(true, MoreScope)
	if st := r.svc.Status(ctx); !st.More.On || st.More.NeedsSignIn {
		t.Fatalf("granted: %+v", st.More)
	}
}
