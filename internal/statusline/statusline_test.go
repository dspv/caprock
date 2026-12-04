package statusline

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/config"
)

// TestMain points the whole package at a temporary data directory. Run reads
// runtime.json from the data directory and posts what it parsed to the daemon
// it names; a test that forgot to isolate itself posted this file's 2030
// fixture into the owner's live database (see migration 0030). Tests that need
// their own directory still set one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "caprock-statusline-test")
	if err != nil {
		panic(err)
	}
	os.Setenv(config.EnvDataDir, dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// The command prints a status line from the stdin JSON and never fails — malformed
// input, empty input, and missing rate_limits all produce clean output/exit.
func TestRenderFromStdin(t *testing.T) {
	in := `{"session_id":"s1","model":{"display_name":"Opus"},"context_window":{"used_percentage":8},` +
		`"cost":{"total_cost_usd":0.012},"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":1900000000}}}`
	var out bytes.Buffer
	Run(strings.NewReader(in), &out)
	got := out.String()
	for _, want := range []string{"Opus", "ctx 8%", "$0.01", "5h", "24", "resets"} {
		if !strings.Contains(got, want) {
			t.Fatalf("status line missing %q: %q", want, got)
		}
	}
}

func TestNoRateLimitsStillRenders(t *testing.T) {
	var out bytes.Buffer
	Run(strings.NewReader(`{"model":{"display_name":"Sonnet"},"context_window":{"used_percentage":3}}`), &out)
	got := out.String()
	if !strings.Contains(got, "Sonnet") || strings.Contains(got, "5h") {
		t.Fatalf("unexpected line without rate limits: %q", got)
	}
}

func TestMalformedAndEmptyInputAreSafe(t *testing.T) {
	var out bytes.Buffer
	Run(strings.NewReader("not json at all"), &out) // must not panic
	if out.Len() != 0 {
		t.Fatalf("malformed input produced output: %q", out.String())
	}
	out.Reset()
	Run(strings.NewReader(""), &out) // empty stdin
	if out.Len() != 0 {
		t.Fatalf("empty stdin produced output: %q", out.String())
	}
}

// Colour thresholds: >85 red, 60–85 amber, else green.
func TestColorThresholds(t *testing.T) {
	cases := map[float64]string{20: "32", 70: "33", 95: "31"}
	for pct, code := range cases {
		got := colorPct("5h", pct)
		if !strings.Contains(got, "\x1b["+code+"m") {
			t.Fatalf("pct %.0f: want SGR %s, got %q", pct, code, got)
		}
	}
}

// A 5-hour window without resets_at must not leave a trailing space that turns
// the " · " separator into a double space.
func TestRenderNoTrailingSpaceWithoutReset(t *testing.T) {
	var in input
	if err := json.Unmarshal([]byte(`{"rate_limits":{"five_hour":{"used_percentage":40},"seven_day":{"used_percentage":20}}}`), &in); err != nil {
		t.Fatal(err)
	}
	out := render(in)
	if strings.Contains(out, "  ") {
		t.Fatalf("double space in render output: %q", out)
	}
}

// resetIn is empty for a missing/zero/negative reset time, and formatted otherwise.
func TestResetIn(t *testing.T) {
	if resetIn(0) != "" || resetIn(-5) != "" {
		t.Fatal("resetIn should be empty for non-positive input")
	}
	if got := resetIn(1_000_000_000); !strings.HasPrefix(got, "resets ") {
		t.Fatalf("resetIn format: %q", got)
	}
}

// post forwards only the whitelisted rate-limit windows to the daemon, with the
// bearer token, and is fire-and-forget. This exercises the happy path and, more
// importantly, asserts the whitelist: no prompt/model/cost content is ever sent.
func TestPostForwardsWhitelistedBodyWithAuth(t *testing.T) {
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	// Point the statusline at a data dir whose runtime.json names the test server.
	dir := t.TempDir()
	t.Setenv(config.EnvDataDir, dir)
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	rt, err := config.NewRuntime(port, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.WriteRuntime(dir, rt); err != nil {
		t.Fatal(err)
	}

	post(forward{
		SessionID: "sess-1",
		FiveHour:  &window{UsedPercentage: 42, ResetsAt: 1_900_000_000},
	})

	if !strings.HasPrefix(gotAuth, "Bearer ") || !strings.Contains(gotAuth, rt.Token) {
		t.Fatalf("auth header wrong: %q", gotAuth)
	}
	if !strings.Contains(gotBody, "sess-1") || !strings.Contains(gotBody, "five_hour") || !strings.Contains(gotBody, "42") {
		t.Fatalf("body missing whitelisted fields: %q", gotBody)
	}
	// The whitelist is a promise: no room for prompt/model/cost content.
	for _, forbidden := range []string{"prompt", "model", "cost", "display_name"} {
		if strings.Contains(gotBody, forbidden) {
			t.Fatalf("forbidden field %q leaked into the forwarded body: %q", forbidden, gotBody)
		}
	}
}

// post must not panic or block when the daemon is down (no runtime.json).
func TestPostSilentWhenDaemonDown(t *testing.T) {
	t.Setenv(config.EnvDataDir, t.TempDir()) // no runtime.json
	post(forward{SessionID: "x", FiveHour: &window{UsedPercentage: 1}})
	// Reaching here without panic/hang is the assertion.
}

// Rich mode adds the daemon's counters to the line.
func TestRichModeAddsCounters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"turns":4,"tool_calls":23,"tokens_in":80000,"tokens_out":35600,"cache_read":1520000,"cache_write":40000}`)
	}))
	defer srv.Close()
	pointAtServer(t, srv.URL)

	var out bytes.Buffer
	RunWith(strings.NewReader(`{"session_id":"s1","model":{"display_name":"Opus"}}`), &out, Options{Rich: true, Width: 500})
	got := out.String()
	for _, want := range []string{"Opus", "4 turns", "23 steps", "cache −", "in 80.0K", "out 35.6K"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rich line missing %q: %q", want, got)
		}
	}
}

// The contract this feature had to defend: rich mode may never cost the user
// more than the extra segments. A daemon that is down, slow, or refusing must
// yield exactly the plain line.
func TestRichModeFallsBackToPlainLine(t *testing.T) {
	const stdin = `{"session_id":"s1","model":{"display_name":"Opus"},"context_window":{"used_percentage":8}}`

	var plain bytes.Buffer
	RunWith(strings.NewReader(stdin), &plain, Options{Width: 500}) // Rich false → no daemon call

	t.Run("daemon down", func(t *testing.T) {
		t.Setenv(config.EnvDataDir, t.TempDir()) // no runtime.json
		var out bytes.Buffer
		RunWith(strings.NewReader(stdin), &out, Options{Rich: true, Width: 500})
		if out.String() != plain.String() {
			t.Fatalf("daemon down changed the line:\n got %q\nwant %q", out.String(), plain.String())
		}
	})

	t.Run("daemon errors", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()
		pointAtServer(t, srv.URL)
		var out bytes.Buffer
		RunWith(strings.NewReader(stdin), &out, Options{Rich: true, Width: 500})
		if out.String() != plain.String() {
			t.Fatalf("daemon error changed the line: %q", out.String())
		}
	})

	t.Run("daemon returns junk", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "definitely not json")
		}))
		defer srv.Close()
		pointAtServer(t, srv.URL)
		var out bytes.Buffer
		RunWith(strings.NewReader(stdin), &out, Options{Rich: true, Width: 500})
		if out.String() != plain.String() {
			t.Fatalf("junk response changed the line: %q", out.String())
		}
	})
}

// A daemon that never answers must not hold the line hostage: the read is
// bounded, so the user waits statsBudget at worst and still gets the plain line.
func TestRichModeIsBoundedWhenDaemonHangs(t *testing.T) {
	// Ordering matters: Close waits for the in-flight handler, so the handler
	// must be released before it, i.e. this defer has to be registered after.
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release // never answers within the budget
	}))
	defer srv.Close()
	defer close(release)
	pointAtServer(t, srv.URL)

	start := time.Now()
	var out bytes.Buffer
	RunWith(strings.NewReader(`{"session_id":"s1","model":{"display_name":"Opus"}}`), &out, Options{Rich: true, Width: 500})
	elapsed := time.Since(start)

	if !strings.Contains(out.String(), "Opus") {
		t.Fatalf("no line printed when the daemon hung: %q", out.String())
	}
	// Generous headroom over statsBudget for slow CI; the point is that it is
	// bounded at all, not the exact figure. Measured locally this path costs
	// ~46ms against a daemon that never answers, against a ~0.6ms healthy read.
	if elapsed > 2*time.Second {
		t.Fatalf("rich read was not bounded: took %s", elapsed)
	}
}

// A session the daemon has no counters for yet renders the plain line, not a
// row of zeros claiming nothing has happened.
func TestRichModeZeroStatsAddsNothing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"turns":0,"tool_calls":0,"tokens_in":0,"tokens_out":0,"cache_read":0,"cache_write":0}`)
	}))
	defer srv.Close()
	pointAtServer(t, srv.URL)

	var out bytes.Buffer
	RunWith(strings.NewReader(`{"session_id":"s1","model":{"display_name":"Opus"}}`), &out, Options{Rich: true, Width: 500})
	if got := out.String(); got != brandMark+" · Opus" {
		t.Fatalf("zero counters should add nothing, got %q", got)
	}
}

