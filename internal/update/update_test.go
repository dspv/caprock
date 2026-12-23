package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// No test may reach the real endpoints: caprock.dev counts who asks, and a
// failing LatestURL falls back to GitHubURL. Port 0 refuses at once; a test
// that needs an answer points these at its own server.
func TestMain(m *testing.M) {
	LatestURL, GitHubURL = "http://127.0.0.1:0/caprock", "http://127.0.0.1:0/github"
	os.Exit(m.Run())
}

// A wrong "update available" badge is worse than none: it nags a user who is
// already current, or tells someone running their own build to "upgrade" to
// something older than what they compiled.
func TestNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"v0.8.0", "v0.8.1", true},
		{"v0.8.0", "v0.9.0", true},
		{"v0.8.0", "v1.0.0", true},
		{"0.8.0", "0.8.1", true}, // tags without the v prefix
		{"v0.8.1", "v0.8.1", false},
		{"v0.9.0", "v0.8.1", false}, // never downgrade
		{"v0.10.0", "v0.9.0", false},
		{"v0.9.0", "v0.10.0", true}, // numeric, not lexicographic
		// Builds nobody should be nagged about.
		{"dev", "v9.9.9", false},
		{"", "v9.9.9", false},
		{"v0.8.0-2-g46fd6bc", "v9.9.9", false},
		{"v0.8.0-dirty", "v9.9.9", false},
		// A local app build (make app-local) is stamped <last tag>-dev+<sha>:
		// the release it was built after is not news, a later one is.
		{"0.78.1-dev+abc1234", "v0.78.1", false},
		{"0.78.1-dev+abc1234.dirty.20261006T153000", "v0.78.1", false},
		{"0.78.1-dev+abc1234", "v0.78.0", false},
		{"0.78.1-dev+abc1234", "v0.78.2", true},
		// Garbage in, silence out.
		{"v0.8.0", "not-a-version", false},
		{"v0.8", "v0.9.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.current, c.latest); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.current, c.latest, got, c.want)
		}
	}
}

// Naming the wrong command sends a user to a package manager that does not own
// this binary, so an unknown install must produce no command at all.
func TestCommandForPath(t *testing.T) {
	cases := []struct{ exe, want string }{
		{"/opt/homebrew/Cellar/caprock/0.8.0/bin/caprock", "brew update && brew upgrade caprock"},
		{"/usr/local/Cellar/caprock/0.8.0/bin/caprock", "brew update && brew upgrade caprock"},
		{"/home/linuxbrew/.linuxbrew/bin/caprock", "brew update && brew upgrade caprock"},
		{`C:\Users\x\scoop\apps\caprock\0.8.0\caprock.exe`, "scoop update caprock"},
		{"/Users/x/go/bin/caprock", "go install github.com/dspv/caprock/cmd/caprock@latest"},
		// No package manager owns these — say nothing.
		{"/usr/local/bin/caprock", ""},
		{"/Users/x/Downloads/caprock", ""},
		{"/Users/x/dev/caprock/bin/caprock", ""},
	}
	for _, c := range cases {
		if got := commandForPath(c.exe); got != c.want {
			t.Errorf("commandForPath(%q) = %q, want %q", c.exe, got, c.want)
		}
	}
}

// A disabled checker must never touch the network — that is the whole opt-in
// contract, so it is asserted rather than assumed.
func TestDisabledCheckerReportsNothing(t *testing.T) {
	c := New()
	st := c.Status(false, "v0.8.0")
	if st.Enabled || st.Latest != "" || st.UpdateAvailable {
		t.Fatalf("disabled checker leaked state: %+v", st)
	}
	if st.URL == "" {
		t.Fatal("the release page is always safe to offer")
	}
}

