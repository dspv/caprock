package omi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

// fakeOmi is Omi's MCP endpoint and OAuth token endpoint as the real ones
// behave (BasedHardware/omi, read 2026-12-16): get_memories pages newest
// change first with an opaque cursor, the token endpoint checks the PKCE
// verifier and rotates refresh tokens.
type fakeOmi struct {
	t  *testing.T
	mu sync.Mutex
	// memories, newest change first.
	memories []map[string]any
	key      string            // the accepted omi_mcp_ key
	access   map[string]bool   // live access tokens
	refresh  map[string]bool   // live refresh tokens
	codes    map[string]string // code → PKCE challenge
	calls    int
	bodies   []string // every tools/call arguments, as sent
	sse      bool     // answer as an event stream
	forbid   bool
	scope    string // what the token endpoint grants; "" is Scope
	tools    map[string]func(args map[string]any) (map[string]any, error)
}

func newFakeOmi(t *testing.T, n int) (*fakeOmi, *httptest.Server) {
	f := &fakeOmi{t: t, key: "omi_mcp_" + strings.Repeat("ab", 16),
		access: map[string]bool{}, refresh: map[string]bool{}, codes: map[string]string{}}
	for i := n; i >= 1; i-- {
		f.memories = append(f.memories, map[string]any{
			"id": fmt.Sprintf("m%03d", i), "content": fmt.Sprintf("The user likes thing number %d", i),
			"category": "interesting", "created_at": "2026-12-01T10:00:00+00:00", "updated_at": "2026-12-01T10:00:00+00:00",
			"source_at": nil, "is_locked": false,
		})
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeOmi) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case TokenPath:
		f.token(w, r)
	case MCPPath:
		f.mcp(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeOmi) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if r.Form.Get("client_id") != ClientID || r.Form.Get("resource") != Resource {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":"invalid_request"}`))
		return
	}
	issue := func() {
		scope := f.scope
		if scope == "" {
			scope = Scope
		}
		a, rt := "omi_oat_"+RandomString(8), "omi_ort_"+RandomString(8)
		f.access[a], f.refresh[rt] = true, true
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": a, "refresh_token": rt, "token_type": "Bearer", "expires_in": 3600, "scope": scope})
	}
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		ch, ok := f.codes[r.Form.Get("code")]
		delete(f.codes, r.Form.Get("code"))
		if !ok || Challenge(r.Form.Get("code_verifier")) != ch {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"bad code"}`))
			return
		}
		issue()
	case "refresh_token":
		rt := r.Form.Get("refresh_token")
		if !f.refresh[rt] {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		delete(f.refresh, rt) // rotation: the old one is spent
		issue()
	default:
		w.WriteHeader(400)
	}
}

func (f *fakeOmi) mcp(w http.ResponseWriter, r *http.Request) {
	bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if bearer != f.key && !f.access[bearer] {
		w.WriteHeader(401)
		return
	}
	var req struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
		Params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Method != "tools/call" || (req.Params.Name != "get_memories" && f.tools[req.Params.Name] == nil) {
		f.t.Errorf("unexpected call %+v %v", req, err)
		w.WriteHeader(400)
		return
	}
	if tool := f.tools[req.Params.Name]; tool != nil {
		var args map[string]any
		_ = json.Unmarshal(req.Params.Arguments, &args)
		out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if obj, err := tool(args); err != nil {
			out["error"] = map[string]any{"code": -32003, "message": err.Error()}
		} else {
			out["result"] = map[string]any{"structuredContent": obj}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	f.calls++
	f.bodies = append(f.bodies, string(req.Params.Arguments))
	var args struct {
		Limit  int    `json:"limit"`
		Cursor string `json:"cursor"`
		Sort   string `json:"sort"`
	}
	_ = json.Unmarshal(req.Params.Arguments, &args)
	if args.Sort != "updated_desc" {
		f.t.Errorf("sort %q", args.Sort)
	}
	var result map[string]any
	if f.forbid {
		result = map[string]any{"isError": true, "structuredContent": map[string]any{"error": map[string]any{"code": "memory_grant_denied", "message": "no grant"}},
			"content": []any{map[string]any{"type": "text", "text": `{"error":{"code":"memory_grant_denied"}}`}}}
	} else {
		start, _ := strconv.Atoi(args.Cursor)
		end := min(start+args.Limit, len(f.memories))
		page := f.memories[start:end]
		next := ""
		if end < len(f.memories) {
			next = strconv.Itoa(end)
		}
		obj := map[string]any{"memories": page, "next_cursor": next, "has_more": next != "", "returned_count": len(page)}
		text, _ := json.Marshal(obj)
		result = map[string]any{"structuredContent": obj, "content": []any{map[string]any{"type": "text", "text": string(text)}}}
	}
	msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	if f.sse {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", msg)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(msg)
}

type rig struct {
	svc  *Service
	st   *store.Store
	fake *fakeOmi
	srv  *httptest.Server
	now  time.Time
}

func newRig(t *testing.T, n int) *rig {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), ":memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fake, srv := newFakeOmi(t, n)
	r := &rig{st: st, fake: fake, srv: srv, now: time.UnixMilli(1_800_000_000_000)}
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

func TestKeyConnectsAndReadsIncrementally(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 150)
	if err := r.svc.SetKey(ctx, "sk-not-omi", false); !errors.Is(err, ErrBadKey) {
		t.Fatalf("bad key: %v", err)
	}
	if err := r.svc.SetKey(ctx, "omi_mcp_"+strings.Repeat("cd", 16), false); err == nil || !strings.Contains(err.Error(), "not accepted") {
		t.Fatalf("refused key: %v", err)
	}
	if r.svc.Status(ctx).Connected {
		t.Fatal("a refused key connected")
	}
	if err := r.svc.SetKey(ctx, r.fake.key, false); err != nil {
		t.Fatal(err)
	}
	st := r.svc.Status(ctx)
	if !st.Connected || st.Auth != AuthKey || st.Hint != "omi_mcp_ab…abab" {
		t.Fatalf("status %+v", st)
	}
	res, err := r.svc.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 150 || res.Pages != 2 {
		t.Fatalf("first read %+v", res)
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = 'omi' AND kind = 'finding'`); n != 150 {
		t.Fatalf("omi memories: %d", n)
	}
	var title string
	if err := r.st.DB().QueryRow(`SELECT n.title FROM brain_nodes n JOIN brain_omi o ON o.node_id = n.id WHERE o.omi_id = 'm150'`).Scan(&title); err != nil || title != "The user likes thing number 150" {
		t.Fatalf("title %q %v", title, err)
	}

	// Nothing new: one page, then stop.
	calls := r.fake.calls
	res, err = r.svc.Read(ctx)
	if err != nil || res.Added != 0 || res.Unchanged != 100 || r.fake.calls != calls+1 {
		t.Fatalf("second read %+v %v calls %d→%d", res, err, calls, r.fake.calls)
	}

	// A new memory, an edit in Omi, and one the user deleted in Caprock.
	r.fake.mu.Lock()
	r.fake.memories[0]["content"] = "The user now likes thing number 150 a lot"
	r.fake.memories = append([]map[string]any{{"id": "m999", "content": "Brand new\nwith a second line", "category": "manual"},
		{"id": "lock", "content": "Locked memory cut to seventy...", "is_locked": true}}, r.fake.memories...)
	r.fake.mu.Unlock()
	var gone int64
	if err := r.st.DB().QueryRow(`SELECT node_id FROM brain_omi WHERE omi_id = 'm149'`).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteBrainNode(ctx, r.st.DB(), gone); err != nil {
		t.Fatal(err)
	}
	res, err = r.svc.Read(ctx)
	if err != nil || res.Added != 1 || res.Updated != 1 || res.Deleted != 1 || res.Skipped != 1 {
		t.Fatalf("third read %+v %v", res, err)
	}
	var summary string
	if err := r.st.DB().QueryRow(`SELECT n.title || '|' || n.summary FROM brain_nodes n JOIN brain_omi o ON o.node_id = n.id WHERE o.omi_id = 'm999'`).Scan(&summary); err != nil || summary != "Brand new|Brand new\nwith a second line" {
		t.Fatalf("multi-line memory %q %v", summary, err)
	}
	if n := r.count(t, `SELECT COUNT(*) FROM brain_omi WHERE omi_id = 'm149' AND node_id IS NULL`); n != 1 {
		t.Fatal("a memory deleted in Caprock was brought back")
	}
	// Only the key, the page size, the order and the cursor were sent.
	for _, b := range r.fake.bodies {
		var m map[string]any
		_ = json.Unmarshal([]byte(b), &m)
		for k := range m {
			if k != "limit" && k != "sort" && k != "cursor" {
				t.Fatalf("sent %q to Omi", k)
			}
		}
	}
}

