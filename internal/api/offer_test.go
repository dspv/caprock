package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

// stubSite stands in for caprock.dev and records every body it receives.
// Tests never reach the real site: CAPROCK_OFFER_URL points here.
func stubSite(t *testing.T, status int) func() []map[string]any {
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
	t.Setenv("CAPROCK_OFFER_URL", site.URL)
	return func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any(nil), got...)
	}
}

func (e *env) offer(t *testing.T, body string) int {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/offer", bytes.NewReader([]byte(body)))
	r.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// What reaches the site is exactly the offer, its answers and the email when
// given — a field the dashboard adds is not forwarded, not even a version.
func TestOfferForwardsExactlyTheAnswers(t *testing.T) {
	e := newEnv(t)
	got := stubSite(t, http.StatusOK)

	if code := e.offer(t, `{"offer":"youtube","answers":{"q1":"8-12","q2":"over-70"},"email":" a@b.co ","machine":"x","sessions":12,"version":"9"}`); code != http.StatusOK {
		t.Fatalf("offer: %d", code)
	}
	if code := e.offer(t, `{"offer":"local-models","answers":{"q1":"coding","q2":"mac-24-64"}}`); code != http.StatusOK {
		t.Fatalf("offer without email: %d", code)
	}
	if code := e.offer(t, `{"offer":"team-needs","answers":{"q1":"cost-shipped","q2":"6-20"},"authors":4}`); code != http.StatusOK {
		t.Fatalf("the question for teams: %d", code)
	}
	if code := e.offer(t, `{"offer":"team-invite","answers":{"q1":"shared-memory","q2":"2-5"},"email":"a@b.co"}`); code != http.StatusOK {
		t.Fatalf("the question for teams after an invite: %d", code)
	}
	if code := e.offer(t, `{"offer":"team-steady","answers":{"q1":"cost-shipped","q2":"2-5"},"email":"a@b.co"}`); code != http.StatusOK {
		t.Fatalf("the question for teams at steady use: %d", code)
	}
	if code := e.offer(t, `{"offer":"team-spend","answers":{"q1":"shared-memory","q2":"6-20"},"email":"a@b.co"}`); code != http.StatusOK {
		t.Fatalf("the question for teams at a heavy week: %d", code)
	}
	if code := e.offer(t, `{"offer":"team-modal","answers":{"q1":"budgets-rules","q2":"6-20"},"email":"a@b.co"}`); code != http.StatusOK {
		t.Fatalf("the question for teams in the Teams window: %d", code)
	}
	// The first-run question: one answer, and whatever the page adds stays here.
	if code := e.offer(t, `{"offer":"found-via","answers":{"q1":"ai"},"version":"9","id":"x"}`); code != http.StatusOK {
		t.Fatalf("the first-run question: %d", code)
	}
	// The team-size question: one answer, the same way.
	if code := e.offer(t, `{"offer":"first-size","answers":{"q1":"6-plus"}}`); code != http.StatusOK {
		t.Fatalf("the team-size question: %d", code)
	}
	// The second step of its thanks: the size and the address, both required.
	if code := e.offer(t, `{"offer":"size-write","answers":{"q2":"21-50"},"email":" a@b.co ","version":"9"}`); code != http.StatusOK {
		t.Fatalf("the second step: %d", code)
	}
	// The same step under "2 to 5" (W605, H449).
	if code := e.offer(t, `{"offer":"first-size","answers":{"q1":"2-5"}}`); code != http.StatusOK {
		t.Fatalf("the team-size question, 2 to 5: %d", code)
	}
	if code := e.offer(t, `{"offer":"small-write","answers":{"q2":"2-5"},"email":" a@b.co ","version":"9"}`); code != http.StatusOK {
		t.Fatalf("the small team's second step: %d", code)
	}
	bodies := got()
	if len(bodies) != 12 {
		t.Fatalf("site got %d bodies, want 12", len(bodies))
	}
	want := []map[string]any{
		{"offer": "youtube", "answers": map[string]any{"q1": "8-12", "q2": "over-70"}, "email": "a@b.co"},
		{"offer": "local-models", "answers": map[string]any{"q1": "coding", "q2": "mac-24-64"}},
		{"offer": "team-needs", "answers": map[string]any{"q1": "cost-shipped", "q2": "6-20"}},
		{"offer": "team-invite", "answers": map[string]any{"q1": "shared-memory", "q2": "2-5"}, "email": "a@b.co"},
		{"offer": "team-steady", "answers": map[string]any{"q1": "cost-shipped", "q2": "2-5"}, "email": "a@b.co"},
		{"offer": "team-spend", "answers": map[string]any{"q1": "shared-memory", "q2": "6-20"}, "email": "a@b.co"},
		{"offer": "team-modal", "answers": map[string]any{"q1": "budgets-rules", "q2": "6-20"}, "email": "a@b.co"},
		{"offer": "found-via", "answers": map[string]any{"q1": "ai"}},
		{"offer": "first-size", "answers": map[string]any{"q1": "6-plus"}},
		{"offer": "size-write", "answers": map[string]any{"q2": "21-50"}, "email": "a@b.co"},
		{"offer": "first-size", "answers": map[string]any{"q1": "2-5"}},
		{"offer": "small-write", "answers": map[string]any{"q2": "2-5"}, "email": "a@b.co"},
	}
	for i := range want {
		if !reflect.DeepEqual(bodies[i], want[i]) {
			t.Errorf("site got %v, want exactly %v", bodies[i], want[i])
		}
	}
}

// Anything outside an offer's questions and answers, or a malformed email,
// is refused here and never reaches the site.
func TestOfferRefusesWhatIsNotAnAnswer(t *testing.T) {
	e := newEnv(t)
	got := stubSite(t, http.StatusOK)
	for _, body := range []string{
		``,
		`{}`,
		`{"offer":"other","answers":{"q1":"yes","q2":"no"}}`,
		`{"offer":"ads","answers":{"q1":"1-4","q2":"under-30"}}`,
		`{"offer":"ads","answers":{"q1":"under-4"}}`,
		`{"offer":"ads","answers":{"q1":"under-4","q2":"under-30","q3":"x"}}`,
		`{"offer":"ads","answers":{"q1":"yes","q2":"no"}}`,
		`{"offer":"second-brain","answers":{"q1":"yes","q2":"no"}}`,
		`{"offer":"local-models","answers":{"q1":"coding","q2":"mac-128"}}`,
		`{"offer":"team-needs","answers":{"q1":"cost-shipped","q2":"1"}}`,
		`{"offer":"team-needs","answers":{"q1":"a line of text","q2":"2-5"}}`,
		`{"offer":"team-modal","answers":{"q1":"cost-shipped","q2":"1"}}`,
		`{"offer":"found-via","answers":{}}`,
		`{"offer":"found-via","answers":{"q1":"a newsletter"}}`,
		`{"offer":"found-via","answers":{"q1":"search","q2":"2-5"}}`,
		`{"offer":"found-via","answers":{"q1":"search"},"email":"a@b.co"}`,
		`{"offer":"first-size","answers":{"q1":"6-20"}}`,
		`{"offer":"first-size","answers":{"q1":"alone"},"email":"a@b.co"}`,
		`{"offer":"size-write","answers":{"q2":"6-20"}}`,
		`{"offer":"size-write","answers":{"q2":"6-20"},"email":"  "}`,
		`{"offer":"size-write","answers":{"q2":"2-5"},"email":"a@b.co"}`,
		`{"offer":"size-write","answers":{"q1":"6-plus"},"email":"a@b.co"}`,
		`{"offer":"size-write","answers":{"q2":"6-20","q1":"6-plus"},"email":"a@b.co"}`,
		`{"offer":"size-write","answers":{"q2":"6-20"},"email":"not an address"}`,
		`{"offer":"small-write","answers":{"q2":"2-5"}}`,
		`{"offer":"small-write","answers":{"q2":"2-5"},"email":"  "}`,
		`{"offer":"small-write","answers":{"q2":"6-20"},"email":"a@b.co"}`,
		`{"offer":"small-write","answers":{"q2":"1"},"email":"a@b.co"}`,
		`{"offer":"small-write","answers":{"q1":"2-5"},"email":"a@b.co"}`,
		`{"offer":"small-write","answers":{"q2":"2-5","q1":"2-5"},"email":"a@b.co"}`,
		`{"offer":"small-write","answers":{"q2":"2-5"},"email":"not an address"}`,
		`{"offer":"ads","answers":{"q1":"under-4","q2":"under-30"},"email":"not an address"}`,
		`{"offer":"ads","answers":{"q1":"under-4","q2":"under-30"},"email":"Name <a@b.co>"}`,
		`{"offer":"ads","answers":{"q1":"under-4","q2":"under-30"},"email":"a@localhost"}`,
	} {
		if code := e.offer(t, body); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, code)
		}
	}
	if n := len(got()); n != 0 {
		t.Fatalf("site got %d bodies, want none", n)
	}
}

// A site that refuses is reported as a failure, so the card can say so and
// keep the answers for another try.
func TestOfferReportsARefusal(t *testing.T) {
	e := newEnv(t)
	stubSite(t, http.StatusTooManyRequests)
	if code := e.offer(t, `{"offer":"ads","answers":{"q1":"under-4","q2":"under-30"}}`); code != http.StatusBadGateway {
		t.Fatalf("offer: %d, want 502", code)
	}
}