func TestCheckAndStatus(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		// The request must carry nothing that identifies the machine.
		if len(r.Cookies()) != 0 || r.Header.Get("Authorization") != "" {
			t.Errorf("request carried identifying data: cookies=%d auth=%q", len(r.Cookies()), r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"tag_name":"v0.9.0"}`))
	}))
	defer srv.Close()

	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()

	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC)
	c := New()
	c.Now = func() time.Time { return now }
	if err := c.Check(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	st := c.Status(true, "v0.8.0")
	if !st.UpdateAvailable || st.Latest != "v0.9.0" || st.CheckedAt == 0 {
		t.Fatalf("expected an available update: %+v", st)
	}

	// Throttled: a second check inside the interval must not hit the network.
	if err := c.Check(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("throttle failed: %d requests", hits)
	}
	// Forced checks bypass the throttle.
	if err := c.Check(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if hits != 2 {
		t.Fatalf("forced check did not run: %d requests", hits)
	}
}

// A failed check must degrade to "we don't know", never to a broken dashboard.
func TestCheckFailureIsNotFatal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()

	c := New()
	if err := c.Check(context.Background(), true); err == nil {
		t.Fatal("expected an error")
	}
	st := c.Status(true, "v0.8.0")
	if st.UpdateAvailable {
		t.Fatal("a failed check must not claim an update")
	}
	if st.Error == "" {
		t.Fatal("the failure should be visible to the user")
	}
}

// A tap is not served by the Homebrew API: it is read from a local git clone
// that `brew upgrade` refreshes only through auto-update, which runs at most
// once every 24 hours. Without `brew update` first, a user who ran any brew
// command earlier that day is told "already installed" for a release that has
// been public for hours — and the command Caprock gave them looks broken.
// Reported by a user on the day v0.31.1 shipped.
func TestBrewCommandRefreshesTheTapFirst(t *testing.T) {
	for _, exe := range []string{
		"/opt/homebrew/Cellar/caprock/0.8.0/bin/caprock",
		"/usr/local/Cellar/caprock/0.8.0/bin/caprock",
		"/home/linuxbrew/.linuxbrew/bin/caprock",
	} {
		got := commandForPath(exe)
		if !strings.HasPrefix(got, "brew update") {
			t.Errorf("commandForPath(%q) = %q, want it to refresh the tap first", exe, got)
		}
	}
}

// The release notes ride along with the tag: GitHub returns both in one
// response, so showing "what's new" costs no extra request and no extra
// exposure. What matters is that a long body is cut to something a dialog can
// hold, and cut at a line rather than mid-word.
func TestTrimNotes(t *testing.T) {
	if got := trimNotes("  hello\r\nworld  "); got != "hello\nworld" {
		t.Errorf("trimNotes = %q, want CRLF normalised and trimmed", got)
	}
	if got := trimNotes(""); got != "" {
		t.Errorf("trimNotes(\"\") = %q, want empty", got)
	}

	// A body far past the limit is cut at a line boundary. The bound is stated
	// as a fixed number rather than as `notesLimit`, because comparing the
	// constant against itself passes however the constant is changed — which
	// is a test that cannot fail.
	long := strings.Repeat("a line of release notes\n", 5000)
	got := trimNotes(long)
	if len(got) >= len(long) {
		t.Errorf("trimNotes kept all %d bytes, want it cut", len(got))
	}
	if len(got) > 8000 {
		t.Errorf("trimNotes kept %d bytes, want a dialog-sized excerpt", len(got))
	}
	if strings.HasSuffix(got, "a li") || strings.HasSuffix(got, "a lin") {
		t.Errorf("trimNotes cut mid-word: %q", got[len(got)-20:])
	}

	// One enormous line with nowhere to cut still has to be bounded.
	if got := trimNotes(strings.Repeat("x", 100_000)); len(got) > 8000 {
		t.Errorf("trimNotes kept %d bytes of an unbroken line, want it bounded", len(got))
	}
}

// A note must never be shown beside a version it does not describe: the
// version it belongs to travels with it.
func TestStatusPairsNotesWithTheirVersion(t *testing.T) {
	c := New()
	c.latest, c.notes, c.checkedAt = "v9.9.9", "* fixed a thing", c.Now()
	st := c.Status(true, "v0.1.0")
	if st.Notes != "* fixed a thing" {
		t.Errorf("Notes = %q, want the release body", st.Notes)
	}
	if st.NotesFor != "v9.9.9" {
		t.Errorf("NotesFor = %q, want the version the notes describe", st.NotesFor)
	}
}

// A check that finds nothing new asks with the ETag it was given, so an
// unchanged release costs a 304 and no body, and keeps what was known.
func TestConditionalCheckKeepsTheCachedRelease(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("If-None-Match"))
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write([]byte(`{"tag_name":"v0.9.0","body":"notes"}`))
	}))
	defer srv.Close()
	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()

	now := time.Unix(1_800_000_000, 0)
	c := New()
	c.Now = func() time.Time { return now }
	c.IsDir = func(string) bool { return false }
	if err := c.Check(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	// Within the interval: no request at all.
	now = now.Add(Interval - time.Minute)
	if err := c.Check(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 {
		t.Fatalf("checked %d times within the interval, want once", len(seen))
	}
	// Past it: a conditional request, answered 304.
	now = now.Add(2 * time.Minute)
	if err := c.Check(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != "" || seen[1] != `"v1"` {
		t.Fatalf("If-None-Match sent: %q", seen)
	}
	st := c.Status(true, "v0.8.0")
	if st.Latest != "v0.9.0" || st.Notes != "notes" || !st.UpdateAvailable || st.Error != "" {
		t.Fatalf("a 304 lost the cached release: %+v", st)
	}
	if st.CheckedAt != now.UnixMilli() {
		t.Fatalf("a 304 is a successful check: checked_at %d, want %d", st.CheckedAt, now.UnixMilli())
	}
}

// The desktop app's own command is offered only when the cask installed it,
// beside the daemon's, and never while checks are off.
func TestAppCommandFromTheCask(t *testing.T) {
	c := New()
	c.latest = "v9.0.0"
	c.checkedAt = time.Now()
	c.IsDir = func(p string) bool { return p == "/opt/homebrew/Caskroom/caprock-app" }
	if st := c.Status(true, "v0.8.0"); st.AppCommand != "brew update && brew upgrade --cask caprock-app" {
		t.Fatalf("cask installed: app_command %q", st.AppCommand)
	}
	if st := c.Status(false, "v0.8.0"); st.AppCommand != "" {
		t.Fatalf("checks off: app_command %q", st.AppCommand)
	}
	if st := c.Status(true, "v9.0.0"); st.AppCommand != "" {
		t.Fatalf("up to date: app_command %q", st.AppCommand)
	}
	c.IsDir = func(string) bool { return false }
	if st := c.Status(true, "v0.8.0"); st.AppCommand != "" {
		t.Fatalf("no cask: app_command %q", st.AppCommand)
	}
}

// Releases ship several times a day: a background check is due every 15
// minutes, and the default says so.
func TestAReleaseCheckIsDueEveryFifteenMinutes(t *testing.T) {
	if c := New(); c.MinInterval != 15*time.Minute || Interval != 15*time.Minute {
		t.Fatalf("interval %v, want 15 minutes", c.MinInterval)
	}
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"tag_name":"v0.9.0"}`))
	}))
	defer srv.Close()
	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()

	now := time.Unix(1_800_000_000, 0)
	c := New()
	c.Now = func() time.Time { return now }
	// Ticks every five minutes for three hours: one request per 15 minutes.
	for i := 0; i <= 36; i++ {
		_ = c.Check(context.Background(), false)
		now = now.Add(5 * time.Minute)
	}
	if hits != 13 {
		t.Fatalf("%d requests in three hours of 5-minute ticks, want 13 (start + every 15 minutes)", hits)
	}
}