// Rich mode without a session id must not call the daemon at all.
func TestRichModeSkipsCallWithoutSessionID(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	}))
	defer srv.Close()
	pointAtServer(t, srv.URL)

	var out bytes.Buffer
	RunWith(strings.NewReader(`{"model":{"display_name":"Opus"}}`), &out, Options{Rich: true, Width: 500})
	if called {
		t.Fatal("called the daemon with no session id")
	}
}

// A narrow terminal drops the counters, never the plan window the user came to
// read, and never overflows once the essentials alone fit.
func TestNarrowTerminalDropsCountersNotEssentials(t *testing.T) {
	var in input
	if err := json.Unmarshal([]byte(`{"model":{"display_name":"Opus 4.1"},"context_window":{"used_percentage":8},`+
		`"rate_limits":{"five_hour":{"used_percentage":91}}}`), &in); err != nil {
		t.Fatal(err)
	}
	st := &stats{Turns: 4, ToolCalls: 23, TokensIn: 80000, TokensOut: 35600, CacheRead: 1520000, CacheWrite: 40000}

	wide := renderWidth(in, st, 200)
	if !strings.Contains(wide, "4 turns") {
		t.Fatalf("wide line should carry the counters: %q", wide)
	}

	// The counters degrade one at a time rather than as a block: an 80-column
	// terminal — the default, and where most users are — keeps the two
	// counters worth watching instead of losing all four to save one column.
	mid := renderWidth(in, st, 80)
	if !strings.Contains(mid, "turns") {
		t.Fatalf("80 columns should keep turns/steps: %q", mid)
	}
	if strings.Contains(mid, "in 80.0K") {
		t.Fatalf("80 columns should drop the token totals first: %q", mid)
	}
	if displayWidth(mid) > 80 {
		t.Fatalf("80-column line overflows: width %d in %q", displayWidth(mid), mid)
	}

	narrow := renderWidth(in, st, 40)
	if strings.Contains(narrow, "turns") || strings.Contains(narrow, "cache") {
		t.Fatalf("narrow line kept the counters: %q", narrow)
	}
	for _, want := range []string{"Opus 4.1", "ctx 8%", "5h"} {
		if !strings.Contains(narrow, want) {
			t.Fatalf("narrow line dropped an essential %q: %q", want, narrow)
		}
	}
	if displayWidth(narrow) > 40 {
		t.Fatalf("narrow line overflows: width %d in %q", displayWidth(narrow), narrow)
	}
}

