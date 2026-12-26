package cursor

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// chunked rewrites the fixture's chat the way the app renamed Grok Build
// (read from 3.36.4) keeps one: the message list in composerConvHeaders rows
// and the folder in the composerHeaders table.
func (h *harness) chunked(t *testing.T, chat map[string]any, workspace, folderURI string) {
	t.Helper()
	const size = 10
	list := chat["fullConversationHeadersOnly"].([]any)
	n := 0
	for ; n*size < len(list); n++ {
		h.put(t, fmt.Sprintf("composerConvHeaders:%s:%06d", fixtureChat, n), list[n*size:min((n+1)*size, len(list))])
	}
	// Left over from before a rewrite: past chunkCount, so not the chat's.
	h.put(t, fmt.Sprintf("composerConvHeaders:%s:%06d", fixtureChat, n), []any{map[string]any{"bubbleId": "stale", "type": 1}})
	chat["fullConversationHeadersOnly"] = []any{}
	chat["headerLog"] = map[string]any{"chunkSize": size, "chunkCount": n, "count": len(list), "generation": "g"}
	h.put(t, "composerData:"+fixtureChat, chat)
	if _, err := h.w.Exec(`CREATE TABLE composerHeaders (composerId TEXT PRIMARY KEY, workspaceId TEXT, value TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.w.Exec(`INSERT INTO composerHeaders VALUES (?, ?, json_object('workspaceIdentifier', json_object('id', ?, 'uri', json_object('external', ?))))`,
		fixtureChat, workspace, workspace, folderURI); err != nil {
		t.Fatal(err)
	}
}

// stored is every event of the chat, as far as a figure or a screen reads it.
func (h *harness) stored(t *testing.T) []string {
	t.Helper()
	rows, err := h.st.DB().QueryContext(h.ctx, `
		SELECT COALESCE(key,'') || '|' || kind || '|' || COALESCE(model,'') || '|' || COALESCE(tool,'') || '|' ||
		       COALESCE(tokens_in,0) || '|' || COALESCE(tokens_out,0) || '|' || COALESCE(cost_usd,0)
		FROM events ORDER BY key, kind`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// A chat reads the same in either layout. Before the new one was known, its
// message list was empty and the chat was taken for a draft.
func TestAChunkedChatReadsLikeAnInlineOne(t *testing.T) {
	inline := newHarness(t)
	inline.load(t)
	inline.once(t)
	want := inline.stored(t)
	if len(want) < 10 {
		t.Fatalf("the fixture gave %d events", len(want))
	}

	h := newHarness(t)
	rows := h.load(t)
	h.chunked(t, rows["composerData:"+fixtureChat], "w1", "file:///srv/shop%20app")
	h.once(t)
	if got := h.stored(t); !reflect.DeepEqual(got, want) {
		t.Errorf("chunked gave %d events, inline %d:\n%q\n%q", len(got), len(want), got, want)
	}
	if n := int(h.scalar(t, `SELECT COUNT(*) FROM sessions WHERE cwd LIKE '%shop app'`)); n != 1 {
		t.Errorf("%d sessions in the folder composerHeaders names", n)
	}
}

func TestHeaderFolder(t *testing.T) {
	h := newHarness(t)
	if got := headerFolder(h.ctx, h.w, "", fixtureChat); got != "" {
		t.Errorf("no such table: %q", got)
	}
	rows := h.load(t)
	h.chunked(t, rows["composerData:"+fixtureChat], "w1", "vscode-remote://ssh/srv/app")
	if got := headerFolder(h.ctx, h.w, "", fixtureChat); got != "" {
		t.Errorf("a remote folder is none of this computer's: %q", got)
	}
	user := t.TempDir()
	dir := filepath.Join(user, "workspaceStorage", "w1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workspace.json"), []byte(`{"folder":"file:///srv/shop"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := headerFolder(h.ctx, h.w, user, fixtureChat), fileURIPath("file:///srv/shop"); got == "" || got != want {
		t.Errorf("folder %q, want %q", got, want)
	}
	if got := headerFolder(h.ctx, h.w, user, "another"); got != "" {
		t.Errorf("a chat it does not list: %q", got)
	}
}