// fakeRelease serves one release and counts the requests.
func fakeRelease(t *testing.T) *int {
	t.Helper()
	hits := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*hits++
		_, _ = w.Write([]byte(`{"tag_name":"v0.9.0"}`))
	}))
	t.Cleanup(srv.Close)
	old := LatestURL
	LatestURL = srv.URL
	t.Cleanup(func() { LatestURL = old })
	return hits
}

// A window brought to the front asks for a check: it runs when the last one
// is ten minutes old, and not sooner, however often the window is focused.
func TestACheckOnFocusRunsOncePerTenMinutes(t *testing.T) {
	hits := fakeRelease(t)
	now := time.Unix(1_800_000_000, 0)
	c := New()
	c.Now = func() time.Time { return now }
	if c.SoonAfter != 10*time.Minute || SoonInterval != 10*time.Minute {
		t.Fatalf("focus floor %v, want 10 minutes", c.SoonAfter)
	}
	_ = c.CheckSoon(context.Background()) // never checked: due at once
	for i := 0; i < 9; i++ {              // focused every minute
		now = now.Add(time.Minute)
		_ = c.CheckSoon(context.Background())
	}
	if *hits != 1 {
		t.Fatalf("%d requests in nine minutes of focus, want 1", *hits)
	}
	now = now.Add(time.Minute)
	_ = c.CheckSoon(context.Background())
	if *hits != 2 {
		t.Fatalf("%d requests at ten minutes, want 2", *hits)
	}
}