// displayWidth counts what the terminal draws — runes, not bytes, and not the
// colour codes. Getting this wrong is what would make a coloured line wrap.
func TestDisplayWidthIgnoresANSIAndCountsRunes(t *testing.T) {
	if got := displayWidth(colorPct("5h", 42)); got != len("5h 42%") {
		t.Fatalf("ANSI counted: got %d, want %d", got, len("5h 42%"))
	}
	if got := displayWidth("γειάσου"); got != 7 {
		t.Fatalf("multibyte runes counted as bytes: got %d", got)
	}
}

func TestCompactTokens(t *testing.T) {
	for in, want := range map[int64]string{0: "0", 812: "812", 35_600: "35.6K", 1_500_000: "1.5M"} {
		if got := compactTokens(in); got != want {
			t.Fatalf("compactTokens(%d) = %q, want %q", in, got, want)
		}
	}
}

// COLUMNS drives the width; absent or absurd values fall back to 80 rather than
// guessing wide, because a wrapped status line costs a screen row every message.
func TestTerminalWidthFromCOLUMNS(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	if got := terminalWidth(); got != 120 {
		t.Fatalf("COLUMNS ignored: %d", got)
	}
	for _, bad := range []string{"", "wide", "3", "-10"} {
		t.Setenv("COLUMNS", bad)
		if got := terminalWidth(); got != defaultWidth {
			t.Fatalf("COLUMNS=%q gave %d, want %d", bad, got, defaultWidth)
		}
	}
}

