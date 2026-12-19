package pocket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

// fakePocket is Pocket's Public API as its reference documents it
// (docs.heypocketai.com/docs/api, read 2026-12-19): a Bearer pk_ key, the
// list paged by page and limit with a pagination object, and one recording's
// summaries keyed by summarization id (the Webhooks page's shape).
type fakePocket struct {
	t     *testing.T
	mu    sync.Mutex
	key   string
	recs  []map[string]any // newest first
	sums  map[string]any   // id → summarizations, given only by the detail
	calls []string         // every path and query asked for
	auth  []string         // every Authorization header
	limit int              // 429 the next calls while > 0
}

func newFake(t *testing.T) (*fakePocket, *httptest.Server) {
	f := &fakePocket{t: t, key: "pk_live_" + strings.Repeat("a1", 12), sums: map[string]any{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func summaryOf(title, markdown string, actions ...string) map[string]any {
	items := []any{}
	for i, a := range actions {
		items = append(items, map[string]any{"id": "a" + strconv.Itoa(i), "title": a, "status": "TODO", "dueDate": "2026-12-24"})
	}
	return map[string]any{"sum_1": map[string]any{"id": "row_1", "summarizationId": "sum_1", "processingStatus": "completed",
		"v2": map[string]any{"summary": map[string]any{"title": title, "emoji": "x", "markdown": markdown, "bulletPoints": []any{}},
			"actionItems": map[string]any{"version": "3", "actionItems": items}},
		"createdAt": "2026-12-18T12:00:00.000Z", "updatedAt": "2026-12-18T12:00:05.000Z"}}
}

func (f *fakePocket) add(id, title, updated string, sums map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recs = append([]map[string]any{{"id": id, "title": title, "state": "completed", "duration": 600,
		"recording_at": "2026-12-18T09:00:00.000Z", "created_at": "2026-12-18T10:00:00.000Z", "updated_at": updated,
		"summarizations": nil, "transcript": nil}}, f.recs...)
	if sums != nil {
		f.sums[id] = sums
	}
}

func (f *fakePocket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.URL.RequestURI())
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	w.Header().Set("Content-Type", "application/json")
	if f.limit > 0 {
		f.limit--
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"success":false,"data":null,"error":"slow down","error_code":"rate_limited"}`))
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+f.key {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"data":null,"error":"invalid api key","error_code":"unauthorized"}`))
		return
	}
	if r.Method != http.MethodGet {
		f.t.Errorf("%s %s: Caprock only reads", r.Method, r.URL.Path)
	}
	switch {
	case r.URL.Path == RecordingsPath:
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if page < 1 || limit < 1 || limit > 100 {
			f.t.Errorf("list %s", r.URL.RawQuery)
		}
		from, to := (page-1)*limit, page*limit
		from, to = min(from, len(f.recs)), min(to, len(f.recs))
		pages := (len(f.recs) + limit - 1) / limit
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": f.recs[from:to],
			"pagination": map[string]any{"page": page, "limit": limit, "total": len(f.recs), "total_pages": pages, "has_more": to < len(f.recs)}})
	case strings.HasPrefix(r.URL.Path, RecordingsPath+"/"):
		id := strings.TrimPrefix(r.URL.Path, RecordingsPath+"/")
		if r.URL.Query().Get("include_transcript") != "false" {
			f.t.Errorf("a transcript was asked for: %s", r.URL.RawQuery)
		}
		for _, rec := range f.recs {
			if rec["id"] == id {
				out := map[string]any{}
				for k, v := range rec {
					out[k] = v
				}
				out["summarizations"] = f.sums[id]
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": out})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":false,"data":null,"error":"not found","error_code":"not_found"}`))
	default:
		http.NotFound(w, r)
	}
}

type rig struct {
	st   *store.Store
	fake *fakePocket
	svc  *Service
	dir  string
	now  time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fake, srv := newFake(t)
	r := &rig{st: st, fake: fake, dir: dir, now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	r.svc = &Service{Store: st, Secret: secret.File{Path: filepath.Join(dir, SecretItem.File)}, DataDir: dir,
		Client: &Client{Base: srv.URL, HTTP: srv.Client()}, Now: func() time.Time { return r.now }}
	return r
}

func (r *rig) count(t *testing.T, q string) int {
	t.Helper()
	var n int
	if err := r.st.DB().QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const longSummary = "## Key decisions\n\nThe team agreed to ship the new onboarding flow on Friday and to review the design documents on Monday."

func TestKeyConnectsAndReadsSummaries(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	for i := 1; i <= 120; i++ {
		r.fake.add(fmt.Sprintf("rec_%03d", i), fmt.Sprintf("Recording %d", i), "2026-12-18T12:00:00.000Z",
			summaryOf(fmt.Sprintf("Planning meeting number %d", i), longSummary))
	}
	if err := r.svc.SetKey(ctx, "sk-not-pocket"); !errors.Is(err, ErrBadKey) {
		t.Fatalf("bad key: %v", err)
	}
	if err := r.svc.SetKey(ctx, "pk_"+strings.Repeat("z", 20)); err == nil || !strings.Contains(err.Error(), "not accepted") {
		t.Fatalf("refused key: %v", err)
	}
	if r.svc.Status(ctx).Connected {
		t.Fatal("a refused key connected")
	}
	if err := r.svc.SetKey(ctx, " Bearer "+r.fake.key+" "); err != nil {
		t.Fatal(err)
	}
	st := r.svc.Status(ctx)
	if !st.Connected || st.Hint != "pk_liv…a1a1" || st.Project != "Pocket" {
		t.Fatalf("status %+v", st)
	}
	res, err := r.svc.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 120 || res.Pages != 2 || res.Opened != 120 {
		t.Fatalf("first read %+v", res)
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = 'pocket' AND project = 'Pocket' AND kind = 'finding'`); n != 120 {
		t.Fatalf("pocket memories: %d", n)
	}
	var title, summary string
	if err := r.st.DB().QueryRow(`SELECT n.title, n.summary FROM brain_nodes n JOIN brain_imports i ON i.node_id = n.id WHERE i.source = 'pocket' AND i.item_id = 'rec_007'`).Scan(&title, &summary); err != nil {
		t.Fatal(err)
	}
	if title != "Planning meeting number 7" || !strings.Contains(summary, "onboarding flow") {
		t.Fatalf("memory %q %q", title, summary)
	}

	// Nothing changed: the list is read, no recording is opened again.
	calls := len(r.fake.calls)
	res, err = r.svc.Read(ctx)
	if err != nil || res.Added != 0 || res.Opened != 0 || res.Unchanged != 120 || len(r.fake.calls) != calls+2 {
		t.Fatalf("second read %+v %v calls %d→%d", res, err, calls, len(r.fake.calls))
	}

	// A new summary for one, a new recording, and one deleted in Caprock.
	r.fake.mu.Lock()
	for _, rec := range r.fake.recs {
		if rec["id"] == "rec_005" {
			rec["updated_at"] = "2026-12-19T08:00:00.000Z"
		}
	}
	r.fake.sums["rec_005"] = summaryOf("Planning meeting, the regenerated summary", longSummary, "Send the deck to the board")
	r.fake.mu.Unlock()
	r.fake.add("rec_new", "Dec 19 9:00", "2026-12-19T09:00:00.000Z", summaryOf("Call with the landlord", longSummary))
	var gone int64
	if err := r.st.DB().QueryRow(`SELECT node_id FROM brain_imports WHERE source = 'pocket' AND item_id = 'rec_009'`).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteBrainNode(ctx, r.st.DB(), gone); err != nil {
		t.Fatal(err)
	}
	res, err = r.svc.Read(ctx)
	if err != nil || res.Added != 1 || res.Updated != 1 || res.Opened != 2 {
		t.Fatalf("third read %+v %v", res, err)
	}
	if err := r.st.DB().QueryRow(`SELECT n.summary FROM brain_nodes n JOIN brain_imports i ON i.node_id = n.id WHERE i.item_id = 'rec_005'`).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "Action items:\n- Send the deck to the board (due 2026-12-24)") {
		t.Fatalf("action items: %q", summary)
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_imports WHERE item_id = 'rec_009' AND node_id IS NULL`); n != 1 {
		t.Fatal("a memory deleted in Caprock is gone from the rows")
	}

	// Only the key, the page and its size, and include flags were sent; no
	// transcript was ever asked for.
	for i, c := range r.fake.calls {
		if strings.Contains(c, "include_transcript=true") || strings.Contains(c, "search") {
			t.Fatalf("asked %s", c)
		}
		if a := r.fake.auth[i]; a != "Bearer "+r.fake.key && !strings.HasPrefix(a, "Bearer pk_zzz") {
			t.Fatalf("sent %q", a)
		}
	}
	st = r.svc.Status(ctx)
	if st.Memories != 120 || st.Read != 121 || st.LastAdded != 1 {
		t.Fatalf("status after %+v", st)
	}
}

func TestSummaryWaitsThenNoiseIsSkipped(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.fake.add("fresh", "Dec 19 11:30", "2026-12-19T11:30:00.000Z", nil)
	r.fake.recs[0]["recording_at"] = "2026-12-19T11:00:00.000Z"
	r.fake.recs[0]["created_at"] = "2026-12-19T11:20:00.000Z"
	r.fake.add("tiny", "Dec 18", "2026-12-18T12:00:00.000Z", summaryOf("Hi", "ok"))
	r.fake.add("failed", "Dec 10", "2026-12-10T12:00:00.000Z", nil)
	r.fake.recs[0]["summarizations_errors"] = []any{"too quiet"}
	if err := r.svc.SetKey(ctx, r.fake.key); err != nil {
		t.Fatal(err)
	}
	res, err := r.svc.Read(ctx)
	if err != nil || res.Added != 0 || res.Skipped != 2 || res.Waiting != 1 {
		t.Fatalf("read %+v %v", res, err)
	}
	// The summary arrives, and the recording changes with it.
	r.fake.mu.Lock()
	r.fake.sums["fresh"] = summaryOf("Standup about the release", longSummary)
	for _, rec := range r.fake.recs {
		if rec["id"] == "fresh" {
			rec["updated_at"] = "2026-12-19T11:45:00.000Z"
		}
	}
	r.fake.mu.Unlock()
	res, err = r.svc.Read(ctx)
	if err != nil || res.Added != 1 || res.Waiting != 0 {
		t.Fatalf("second read %+v %v", res, err)
	}
	st := r.svc.Status(ctx)
	if st.Memories != 1 || st.Skipped != 2 || st.SkippedBy[store.OmiSkipShort] != 2 {
		t.Fatalf("status %+v", st)
	}
}

func TestRefusedKeyAndRateLimit(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.fake.add("a", "A", "2026-12-18T12:00:00.000Z", summaryOf("Planning the spring trip", longSummary))
	if err := r.svc.SetKey(ctx, r.fake.key); err != nil {
		t.Fatal(err)
	}
	r.fake.mu.Lock()
	r.fake.limit = 1
	r.fake.mu.Unlock()
	var rl *RateLimited
	if _, err := r.svc.Read(ctx); !errors.As(err, &rl) || rl.After != 2*time.Minute {
		t.Fatalf("rate limit: %v", err)
	}
	if st, _ := r.svc.loadState(); st.WaitUntil != r.now.Add(2*time.Minute).UnixMilli() {
		t.Fatalf("wait until %d", st.WaitUntil)
	}
	r.fake.mu.Lock()
	r.fake.key = "pk_rotated_" + strings.Repeat("b", 10)
	r.fake.mu.Unlock()
	if _, err := r.svc.Read(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked key: %v", err)
	}
	st := r.svc.Status(ctx)
	if !st.KeyRefused || !strings.Contains(st.LastError, "paste a new one") {
		t.Fatalf("status %+v", st)
	}
}

func TestDisconnectRemovesKeyAndOptionallyMemories(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.fake.add("a", "A", "2026-12-18T12:00:00.000Z", summaryOf("Planning the spring trip", longSummary))
	if err := r.svc.SetKey(ctx, r.fake.key); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Read(ctx); err != nil {
		t.Fatal(err)
	}
	// The key is in the secret store only: not in the state, not in the database.
	b, _ := os.ReadFile(filepath.Join(r.dir, StateFile))
	if strings.Contains(string(b), r.fake.key) {
		t.Fatal("the key is in pocket.json")
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_imports WHERE body LIKE '%pk_live%' OR item_id LIKE '%pk_live%'`); n != 0 {
		t.Fatal("the key is in the database")
	}
	n, err := r.svc.Disconnect(ctx, false)
	if err != nil || n != 0 {
		t.Fatalf("keep: %d %v", n, err)
	}
	if v, _ := r.svc.Secret.Get(ctx); v != "" || r.svc.Status(ctx).Connected {
		t.Fatal("the key outlived Disconnect")
	}
	if r.svc.Status(ctx).Memories != 1 {
		t.Fatal("kept memories were removed")
	}
	if err := r.svc.SetKey(ctx, r.fake.key); err != nil {
		t.Fatal(err)
	}
	if n, err := r.svc.Disconnect(ctx, true); err != nil || n != 1 {
		t.Fatalf("remove: %d %v", n, err)
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = 'pocket'`); n != 0 {
		t.Fatalf("left %d", n)
	}
}

func TestPocketMemoriesStayOnThisComputer(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.fake.add("a", "A", "2026-12-18T12:00:00.000Z", summaryOf("Planning the spring trip", longSummary))
	if err := r.svc.SetKey(ctx, r.fake.key); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Read(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.InsertBrainNode(ctx, r.st.DB(), store.BrainNode{Kind: store.BrainDecision, Title: "Own memory"}, 1); err != nil {
		t.Fatal(err)
	}
	snap, err := store.SnapshotBrain(ctx, r.st.DB(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Nodes) != 1 || snap.Nodes[0].Title != "Own memory" {
		t.Fatalf("backup holds %+v", snap.Nodes)
	}
	b, err := store.ExportBrainChanges(ctx, r.st.DB(), 0, "", 0, store.BrainSyncScope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Nodes) != 1 || b.Nodes[0].Title != "Own memory" {
		t.Fatalf("sync sends %+v", b.Nodes)
	}
	g, err := store.ReadBrainGraph(ctx, r.st.DB(), store.BrainFilter{Query: "spring trip", Summaries: true, Agents: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) == 0 || g.Nodes[0].ImportedFrom != "pocket" {
		t.Fatalf("search %+v", g.Nodes)
	}
}

func TestSummaryShapes(t *testing.T) {
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	// Two summaries: the newest finished one wins; one still running is passed over.
	two := map[string]any{
		"old": map[string]any{"summarizationId": "old", "processingStatus": "completed", "updatedAt": "2026-12-01T00:00:00Z",
			"v2": map[string]any{"summary": map[string]any{"title": "Old", "markdown": "old text"}}},
		"new": map[string]any{"summarizationId": "new", "processingStatus": "completed", "updatedAt": "2026-12-02T00:00:00Z",
			"v2": map[string]any{"summary": map[string]any{"title": "New", "markdown": "", "bulletPoints": []any{"One", " ", "Two"}}}},
		"run": map[string]any{"summarizationId": "run", "processingStatus": "processing", "updatedAt": "2026-12-03T00:00:00Z",
			"v2": map[string]any{"summary": map[string]any{"title": "Running", "markdown": "partial"}}},
	}
	s := Recording{Summaries: raw(two)}.Summary()
	if s.Title != "New" || s.Body() != "- One\n- Two" {
		t.Fatalf("picked %+v %q", s, s.Body())
	}
	// A list of the same entries reads the same; null and junk read as none.
	list := []any{two["old"]}
	if s := (Recording{Summaries: raw(list)}).Summary(); s.Title != "Old" {
		t.Fatalf("list %+v", s)
	}
	for _, v := range []string{"null", `"text"`, `{}`, ``} {
		if s := (Recording{Summaries: json.RawMessage(v)}).Summary(); !s.Empty() {
			t.Fatalf("%q read as %+v", v, s)
		}
	}
	if at := (Recording{RecordingAt: "2026-12-18T09:00:00.000Z", CreatedAt: "2026-12-18T10:00:00Z"}).At(); at != time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("at %d", at)
	}
}