func TestSignInWithOmiRefreshesAndRotates(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 3)
	authURL, flowID := r.svc.StartSignIn("22999", false)
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != AuthorizePth || q.Get("client_id") != ClientID || q.Get("redirect_uri") != "http://127.0.0.1:22999"+CallbackPath ||
		q.Get("code_challenge_method") != "S256" || q.Get("scope") != Scope || q.Get("resource") != Resource || q.Get("state") == "" {
		t.Fatalf("auth url %s", authURL)
	}
	if st := r.svc.SignInStatus(flowID); st.Status != "pending" {
		t.Fatalf("flow %+v", st)
	}
	// Omi's consent page: the user approves; Omi keeps the challenge.
	r.fake.mu.Lock()
	r.fake.codes["omi_code_1"] = q.Get("code_challenge")
	r.fake.mu.Unlock()
	if err := r.svc.Finish(ctx, q.Get("state"), "omi_code_1", "http://elsewhere", "", ""); err == nil {
		t.Fatal("a foreign iss was taken")
	}
	// The state is single-use: the same callback again is refused.
	if err := r.svc.Finish(ctx, q.Get("state"), "omi_code_1", r.srv.URL, "", ""); !errors.Is(err, ErrFlowUnknown) {
		t.Fatalf("reused state: %v", err)
	}
	authURL, flowID = r.svc.StartSignIn("22999", false)
	u, _ = url.Parse(authURL)
	q = u.Query()
	r.fake.mu.Lock()
	r.fake.codes["omi_code_2"] = q.Get("code_challenge")
	r.fake.mu.Unlock()
	if err := r.svc.Finish(ctx, q.Get("state"), "omi_code_2", r.srv.URL, "", ""); err != nil {
		t.Fatal(err)
	}
	if st := r.svc.SignInStatus(flowID); st.Status != "ok" {
		t.Fatalf("flow %+v", st)
	}
	if st := r.svc.Status(ctx); !st.Connected || st.Auth != AuthOAuth || st.Hint != "" {
		t.Fatalf("status %+v", st)
	}
	// The connect asked the loop for a read at once.
	select {
	case <-r.svc.wakeCh():
	default:
		t.Fatal("no read was asked for after connecting")
	}
	if res, err := r.svc.Read(ctx); err != nil || res.Added != 3 {
		t.Fatalf("read %+v %v", res, err)
	}
	// An hour later the access token is renewed first, and the rotated
	// refresh token is the one kept.
	c1, _ := r.svc.loadCred(ctx)
	r.now = r.now.Add(2 * time.Hour)
	if _, err := r.svc.Read(ctx); err != nil {
		t.Fatal(err)
	}
	c2, _ := r.svc.loadCred(ctx)
	if c2.Refresh == c1.Refresh || c2.Access == c1.Access {
		t.Fatal("tokens were not renewed")
	}
	// Omi stops taking the access token early: renewed once, read goes on.
	r.fake.mu.Lock()
	delete(r.fake.access, c2.Access)
	r.fake.mu.Unlock()
	if _, err := r.svc.Read(ctx); err != nil {
		t.Fatalf("read after a dropped access token: %v", err)
	}
	// Revoked at Omi: the read stops and Settings asks to connect again.
	r.fake.mu.Lock()
	r.fake.access, r.fake.refresh = map[string]bool{}, map[string]bool{}
	r.fake.mu.Unlock()
	if _, err := r.svc.Read(ctx); err == nil {
		t.Fatal("a revoked sign-in read")
	}
	if st := r.svc.Status(ctx); !st.SignInAgain || st.LastError == "" {
		t.Fatalf("status %+v", st)
	}
}

