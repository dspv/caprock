package brain

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/store"
)

func apiAt(addr, key string) APIRunner {
	return APIRunner{Endpoint: func(context.Context) (string, string, error) { return addr, key, nil }}
}

func chatAnswer(content, finish string, usage any) string {
	b, _ := json.Marshal(map[string]any{"model": "tiny-1", "usage": usage,
		"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]string{"content": content}}}})
	return string(b)
}

func TestTheOwnAPIReadsAndReportsItsTokens(t *testing.T) {
	var got struct {
		Model    string              `json:"model"`
		Messages []map[string]string `json:"messages"`
	}
	var auth, path, answer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	ctx := context.Background()
	usage := map[string]int{"prompt_tokens": 900, "completion_tokens": 40}
	memory := `{"memories":[{"kind":"decision","title":"T","summary":"S","topics":["x"],"passage":2}]}`

	// A model that thinks aloud first: the braces in there are not the answer.
	answer = chatAnswer("<think>maybe {\"memories\":[]}</think>\n"+memory, "stop", usage)
	res, err := apiAt(srv.URL+"/v1", "k-1").Run(ctx, Request{System: "SYS", Prompt: "PASSAGES", Model: "tiny"})
	if err != nil || len(res.Memories) != 1 || res.Memories[0].Passage != 2 {
		t.Fatalf("read: %+v %v", res, err)
	}
	if res.TokensIn != 900 || res.TokensOut != 40 || !res.UsageReported || res.CostUSD != 0 || res.Model != "tiny-1" {
		t.Errorf("usage: %+v", res)
	}
	if auth != "Bearer k-1" || path != "/v1/chat/completions" || got.Model != "tiny" || len(got.Messages) != 2 ||
		!strings.Contains(got.Messages[0]["content"], Schema) || got.Messages[1]["content"] != "PASSAGES" {
		t.Errorf("sent %q %q %+v", auth, path, got)
	}

	// No key for a local server; no usage reported is said as none.
	answer = chatAnswer("OK", "stop", nil)
	res, err = apiAt(srv.URL, "").Run(ctx, Request{Prompt: "p", Plain: true, Model: "tiny"})
	if err != nil || res.Text != "OK" || res.UsageReported || auth != "" {
		t.Errorf("plain: %+v %v auth %q", res, err, auth)
	}

	answer = chatAnswer(`{"memories":[{"kind":"dec`, "length", usage)
	if _, err = apiAt(srv.URL, "").Run(ctx, Request{Prompt: "p", Model: "tiny"}); err == nil || !strings.Contains(err.Error(), "cut its answer off") {
		t.Errorf("cut off: %v", err)
	}
	answer = "<html>hello</html>"
	if _, err = apiAt(srv.URL, "").Run(ctx, Request{Prompt: "p", Model: "tiny"}); err == nil || !strings.Contains(err.Error(), "/v1") {
		t.Errorf("a web page: %v", err)
	}
}

func TestTheOwnAPISaysARefusalWithoutTheKey(t *testing.T) {
	code := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, `{"error":{"message":"bad key sk-secret-1"}}`)
	}))
	defer srv.Close()
	for c, want := range map[int]string{401: "did not accept the API key", 402: "no balance", 404: "/v1", 429: "rate limit", 500: "answered 500"} {
		code = c
		_, err := apiAt(srv.URL, "sk-secret-1").Run(context.Background(), Request{Prompt: "p", Model: "tiny"})
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "sk-secret-1") {
			t.Errorf("%d: %v", c, err)
		}
	}
}

// What a session said goes to the host the settings name and no other.
func TestTheOwnAPIFollowsNoRedirect(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	_, err := apiAt(srv.URL, "k").Run(context.Background(), Request{Prompt: "p", Model: "tiny"})
	if err == nil || !strings.Contains(err.Error(), "redirect") || reached {
		t.Errorf("redirect: %v, reached %v", err, reached)
	}
}

func TestCleanAPIURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                          "",
		"https://API.deepseek.com/": "https://api.deepseek.com",
		"https://openrouter.ai/api/v1/chat/completions": "https://openrouter.ai/api/v1",
		"http://localhost:11434/v1/":                    "http://localhost:11434/v1",
		"http://192.168.1.20:8000/v1":                   "http://192.168.1.20:8000/v1",
		"http://[::1]:8000/v1":                          "http://[::1]:8000/v1",
	} {
		if got, err := CleanAPIURL(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"api.deepseek.com", "ftp://x.example", "http://api.example.com/v1", "https://u:p@x.example", "https://x.example/v1?key=1", "https:///v1"} {
		if got, err := CleanAPIURL(bad); err == nil {
			t.Errorf("%q was kept as %q", bad, got)
		}
	}
	if !APILocal("http://127.0.0.1:1/v1") || APILocal("http://192.168.1.20/v1") || APILocal("https://localhost.example.com") {
		t.Error("only this computer is local")
	}
}

// Auto never picks the user's own API, which bills them by the token, even
// when it is the only reader; chosen, it reads, with its own model.
func TestOnlyTheUsersChoiceReadsWithTheirAPI(t *testing.T) {
	ctx := context.Background()
	installed := map[string]bool{ReaderAPI: true}
	e, asked := readersEnv(t, installed, func(string) (Result, error) { return twoMemories(Request{}) })
	e.eng.Readers[ReaderAPI] = RunnerFunc(func(_ context.Context, r Request) (Result, error) {
		*asked = append(*asked, ReaderAPI+":"+r.Model)
		return twoMemories(r)
	})
	if p := e.eng.pick(ctx); p.Reader != "" || p.Problem == "" {
		t.Errorf("auto picked %q", p.Reader)
	}
	e.cfg.Reader, e.cfg.Models = ReaderAPI, map[string]string{ReaderAPI: "tiny"}
	e.session(t, "s1", "acme", 20*60*1e9, [2]string{"q", long})
	if n, err := e.eng.Wake(ctx); n != 1 || err != nil || len(*asked) != 1 || (*asked)[0] != "api:tiny" {
		t.Fatalf("wake: %d %v %v", n, err, *asked)
	}
	if runs, _ := store.LastBrainRuns(ctx, e.st.DB(), 1); len(runs) != 1 || runs[0].Reader != ReaderAPI {
		t.Errorf("run: %+v", runs)
	}
	installed[ReaderAPI], installed[ReaderClaude] = false, true
	if p := e.eng.pick(ctx); p.Reader != "" || !strings.Contains(p.Problem, "address or model") {
		t.Errorf("not set up, nothing else reads instead: %+v", p)
	}
}