// pointAtServer writes a runtime.json in a temp data dir naming the test server,
// so the statusline's daemon calls reach it.
func pointAtServer(t *testing.T, url string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.EnvDataDir, dir)
	port, err := strconv.Atoi(strings.TrimPrefix(url, "http://127.0.0.1:"))
	if err != nil {
		t.Fatal(err)
	}
	rt, err := config.NewRuntime(port, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.WriteRuntime(dir, rt); err != nil {
		t.Fatal(err)
	}
}

// The cut is weighed at the session model's own cache-read rate (#1113):
// Opus 5.5 reads at 0.05x of input, so the same tokens cut more of its bill
// than at the 0.10x a model with no row is weighed at.
func TestCacheSegmentUsesTheModelsOwnRate(t *testing.T) {
	st := &stats{Turns: 1, TokensIn: 100_000, CacheRead: 1_000_000, CacheWrite: 100_000}
	var opus input
	if err := json.Unmarshal([]byte(`{"model":{"id":"claude-opus-5-5","display_name":"Opus 5.5"}}`), &opus); err != nil {
		t.Fatal(err)
	}
	// (1.2M - (100k + 125k + 50k)) / 1.2M = 77%; at 0.10x it is 73%.
	if got := renderWidth(opus, st, 500); !strings.Contains(got, "cache −77%") {
		t.Fatalf("opus 5.5: %q, want cache −77%%", got)
	}
	if got := renderWidth(input{}, st, 500); !strings.Contains(got, "cache −73%") {
		t.Fatalf("no model: %q, want cache −73%%", got)
	}
}

// The cache segment reports what the cache cut off the bill, not how often it
// was hit. This is the whole reason it is not a hit rate: on real sessions the
// cached reads outnumber uncached input by orders of magnitude, so a hit rate
// is 100% for everybody and says nothing. Two sessions with very different
// cache economics must produce different numbers here.
func TestCacheSegmentDiscriminatesBetweenSessions(t *testing.T) {
	// Shaped like this machine's real rows: tiny uncached input against
	// millions of cached reads. A hit rate would render 100% for both.
	heavy := renderWidth(input{}, &stats{Turns: 1, TokensIn: 41_083, CacheRead: 6_684_979_254, CacheWrite: 1_000_000}, 500)
	// A session that writes far more cache than it ever reads back.
	light := renderWidth(input{}, &stats{Turns: 1, TokensIn: 41_083, CacheRead: 10_000, CacheWrite: 5_000_000}, 500)

	// The session that reuses its cache shows a large, specific cut.
	if !strings.Contains(heavy, "cache −90%") {
		t.Fatalf("heavy-reuse session: want a large cut, got %q", heavy)
	}
	// The write-dominated one saves nothing — writes are billed above list
	// price, so the cache genuinely cost it more than it returned. It must say
	// nothing rather than print a saving, which is the whole point of gating
	// the segment on a positive cut.
	if strings.Contains(light, "cache") {
		t.Fatalf("write-dominated session claimed a saving: %q", light)
	}
}