// Focus checks and the background tick share one clock: together they never
// send more than one unforced request per ten minutes.
func TestFocusAndTickTogetherStayUnderOnePerTenMinutes(t *testing.T) {
	hits := fakeRelease(t)
	start := time.Unix(1_800_000_000, 0)
	now := start
	c := New()
	c.Now = func() time.Time { return now }
	// Two hours, one minute at a time: a tick every five minutes and a
	// focus every minute.
	for m := 0; m <= 120; m++ {
		if m%5 == 0 {
			_ = c.Check(context.Background(), false)
		}
		_ = c.CheckSoon(context.Background())
		now = now.Add(time.Minute)
	}
	if *hits > 13 { // start + one per 10 minutes over 120 minutes
		t.Fatalf("%d requests in two hours, want at most 13", *hits)
	}
	if *hits < 12 {
		t.Fatalf("%d requests in two hours of focus, want a check every ten minutes", *hits)
	}
}

// A failed check is not retried on focus before FailRetry; Check now
// (forced) still goes through.
func TestAFocusCheckWaitsOutAFailure(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()
	now := time.Unix(1_800_000_000, 0)
	c := New()
	c.Now = func() time.Time { return now }
	_ = c.CheckSoon(context.Background())
	now = now.Add(SoonInterval + time.Minute) // past the focus floor, inside FailRetry
	_ = c.CheckSoon(context.Background())
	if hits != 1 {
		t.Fatalf("%d requests, want the failure waited out", hits)
	}
	_ = c.Check(context.Background(), true)
	if hits != 2 {
		t.Fatalf("a forced check was held back: %d requests", hits)
	}
}

// A sleeping Mac stops the monotonic clock: the interval is measured on the
// wall clock, so the check due during the night runs on the first tick
// after waking.
func TestTheIntervalIsWallClockAcrossSleep(t *testing.T) {
	before := time.Now() // carries a monotonic reading
	after := before.Round(0).Add(8 * time.Hour)
	if got := since(after, before); got != 8*time.Hour {
		t.Fatalf("since = %v, want 8h", got)
	}
}

// Offline, a failed check is retried after FailRetry, not on every tick;
// a check the user asks for is never held back.
func TestAFailedCheckWaitsBeforeTheNext(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()

	now := time.Unix(1_800_000_000, 0)
	c := New()
	c.Now = func() time.Time { return now }
	_ = c.Check(context.Background(), false)
	now = now.Add(5 * time.Minute)
	_ = c.Check(context.Background(), false)
	if hits != 1 {
		t.Fatalf("%d requests 5 min after a failure, want 1", hits)
	}
	_ = c.Check(context.Background(), true)
	if hits != 2 {
		t.Fatalf("a forced check was held back: %d", hits)
	}
	now = now.Add(FailRetry)
	_ = c.Check(context.Background(), false)
	if hits != 3 {
		t.Fatalf("no retry after FailRetry: %d", hits)
	}
}

// endpoint is a fake release endpoint: its status, tag and ETag can change
// between checks, and it keeps every request's If-None-Match.
type endpoint struct {
	status    int
	tag, etag string
	seen      []string
}

func (e *endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	inm := r.Header.Get("If-None-Match")
	e.seen = append(e.seen, inm)
	if e.status != http.StatusOK {
		w.WriteHeader(e.status)
		return
	}
	if inm != "" && inm == e.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", e.etag)
	_, _ = w.Write([]byte(`{"tag_name":"` + e.tag + `","body":"notes of ` + e.tag + `"}`))
}

// twoEndpoints points the checker at a fake caprock.dev and a fake GitHub.
func twoEndpoints(t *testing.T, site, gh *endpoint) {
	t.Helper()
	siteSrv, ghSrv := httptest.NewServer(site), httptest.NewServer(gh)
	oldLatest, oldGitHub := LatestURL, GitHubURL
	LatestURL, GitHubURL = siteSrv.URL, ghSrv.URL
	t.Cleanup(func() {
		LatestURL, GitHubURL = oldLatest, oldGitHub
		siteSrv.Close()
		ghSrv.Close()
	})
}

func wantLatest(t *testing.T, c *Checker, tag string) {
	t.Helper()
	st := c.Status(true, "v0.1.0")
	if st.Latest != tag || st.Notes != "notes of "+tag || st.Error != "" || st.CheckedAt == 0 {
		t.Fatalf("status %+v, want %s and its notes with no error", st, tag)
	}
}