func TestDeniedConsentAndForbiddenRead(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 1)
	authURL, flowID := r.svc.StartSignIn("1", false)
	u, _ := url.Parse(authURL)
	if err := r.svc.Finish(ctx, u.Query().Get("state"), "", "", "access_denied", ""); err == nil || !strings.Contains(err.Error(), "did not allow") {
		t.Fatalf("denied: %v", err)
	}
	if st := r.svc.SignInStatus(flowID); st.Status != "error" {
		t.Fatalf("flow %+v", st)
	}
	if err := r.svc.SetKey(ctx, r.fake.key, false); err != nil {
		t.Fatal(err)
	}
	r.fake.mu.Lock()
	r.fake.forbid = true
	r.fake.mu.Unlock()
	if _, err := r.svc.Read(ctx); !errors.Is(err, ErrForbidden) {
		t.Fatalf("forbidden: %v", err)
	}
	if st := r.svc.Status(ctx); !strings.Contains(st.LastError, "allow") {
		t.Fatalf("status %+v", st)
	}
}

func TestDisconnectRemovesKeyAndOptionallyMemories(t *testing.T) {
	ctx := context.Background()
	for _, remove := range []bool{false, true} {
		r := newRig(t, 5)
		if err := r.svc.SetKey(ctx, r.fake.key, false); err != nil {
			t.Fatal(err)
		}
		if _, err := r.svc.Read(ctx); err != nil {
			t.Fatal(err)
		}
		n, err := r.svc.Disconnect(ctx, remove)
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := r.svc.Secret.Get(ctx); v != "" {
			t.Fatal("the credential was kept")
		}
		st := r.svc.Status(ctx)
		if st.Connected {
			t.Fatal("still connected")
		}
		if _, err := r.svc.Read(ctx); !errors.Is(err, ErrNotConnected) {
			t.Fatalf("read after disconnect: %v", err)
		}
		left := r.count(t, `SELECT COUNT(*) FROM brain_nodes WHERE imported_from = 'omi'`)
		if remove {
			if n != 5 || left != 0 || r.count(t, `SELECT COUNT(*) FROM brain_omi`) != 0 ||
				r.count(t, `SELECT COUNT(*) FROM brain_changes WHERE deleted = 1`) != 0 {
				t.Fatalf("removed %d, left %d", n, left)
			}
		} else if left != 5 || st.Memories != 5 {
			t.Fatalf("kept %d", left)
		}
	}
}

