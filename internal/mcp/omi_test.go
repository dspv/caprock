package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

// The owner's search on 2026-12-16 returned Omi memories with no project
// and nothing saying they were Omi's. Every read now says so: the project
// Omi, from: "Omi", and a note on how to take them.
func TestOmiMemoriesAreMarkedInEveryRead(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	saved, err := store.SaveOmiMemories(ctx, f.st.DB(), []store.OmiMemory{
		{ID: "o1", Content: "Dmitry works in DevOps at two companies", Category: "system"},
	}, 1)
	if err != nil || saved.Added != 1 {
		t.Fatalf("%+v %v", saved, err)
	}
	check := func(where string, m map[string]any) {
		t.Helper()
		if m["from"] != "Omi" || m["project"] != "Omi" {
			t.Errorf("%s: memory %v", where, m)
		}
	}
	out, errText := f.call(t, "search_memories", map[string]any{"query": "devops"})
	if errText != "" {
		t.Fatal(errText)
	}
	mems := out["memories"].([]any)
	if len(mems) != 1 {
		t.Fatalf("search %v", mems)
	}
	check("search", mems[0].(map[string]any))
	if n, _ := out["omi_note"].(string); !strings.Contains(n, "Omi wearable") {
		t.Errorf("search note %v", out["omi_note"])
	}
	id := mems[0].(map[string]any)["id"]

	// The newest list (no words).
	out, _ = f.call(t, "search_memories", map[string]any{"project": "Omi"})
	if mems := out["memories"].([]any); len(mems) != 1 {
		t.Fatalf("Omi project %v", mems)
	} else {
		check("newest", mems[0].(map[string]any))
	}

	out, errText = f.call(t, "get_memory", map[string]any{"id": id})
	if errText != "" {
		t.Fatal(errText)
	}
	check("get_memory", out["memory"].(map[string]any))
	if out["omi_note"] == nil {
		t.Error("get_memory has no note")
	}

	out, _ = f.call(t, "memory_topics", map[string]any{})
	found := false
	for _, p := range out["projects"].([]any) {
		if p.(map[string]any)["project"] == "Omi" {
			found = true
		}
	}
	if !found || out["omi_note"] == nil {
		t.Errorf("memory_topics %v", out)
	}

	// A memory of the fixture's own project carries no note.
	out, _ = f.call(t, "search_memories", map[string]any{"query": "sso"})
	if out["omi_note"] != nil {
		t.Errorf("a note on no Omi memory: %v", out)
	}
}

// A conversation is marked as one, and omi_conversation reads it: the whole
// summary, and the transcript only when asked.
func TestOmiConversationTool(t *testing.T) {
	f := newFixture(t)
	overview := strings.Repeat("They compared hotels in Lisbon. ", 30)
	saved, err := store.SaveOmiConversations(context.Background(), f.st.DB(), []store.OmiConversation{
		{ID: "c1", Title: "Planning the Lisbon trip", Overview: overview, Category: "travel", StartedAt: 1_700_000_000_000},
	}, 1_800_000_000_000)
	if err != nil || saved.Added != 1 {
		t.Fatalf("%+v %v", saved, err)
	}
	out, errText := f.call(t, "search_memories", map[string]any{"query": "lisbon"})
	if errText != "" {
		t.Fatal(errText)
	}
	m := out["memories"].([]any)[0].(map[string]any)
	if m["from"] != "Omi" || m["conversation"] != true || out["omi_note"] == nil {
		t.Fatalf("memory %v", m)
	}
	out, errText = f.call(t, "omi_conversation", map[string]any{"id": m["id"]})
	if errText != "" || out["summary"] != strings.TrimSpace(overview) || out["category"] != "travel" || out["omi_note"] == nil {
		t.Fatalf("%v %s", out, errText)
	}
	if _, ok := out["transcript"]; ok {
		t.Fatal("a transcript nobody asked for")
	}
	// Omi is not connected here: the answer says why there is no transcript.
	out, errText = f.call(t, "omi_conversation", map[string]any{"id": m["id"], "transcript": true})
	if errText != "" || !strings.Contains(out["transcript_error"].(string), "not connected") {
		t.Fatalf("%v %s", out, errText)
	}
	out, _ = f.call(t, "search_memories", map[string]any{"query": "sso"})
	plain := out["memories"].([]any)[0].(map[string]any)["id"]
	if _, errText := f.call(t, "omi_conversation", map[string]any{"id": plain}); !strings.Contains(errText, "not found") {
		t.Fatalf("a memory that is no conversation: %q", errText)
	}
}