// The line carries the mark, in both modes, so it is identifiably Caprock's
// rather than an anonymous row of figures — the glyph alone, with no wordmark.
func TestBrandOnEveryLine(t *testing.T) {
	var plain bytes.Buffer
	RunWith(strings.NewReader(`{"model":{"display_name":"Opus"}}`), &plain, Options{Width: 200})
	if !strings.HasPrefix(plain.String(), brandMark) {
		t.Fatalf("plain line does not lead with the mark: %q", plain.String())
	}
	if strings.Contains(plain.String(), "caprock") {
		t.Fatalf("the line spells out the name; the mark alone is the badge: %q", plain.String())
	}
	// The mark is the amber glyph the favicon draws.
	if !strings.Contains(brandMark, "⛰") || !strings.Contains(brandMark, "\x1b[33m") {
		t.Fatalf("mark is not the amber glyph: %q", brandMark)
	}
}

// The mark survives at every width, and costs little enough that an 80-column
// terminal still shows the counters beside it.
func TestBrandSurvivesEveryWidth(t *testing.T) {
	var in input
	if err := json.Unmarshal([]byte(`{"model":{"display_name":"Opus 5"},"context_window":{"used_percentage":34},`+
		`"cost":{"total_cost_usd":1.234},"rate_limits":{"five_hour":{"used_percentage":91,"resets_at":1788700000}}}`), &in); err != nil {
		t.Fatal(err)
	}
	st := &stats{Turns: 113, ToolCalls: 118, TokensIn: 226, TokensOut: 59_400, CacheRead: 5_800_000, CacheWrite: 40_000}

	wide := renderWidth(in, st, 200)
	if !strings.Contains(wide, brandMark) || strings.Contains(wide, "caprock") {
		t.Fatalf("wide line should carry the mark and not the name: %q", wide)
	}

	// The mark is cheap enough that 80 columns still fits the counters beside it.
	mid := renderWidth(in, st, 80)
	if !strings.Contains(mid, brandMark) {
		t.Fatalf("80 columns should keep the mark: %q", mid)
	}
	if !strings.Contains(mid, "113 turns") {
		t.Fatalf("80 columns should keep turns/steps beside the mark: %q", mid)
	}
	if displayWidth(mid) > 80 {
		t.Fatalf("80-column line overflows: %d in %q", displayWidth(mid), mid)
	}

	// The mark is never dropped, however narrow it gets — a badge that
	// disappears when the line is tight is not a badge.
	for _, w := range []int{60, 40, 20} {
		if got := renderWidth(in, st, w); !strings.Contains(got, brandMark) {
			t.Fatalf("width %d lost the mark: %q", w, got)
		}
	}
}

// The cost carries the precision its size deserves, matching the dashboard's
// own formatter rather than a flat width.
//
// It was a flat three decimals, which read "$169.410" on a real session — a
// trailing zero on a line that reprints after every message. One decimal was
// asked for and measured rather than assumed: 92 of the 250 priced sessions on
// the owner's machine round to zero at one decimal place, 33 of the 73 from
// the last week. Two is the floor.
func TestCostPrecisionFollowsMagnitude(t *testing.T) {
	for in, want := range map[float64]string{
		169.41:  "$169.41", // the case that prompted this: no trailing zero
		169.4:   "$169.40",
		1.5:     "$1.50",
		0.012:   "$0.01",
		0.0034:  "$0.0034", // under a cent: four decimals, or it reads as nothing
		0.00001: "$0.0000", // vanishingly small, but still not "$0.00"-by-rounding
	} {
		if got := fmtUSD(in); got != want {
			t.Errorf("fmtUSD(%v) = %q, want %q", in, got, want)
		}
	}
	// The whole point, stated as the property rather than one example: a real
	// cost is never rendered as zero. Every value here rounds to $0.0 at one
	// decimal place, which is the format this guards against.
	for _, v := range []float64{0.08, 0.04, 0.011, 0.002} {
		got := fmtUSD(v)
		if got == "$0.0" || got == "$0.00" || got == "$0.0000" {
			t.Errorf("fmtUSD(%v) = %q — a session that cost money reports nothing", v, got)
		}
	}
}