func TestOmiMemoriesStayOnThisComputer(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 2)
	if err := r.svc.SetKey(ctx, r.fake.key, false); err != nil {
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
	// Search finds them, marked.
	g, err := store.ReadBrainGraph(ctx, r.st.DB(), store.BrainFilter{Query: "thing number", Summaries: true, Agents: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) == 0 || g.Nodes[0].ImportedFrom != "omi" {
		t.Fatalf("search %+v", g.Nodes)
	}
}

func TestEventStreamAnswerAndRateLimit(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, 2)
	r.fake.sse = true
	p, err := r.svc.client().Memories(ctx, r.fake.key, "", 10)
	if err != nil || len(p.Memories) != 2 || p.More() {
		t.Fatalf("sse page %+v %v", p, err)
	}
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(429)
	}))
	defer limited.Close()
	c := &Client{Base: limited.URL}
	var rl *RateLimited
	if _, err := c.Memories(ctx, "x", "", 1); !errors.As(err, &rl) || rl.After != 2*time.Minute {
		t.Fatalf("429: %v", err)
	}
}

func TestMemoryTimes(t *testing.T) {
	for raw, want := range map[string]int64{
		`"2026-12-01T10:00:00+00:00"`:        1796119200000,
		`"2026-12-01T10:00:00.5Z"`:           1796119200500,
		`1796119200`:                         1796119200000,
		`1796119200500`:                      1796119200500,
		`null`:                               0,
		`"not a time"`:                       0,
		`"2026-12-01T10:00:00.123456"`:       1796119200123,
		`"2026-12-01 10:00:00.123456+00:00"`: 1796119200123,
	} {
		if got := parseTime(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %d, want %d", raw, got, want)
		}
	}
	m := Memory{SourceAt: json.RawMessage(`null`), Created: json.RawMessage(`"2026-12-01T10:00:00Z"`)}
	if m.At() != 1796119200000 {
		t.Fatal(m.At())
	}
}

func TestClientMetadataDocument(t *testing.T) {
	md := ClientMetadata()
	if md["client_id"] != ClientID || md["token_endpoint_auth_method"] != "none" {
		t.Fatal(md)
	}
	uris := md["redirect_uris"].([]string)
	if len(uris) != 1 || uris[0] != "http://127.0.0.1/v1/omi/oauth/callback" {
		t.Fatal(uris)
	}
	if !strings.HasPrefix(RedirectURI("4173"), "http://127.0.0.1:4173/") {
		t.Fatal(RedirectURI("4173"))
	}
}
