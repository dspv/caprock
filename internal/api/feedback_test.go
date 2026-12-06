package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// stubFeedback stands in for caprock.dev/api/feedback and records every body.
// Tests never reach the real site: CAPROCK_FEEDBACK_URL points here.
func stubFeedback(t *testing.T, status int) func() []map[string]any {
	t.Helper()
	var got []map[string]any
	var mu sync.Mutex
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(site.Close)
	t.Setenv("CAPROCK_FEEDBACK_URL", site.URL)
	return func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any(nil), got...)
	}
}

// What reaches the site is exactly the message, the kind and the email; the
// version line only when the dialog's diagnostics are kept, and a field the
// page adds is dropped.
func TestFeedbackForwardsExactlyTheMessage(t *testing.T) {
	s, _, _, logs := supportServer(t)
	got := stubFeedback(t, http.StatusOK)

	text := "Cost per branch would help — καλημέρα"
	body := `{"text":` + jsonString("  "+text+"\n") + `,"kind":"idea","email":" me@example.com ","diagnostics":true,` +
		`"screenshots":[{"name":"a.png"}],"path":"/home/me","machine":"m"}`
	w := call(t, s, machine, "", "POST", "/v1/feedback", body)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
		t.Fatalf("feedback: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", "/v1/feedback", `{"text":"short","kind":"bug"}`); w.Code != http.StatusOK {
		t.Fatalf("text alone: %d %s", w.Code, w.Body.String())
	}
	bodies := got()
	if len(bodies) != 2 {
		t.Fatalf("site got %d bodies, want 2", len(bodies))
	}
	want := []map[string]any{
		{
			"message": text + "\n\n— Caprock 1.2.3 (" + runtime.GOOS + "/" + runtime.GOARCH + ")",
			"kind":    "idea",
			"email":   "me@example.com",
		},
		{"message": "short", "kind": "bug"},
	}
	for i := range want {
		if !reflect.DeepEqual(bodies[i], want[i]) {
			t.Errorf("site got %v,\nwant exactly %v", bodies[i], want[i])
		}
	}
	for _, secret := range []string{"branch", "καλημέρα", "me@example.com"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log holds %q: %s", secret, logs.String())
		}
	}
}

// Anything outside the limits is refused here and never reaches the site.
func TestFeedbackRefusesWhatIsOutsideTheLimits(t *testing.T) {
	s, _, _, logs := supportServer(t)
	got := stubFeedback(t, http.StatusOK)
	for name, body := range map[string]string{
		"empty body":    ``,
		"no text":       `{"kind":"bug"}`,
		"blank text":    `{"text":"  \n ","kind":"bug"}`,
		"text too long": `{"text":"` + strings.Repeat("é", 4801) + `","kind":"bug"}`,
		// An emoji is two UTF-16 units, as the site counts it.
		"emoji too long": `{"text":"` + strings.Repeat("🙂", 2401) + `","kind":"bug"}`,
		"no kind":        `{"text":"hello"}`,
		"other kind":     `{"text":"hello","kind":"praise"}`,
		"bad email":      `{"text":"hello","kind":"bug","email":"not an address"}`,
		"named email":    `{"text":"hello","kind":"bug","email":"Name <a@b.co>"}`,
		"local email":    `{"text":"hello","kind":"bug","email":"a@localhost"}`,
		"long email":     `{"text":"hello","kind":"bug","email":"` + strings.Repeat("a", 250) + `@b.co"}`,
	} {
		if w := call(t, s, machine, "", "POST", "/v1/feedback", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400 (%s)", name, w.Code, w.Body.String())
		}
	}
	// The limit is characters, not bytes: 4,800 two-byte letters pass, and so
	// do 2,400 emoji.
	for _, ok := range []string{strings.Repeat("é", 4800), strings.Repeat("🙂", 2400)} {
		if w := call(t, s, machine, "", "POST", "/v1/feedback", `{"text":"`+ok+`","kind":"question"}`); w.Code != http.StatusOK {
			t.Errorf("at the limit: %d %s", w.Code, w.Body.String())
		}
	}
	if n := len(got()); n != 2 {
		t.Fatalf("site got %d bodies, want only the two valid ones", n)
	}
	if logs.Len() != 0 {
		t.Errorf("refusals were logged: %s", logs.String())
	}
}

// The longest text with the version line still fits the site's 5,000.
func TestFeedbackFitsTheSiteLimit(t *testing.T) {
	line := "\n\n— " + feedbackVersionLine("v0.219.1-42-g87817248a-dirty")
	if n := utf16Len(strings.Repeat("x", feedbackTextMax) + line); n > 5000 {
		t.Fatalf("a message at the limit is %d UTF-16 units, the site takes 5000", n)
	}
}

// A site that fails is a 502 with an error that names neither the text nor
// the address; nothing is retried.
func TestFeedbackReportsAFailure(t *testing.T) {
	s, _, _, _ := supportServer(t)
	got := stubFeedback(t, http.StatusServiceUnavailable)
	w := call(t, s, machine, "", "POST", "/v1/feedback", `{"text":"private words","kind":"bug","email":"me@example.com"}`)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("feedback: %d, want 502", w.Code)
	}
	var e struct{ Error string }
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.Error == "" {
		t.Fatalf("502 body: %s", w.Body.String())
	}
	for _, leak := range []string{"private", "me@example.com", "127.0.0.1"} {
		if strings.Contains(e.Error, leak) {
			t.Errorf("error %q holds %q", e.Error, leak)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(got()); n != 1 {
		t.Fatalf("site got %d bodies, want exactly one (no retry)", n)
	}

	// And a site that cannot be reached at all.
	t.Setenv("CAPROCK_FEEDBACK_URL", "http://127.0.0.1:1/api/feedback")
	if w := call(t, s, machine, "", "POST", "/v1/feedback", `{"text":"hello","kind":"bug"}`); w.Code != http.StatusBadGateway {
		t.Fatalf("unreachable: %d, want 502", w.Code)
	}
}

// A phone that controls may send a message; a viewer may not.
func TestFeedbackFromThePhone(t *testing.T) {
	s, viewer, controller, _ := supportServer(t)
	got := stubFeedback(t, http.StatusOK)
	if w := call(t, s, testPhone, viewer, "POST", "/v1/feedback", `{"text":"from a viewer","kind":"bug"}`); w.Code != http.StatusForbidden {
		t.Errorf("viewer: %d, want 403", w.Code)
	}
	if w := call(t, s, testPhone, controller, "POST", "/v1/feedback", `{"text":"from the phone","kind":"bug"}`); w.Code != http.StatusOK {
		t.Fatalf("controller: %d %s", w.Code, w.Body.String())
	}
	bodies := got()
	if len(bodies) != 1 || bodies[0]["message"] != "from the phone" {
		t.Fatalf("site got %v", bodies)
	}
}