// Claude Code's own cost is shown only for a Claude model it prices itself,
// and never on OpenRouter, where /model can move the session to a model it
// does not know and its figure is a guess (ADR-124).
func TestClaudeCodesCostOnlyWhereItKnowsThePrice(t *testing.T) {
	line := func(modelID, baseURL string) string {
		t.Setenv("ANTHROPIC_BASE_URL", baseURL)
		var in input
		if err := json.Unmarshal([]byte(`{"model":{"id":"`+modelID+`","display_name":"M"},"cost":{"total_cost_usd":0.0467}}`), &in); err != nil {
			t.Fatal(err)
		}
		return renderWidth(in, nil, 200)
	}
	if got := line("claude-haiku-5-5", ""); !strings.Contains(got, "$0.05") {
		t.Errorf("a Claude session lost its cost: %q", got)
	}
	for _, c := range []struct{ model, base string }{
		{"anthropic/deepseek/deepseek-v4.1-flash[1m]", "https://openrouter.ai/api"},
		{"claude-haiku-5-5", "https://openrouter.ai/api"},
		{"deepseek-flash[1m]", "https://api.deepseek.com/anthropic"},
		{"kimi-k3[1m]", "https://api.moonshot.ai/anthropic"},
	} {
		if got := line(c.model, c.base); strings.Contains(got, "$") {
			t.Errorf("%s on %s shows Claude Code's guess: %q", c.model, c.base, got)
		}
	}
}

// fixture is the owner's real line in JSON form: everything the full line
// shows, so each mode can be checked for what it keeps and what it drops.
const fixture = `{"session_id":"s1","model":{"display_name":"Opus 5.5"},"context_window":{"used_percentage":28},` +
	`"cost":{"total_cost_usd":1597.17},"rate_limits":{"five_hour":{"used_percentage":5,"resets_at":1900000000},` +
	`"seven_day":{"used_percentage":1,"resets_at":1900500000}}}`

// countersServer answers the stats read with non-zero counters and records
// whether it was asked.
func countersServer(t *testing.T) *bool {
	t.Helper()
	asked := new(bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			*asked = true
		}
		_, _ = io.WriteString(w, `{"turns":19720,"tool_calls":22078}`)
	}))
	t.Cleanup(srv.Close)
	pointAtServer(t, srv.URL)
	return asked
}

// writeMode stores a Settings choice the way the daemon does.
func writeMode(t *testing.T, mode string) {
	t.Helper()
	dir, err := config.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.StatuslineMode = mode
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
}

// Full is the line everyone had before the setting existed: cost and the
// counters are on it.
func TestModeFullKeepsEverything(t *testing.T) {
	countersServer(t)
	writeMode(t, config.StatuslineFull)
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Rich: true, Width: 500})
	got := out.String()
	for _, want := range []string{"⛰", "Opus 5.5", "ctx 28%", "$1597.17", "19720 turns", "22078 steps", "5h", "resets", "7d"} {
		if !strings.Contains(got, want) {
			t.Fatalf("full line missing %q: %q", want, got)
		}
	}
}