// caprock.dev answers: GitHub is not asked, and the request says nothing but
// that a Caprock asked.
func TestCaprockDevAnswers(t *testing.T) {
	gh := &endpoint{status: 200, tag: "v0.9.0", etag: `"gh"`}
	twoEndpoints(t, &endpoint{}, gh)
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		_, _ = w.Write([]byte(`{"tag_name":"v0.9.0","body":"notes of v0.9.0"}`))
	}))
	defer srv.Close()
	LatestURL = srv.URL + "/api/release/latest"

	c := New()
	if err := c.Check(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	wantLatest(t, c, "v0.9.0")
	if len(gh.seen) != 0 {
		t.Fatalf("GitHub was asked %d times though caprock.dev answered", len(gh.seen))
	}
	if got.Method != http.MethodGet || got.URL.RequestURI() != "/api/release/latest" || got.ContentLength != 0 {
		t.Errorf("request %s %s with %d bytes, want a bare GET", got.Method, got.URL.RequestURI(), got.ContentLength)
	}
	for name, v := range got.Header {
		switch name {
		case "User-Agent":
			if got.UserAgent() != "caprock" {
				t.Errorf("User-Agent %q, want exactly caprock", got.UserAgent())
			}
		case "Accept", "Accept-Encoding":
		default:
			t.Errorf("the request carries %s: %q", name, v)
		}
	}
}

// Whatever caprock.dev gets wrong, GitHub is asked and the check succeeds.
func TestGitHubAnswersWhenCaprockDevDoesNot(t *testing.T) {
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	for name, h := range map[string]http.HandlerFunc{
		"502":               reply(502, ""),
		"404 page":          reply(404, "<html>"),
		"no tag":            reply(200, `{"body":"x"}`),
		"not JSON":          reply(200, "<html>"),
		"304 not asked for": reply(304, ""),
		"unreachable":       nil,
	} {
		t.Run(name, func(t *testing.T) {
			gh := &endpoint{status: 200, tag: "v0.9.0", etag: `"gh"`}
			twoEndpoints(t, &endpoint{}, gh)
			srv := httptest.NewServer(h)
			LatestURL = srv.URL
			if h == nil {
				srv.Close()
			} else {
				defer srv.Close()
			}
			c := New()
			if err := c.Check(context.Background(), true); err != nil {
				t.Fatal(err)
			}
			wantLatest(t, c, "v0.9.0")
			if len(gh.seen) != 1 {
				t.Fatalf("GitHub was asked %d times, want once", len(gh.seen))
			}
		})
	}
}

// caprock.dev's ETag and GitHub's differ: each is sent back only to the
// address that gave it, through an outage and after it.
func TestEachETagGoesOnlyWhereItCameFrom(t *testing.T) {
	site := &endpoint{status: 200, tag: "v0.9.0", etag: `"v0.9.0"`}
	gh := &endpoint{status: 200, tag: "v0.9.0", etag: `"gh"`}
	twoEndpoints(t, site, gh)
	c := New()
	check := func() {
		t.Helper()
		if err := c.Check(context.Background(), true); err != nil {
			t.Fatal(err)
		}
		wantLatest(t, c, "v0.9.0")
	}
	check() // caprock.dev, in full
	check() // caprock.dev, 304
	site.status = 502
	check() // GitHub, in full: its ETag is not known yet
	check() // GitHub, 304
	site.status = 200
	check() // caprock.dev again, in full
	check() // and 304
	if got, want := strings.Join(site.seen, "|"), `|"v0.9.0"|"v0.9.0"|||"v0.9.0"`; got != want {
		t.Errorf("caprock.dev was sent %s, want %s", got, want)
	}
	if got, want := strings.Join(gh.seen, "|"), `|"gh"`; got != want {
		t.Errorf("GitHub was sent %s, want %s", got, want)
	}
}

// Both down: the error names both, and a cancelled check asks no one else.
func TestBothEndpointsDown(t *testing.T) {
	gh := &endpoint{status: 503}
	twoEndpoints(t, &endpoint{status: 502}, gh)
	c := New()
	err := c.Check(context.Background(), true)
	if err == nil || !strings.Contains(err.Error(), "502") || !strings.Contains(err.Error(), "503") {
		t.Fatalf("error %v, want both failures", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Check(ctx, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want the cancellation", err)
	}
	if len(gh.seen) != 1 {
		t.Fatalf("GitHub was asked %d times, want once", len(gh.seen))
	}
}

// A click that works with release checks off asks GitHub alone: caprock.dev
// counts release checks, and this is not one.
func TestLatestFromGitHubNeverAsksCaprockDev(t *testing.T) {
	site := &endpoint{status: 200, tag: "v0.9.0"}
	twoEndpoints(t, site, &endpoint{status: 200, tag: "v0.9.1"})
	tag, err := New().LatestFromGitHub(context.Background())
	if err != nil || tag != "v0.9.1" {
		t.Fatalf("tag %q, err %v", tag, err)
	}
	if len(site.seen) != 0 {
		t.Fatal("caprock.dev was asked")
	}
}
