package team

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dspv/caprock/teamapi"
)

func rulesServer(t *testing.T, resp teamapi.RulesResponse, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(teamapi.PathRules, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "Bearer machine-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("If-None-Match") == `"`+resp.Version+`"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc(teamapi.PathReport, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(teamapi.ReportResponse{})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestRulesComeDownWhileReceiveIsOn(t *testing.T) {
	var hits atomic.Int32
	long := strings.Repeat("x", teamapi.MaxRuleText+50)
	srv := rulesServer(t, teamapi.RulesResponse{Version: "v1", Rules: []teamapi.Rule{
		{ID: "r1", Title: "Tests", Text: "Run go test -p 2 before you push.", Revision: 1},
		{ID: "r2", Text: long},
		{ID: "", Text: "no id: dropped"},
	}}, &hits)
	s, _ := enrolledService(t, srv.URL)
	if err := s.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	rs, err := LoadRules(s.DataDir)
	if err != nil || rs.Version != "v1" || len(rs.Rules) != 2 {
		t.Fatalf("rules = %+v, %v", rs, err)
	}
	if n := len([]rune(rs.Rules[1].Text)); n != teamapi.MaxRuleText {
		t.Errorf("an oversized rule kept %d runes", n)
	}
	// Windows has no POSIX permission bits: the file reports 0666 there and
	// the data directory's ACL is what protects it.
	if fi, _ := os.Stat(filepath.Join(s.DataDir, RulesFile)); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("rules file mode %v", fi.Mode().Perm())
	}
	if err := s.Round(context.Background()); err != nil { // 304 keeps them
		t.Fatal(err)
	}
	if rs, _ := LoadRules(s.DataDir); len(rs.Rules) != 2 || hits.Load() != 2 {
		t.Errorf("after 304: %d rules, %d asks", len(rs.Rules), hits.Load())
	}

	// Receive off: the rules go, and the server is not asked.
	st, _ := Load(s.DataDir)
	st.Receive = false
	_ = Save(s.DataDir, st)
	_ = s.Round(context.Background())
	if rs, _ := LoadRules(s.DataDir); len(rs.Rules) != 0 || hits.Load() != 2 {
		t.Errorf("Receive off: %d rules, %d asks", len(rs.Rules), hits.Load())
	}
}

func TestAServerWithoutRulesIsFine(t *testing.T) {
	f := &fakeServer{}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	s, _ := enrolledService(t, srv.URL)
	if err := s.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st, _ := Load(s.DataDir); st.LastErr != "" {
		t.Errorf("a 1.0 server left an error: %s", st.LastErr)
	}
}

func TestRulesForScopesAndOrders(t *testing.T) {
	all := []teamapi.Rule{
		{ID: "wide-old", Text: "a", UpdatedAt: 1},
		{ID: "other", Text: "b", Repos: []string{"https://github.com/ex/other"}},
		{ID: "mine", Text: "c", Repos: []string{"https://github.com/Ex/Service.git"}},
		{ID: "wide-new", Text: "d", UpdatedAt: 2},
	}
	var ids []string
	for _, r := range RulesFor(all, "https://github.com/ex/service") {
		ids = append(ids, r.ID)
	}
	if strings.Join(ids, ",") != "mine,wide-new,wide-old" {
		t.Errorf("order = %v", ids)
	}
	if got := RulesFor(all, ""); len(got) != 2 {
		t.Errorf("outside a repository: %d rules", len(got))
	}
}

func TestRulesTextKeepsWholeRulesUnderTheCap(t *testing.T) {
	rules := []teamapi.Rule{
		{ID: "a", Title: "Short", Text: "one"},
		{ID: "b", Text: strings.Repeat("y", 300)},
		{ID: "c", Text: "two"},
	}
	text, given := RulesText("Platform", rules, 200)
	if len(given) != 2 || given[1].ID != "c" {
		t.Fatalf("given = %+v", given)
	}
	if !strings.Contains(text, "- Short: one") || strings.Contains(text, "yyyy") || !strings.Contains(text, "1 more team rules did not fit") {
		t.Errorf("text:\n%s", text)
	}
	if text, _ := RulesText("P", nil, 200); text != "" {
		t.Error("no rules gave text")
	}
}

func TestForSessionHonoursExclusionAndRecords(t *testing.T) {
	dir := t.TempDir()
	st := baseState()
	st.Team = "Platform"
	st.Exclude = []string{"https://github.com/ex/secret"}
	_ = Save(dir, st)
	_ = saveRules(dir, Rules{Version: "v", Rules: []teamapi.Rule{{ID: "r1", Text: "Be kind.", Revision: 3}}})
	g := fakeGit{"/w/s": {"https://github.com/ex/s", ""}, "/w/secret": {"https://github.com/ex/secret", ""}}
	ctx := context.Background()

	text := ForSession(ctx, dir, "sess-1", "/w/s", "/w/s", g)
	if !strings.HasPrefix(text, "Team rules from Platform") || !strings.Contains(text, "Be kind.") {
		t.Fatalf("text = %q", text)
	}
	if got, ok := GivenTo(dir, "sess-1"); !ok || got.Rules[0] != "r1@3" || got.Repo != "https://github.com/ex/s" {
		t.Errorf("given = %+v", got)
	}
	if ForSession(ctx, dir, "sess-2", "/w/secret", "/w/secret", g) != "" {
		t.Error("an excluded repository got the rules")
	}
	if err := Forget(ctx, dir, nil); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{RulesFile, GivenFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Errorf("%s survived leave", f)
		}
	}
	if ForSession(ctx, dir, "sess-3", "/w/s", "/w/s", g) != "" {
		t.Error("rules after leave")
	}
}