// Short is model, context and the plan windows — no cost, no counters, and
// no call to the daemon for counters it would not print. The reset time is
// left off while the five-hour window is comfortable.
func TestModeShortDropsCostAndCounters(t *testing.T) {
	asked := countersServer(t)
	writeMode(t, config.StatuslineShort)
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Rich: true, Width: 500})
	got := out.String()
	for _, want := range []string{"⛰", "Opus 5.5", "ctx 28%", "5h", "7d"} {
		if !strings.Contains(got, want) {
			t.Fatalf("short line missing %q: %q", want, got)
		}
	}
	for _, no := range []string{"$", "turns", "steps", "resets", "cache", " in "} {
		if strings.Contains(got, no) {
			t.Fatalf("short line has %q: %q", no, got)
		}
	}
	if *asked {
		t.Fatal("short mode asked the daemon for counters it does not show")
	}
	if w := displayWidth(got); w > 45 {
		t.Fatalf("short line is %d columns: %q", w, got)
	}
}

// At 80% of the five-hour window the reset time is what the user needs next.
func TestModeShortShowsResetWhenHigh(t *testing.T) {
	in := strings.Replace(fixture, `"used_percentage":5,`, `"used_percentage":80,`, 1)
	var out bytes.Buffer
	RunWith(strings.NewReader(in), &out, Options{Mode: config.StatuslineShort, Width: 500})
	if got := out.String(); !strings.Contains(got, "resets ") {
		t.Fatalf("short line at 80%% has no reset time: %q", got)
	}
	in = strings.Replace(fixture, `"used_percentage":5,`, `"used_percentage":79,`, 1)
	out.Reset()
	RunWith(strings.NewReader(in), &out, Options{Mode: config.StatuslineShort, Width: 500})
	if got := out.String(); strings.Contains(got, "resets") {
		t.Fatalf("short line at 79%% has a reset time: %q", got)
	}
}

// Hidden prints nothing — not a space, not a newline: Claude Code draws no
// row for empty output — and never waits on the daemon for counters, yet the
// plan windows still reach it. That relay is the point of keeping the entry.
func TestModeHiddenPrintsNothingAndForwards(t *testing.T) {
	posted := make(chan struct{}, 1)
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			select {
			case posted <- struct{}{}:
			default:
			}
			return
		}
		asked = true
	}))
	defer srv.Close()
	pointAtServer(t, srv.URL)
	writeMode(t, config.StatuslineHidden)
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Rich: true, Width: 500})
	if out.Len() != 0 {
		t.Fatalf("hidden mode printed %q", out.String())
	}
	select {
	case <-posted:
	default:
		t.Fatal("hidden mode did not forward the plan windows")
	}
	if asked {
		t.Fatal("hidden mode asked the daemon for counters it does not show")
	}
}

// A config.json that says Hidden but cannot be parsed is Full: a broken file
// never turns the line off.
func TestBrokenConfigNeverHides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.EnvDataDir, dir)
	if err := os.WriteFile(config.ConfigPath(dir), []byte(`{"statusline_mode":"hidden"`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Width: 500})
	if got := out.String(); !strings.Contains(got, "$1597.17") {
		t.Fatalf("broken config printed %q", got)
	}
}

// An entry put back by hand while Settings says Off still prints a line —
// the full one, not a blank that reads as broken.
func TestModeOffStillPrintsWhenRun(t *testing.T) {
	writeMode(t, config.StatuslineOff)
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Width: 500})
	if got := out.String(); !strings.Contains(got, "$1597.17") {
		t.Fatalf("off mode printed %q", got)
	}
}

// A config.json that cannot be read or parsed is Full: the line never
// depends on the setting being readable.
func TestUnreadableConfigIsFull(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.EnvDataDir, dir)
	if err := os.WriteFile(config.ConfigPath(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Width: 500})
	if got := out.String(); !strings.Contains(got, "$1597.17") {
		t.Fatalf("unreadable config printed %q", got)
	}
}

// Short still feeds the plan windows to the daemon: the cockpit and the Cost
// screen read them from here.
func TestModeShortStillForwardsLimits(t *testing.T) {
	posted := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted <- struct{}{}
		}
	}))
	defer srv.Close()
	pointAtServer(t, srv.URL)
	var out bytes.Buffer
	RunWith(strings.NewReader(fixture), &out, Options{Mode: config.StatuslineShort})
	select {
	case <-posted:
	default:
		t.Fatal("short mode did not forward the plan windows")
	}
}
