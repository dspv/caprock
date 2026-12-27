package subs

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/hooks"
)

func TestLoginCommandQuotesTheDirectory(t *testing.T) {
	dir := "/Users/me/Library/Application Support/caprock/profiles/ab12"
	got := LoginCommand(AgentClaude, dir, "darwin")
	want := "CLAUDE_CONFIG_DIR='/Users/me/Library/Application Support/caprock/profiles/ab12' claude auth login"
	if got != want {
		t.Fatalf("claude:\n got %s\nwant %s", got, want)
	}
	if got := LoginCommand(AgentCodex, "/a/it's", "linux"); got != `CODEX_HOME='/a/it'\''s' codex login` {
		t.Fatalf("codex quoting: %s", got)
	}
	if got := LoginCommand(AgentCodex, `C:\Users\me\AppData\Roaming\caprock\profiles\ab12`, "windows"); got != `$env:CODEX_HOME='C:\Users\me\AppData\Roaming\caprock\profiles\ab12'; codex login` {
		t.Fatalf("windows: %s", got)
	}
	if got := LoginCommand(AgentClaude, "", "darwin"); got != "claude auth login" {
		t.Fatalf("default: %s", got)
	}
}

// Codex's sign-in by code, falling back to the browser's in each shell.
func TestCodexDeviceLogin(t *testing.T) {
	if got := CodexDeviceLogin("linux"); got != "codex login --device-auth || codex login" {
		t.Fatal(got)
	}
	if got := CodexDeviceLogin("windows"); got != "codex login --device-auth; if (-not $?) { codex login }" {
		t.Fatal(got)
	}
}

func TestValidIDKeepsRequestsInsideProfiles(t *testing.T) {
	for _, bad := range []string{"", "..", "../x", "a/b", "A1", "default", strings.Repeat("a", 33), `a\b`} {
		if ValidID(bad) {
			t.Errorf("ValidID(%q) = true", bad)
		}
	}
	id, err := NewID()
	if err != nil || !ValidID(id) {
		t.Fatalf("NewID() = %q, %v", id, err)
	}
	if err := Remove(t.TempDir(), "../etc"); err == nil {
		t.Fatal("Remove accepted a path")
	}
}

func TestCleanLabel(t *testing.T) {
	if got, err := CleanLabel("  Work   Max "); err != nil || got != "Work Max" {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := CleanLabel("   "); err == nil {
		t.Fatal("empty label accepted")
	}
	if _, err := CleanLabel(strings.Repeat("é", MaxLabel+1)); err == nil {
		t.Fatal("long label accepted")
	}
}

func TestPrepareClaudeWritesHooksStatuslineAndConsent(t *testing.T) {
	data := t.TempDir()
	def := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(def, []byte(`{"skipDangerousModePermissionPrompt": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := Dir(data, "ab12")
	if err := Prepare(AgentClaude, dir, "/x/caprock-hook", "/x/caprock statusline", def); err != nil {
		t.Fatal(err)
	}
	sp := filepath.Join(dir, "settings.json")
	st, err := hooks.Inspect(sp, "/x/caprock-hook")
	if err != nil || len(st.Missing) != 0 {
		t.Fatalf("hooks: %+v %v", st, err)
	}
	if ours, _, err := hooks.StatuslineInstalled(sp, "/x/caprock statusline"); err != nil || !ours {
		t.Fatalf("statusline ours=%v err=%v", ours, err)
	}
	if ok, _ := hooks.BypassAccepted(sp); !ok {
		t.Fatal("bypass consent not carried over")
	}
	// Again: nothing breaks, nothing doubles.
	if err := Prepare(AgentClaude, dir, "/x/caprock-hook", "/x/caprock statusline", def); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", fi.Mode().Perm())
	}
}

// The user's personal settings follow them onto an added sign-in: with voice
// off there, holding Space in a session on it typed a space and never
// recorded (owner, 2026-12-01). A choice the directory already makes is kept,
// and what is the account's, security's or Caprock's stays out.
func TestPrepareCarriesPersonalSettings(t *testing.T) {
	data := t.TempDir()
	def := filepath.Join(t.TempDir(), "settings.json")
	own := `{
		"language": "greek", "voiceEnabled": true, "voice": {"enabled": true, "mode": "hold"},
		"tui": "fullscreen", "theme": "light", "agentPushNotifEnabled": false,
		"includeCoAuthoredBy": false, "gitAttribution": false,
		"model": "claude-opus-5-5", "alwaysThinkingEnabled": true, "autoCompactWindow": 500000,
		"permissions": {"allow": ["Bash"]}, "env": {"X": "1"}, "apiKeyHelper": "/x/key",
		"enabledPlugins": {"p@m": true}, "extraKnownMarketplaces": {"m": {}},
		"useAutoModeDuringPlan": false,
		"statusLine": {"type": "command", "command": "/user/line"}
	}`
	if err := os.WriteFile(def, []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(p string) map[string]any {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	dir := Dir(data, "ab12")
	if err := Prepare(AgentClaude, dir, "/x/caprock-hook", "", def); err != nil {
		t.Fatal(err)
	}
	got := read(filepath.Join(dir, "settings.json"))
	if got["voiceEnabled"] != true {
		t.Fatalf("voiceEnabled = %v, want true", got["voiceEnabled"])
	}
	if v, _ := got["voice"].(map[string]any); v["enabled"] != true || v["mode"] != "hold" {
		t.Fatalf("voice = %v, want the user's {enabled: true, mode: hold}", got["voice"])
	}
	want := map[string]any{
		"language": "greek", "tui": "fullscreen", "theme": "light", "agentPushNotifEnabled": false,
		"includeCoAuthoredBy": false, "gitAttribution": false,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want the user's %v", k, got[k], v)
		}
	}
	for _, k := range []string{"model", "alwaysThinkingEnabled", "autoCompactWindow", "permissions", "env", "apiKeyHelper",
		"enabledPlugins", "extraKnownMarketplaces", "useAutoModeDuringPlan", "statusLine"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s was copied; only %v are carried", k, CarriedKeys)
		}
	}
	if _, ok := got["hooks"]; !ok {
		t.Fatal("the hooks went missing")
	}

	// A directory where voice was turned off keeps that.
	off := Dir(data, "cd34")
	if err := os.MkdirAll(off, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(off, "settings.json"), []byte(`{"voiceEnabled": false, "theme": "dark-ansi"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Prepare(AgentClaude, off, "/x/caprock-hook", "", def); err != nil {
		t.Fatal(err)
	}
	got = read(filepath.Join(off, "settings.json"))
	if got["voiceEnabled"] != false {
		t.Fatalf("voiceEnabled = %v, the directory's own false was overridden", got["voiceEnabled"])
	}
	if got["theme"] != "dark-ansi" {
		t.Fatalf("theme = %v, the directory's own theme was overridden", got["theme"])
	}
	if _, ok := got["voice"]; !ok {
		t.Fatal("voice, unset in the directory, was not carried")
	}

	// An unreadable own settings file never stops the directory being prepared.
	bad := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(bad, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Prepare(AgentClaude, Dir(data, "ef56"), "/x/caprock-hook", "", bad); err != nil {
		t.Fatalf("an unparsable ~/.claude/settings.json failed Prepare: %v", err)
	}
}

func TestPrepareCodexMakesOnlyTheDirectory(t *testing.T) {
	dir := Dir(t.TempDir(), "cd34")
	if err := Prepare(AgentCodex, dir, "/x/hook", "/x/sl", ""); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) != 0 {
		t.Fatalf("codex dir has %d entries, %v", len(ents), err)
	}
	if err := Prepare(AgentCodex, "relative", "", "", ""); err == nil {
		t.Fatal("relative dir accepted")
	}
}

func TestStatusReadsFilesOnly(t *testing.T) {
	dir := t.TempDir()
	p := ProfilePaths(AgentClaude, dir)
	if got := Status(p); got.SignedIn {
		t.Fatal("empty dir signed in")
	}
	if err := os.WriteFile(p.GlobalConfig, []byte(`{"projects":{},"oauthAccount":{"emailAddress":"me@example.com"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Status(p); !got.SignedIn || got.Account != "me@example.com" {
		t.Fatalf("claude: %+v", got)
	}

	cx := t.TempDir()
	if got := Status(ProfilePaths(AgentCodex, cx)); got.SignedIn {
		t.Fatal("codex empty dir signed in")
	}
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"dev@example.com"}`))
	auth := `{"tokens":{"id_token":"h.` + claims + `.s"}}`
	if err := os.WriteFile(filepath.Join(cx, "auth.json"), []byte(auth), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Status(ProfilePaths(AgentCodex, cx)); !got.SignedIn || got.Account != "dev@example.com" || got.SuggestedPlan != "" {
		t.Fatalf("codex: %+v", got)
	}
}

// A Codex sign-in's ChatGPT plan claim is offered as the picker's preset, in
// a temporary directory: the real ~/.codex is never read by a test.
func TestStatusCodexSuggestsPlan(t *testing.T) {
	cx := t.TempDir()
	write := func(payload string) {
		t.Helper()
		claims := base64.RawURLEncoding.EncodeToString([]byte(payload))
		if err := os.WriteFile(filepath.Join(cx, "auth.json"), []byte(`{"tokens":{"id_token":"h.`+claims+`.s"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"email":"dev@example.com","https://api.openai.com/auth":{"chatgpt_plan_type":"plus"}}`)
	if got := Status(ProfilePaths(AgentCodex, cx)); got.Account != "dev@example.com" || got.SuggestedPlan != "ChatGPT Plus" {
		t.Fatalf("plus: %+v", got)
	}
	write(`{"email":"dev@example.com","https://api.openai.com/auth":"not an object"}`)
	if got := Status(ProfilePaths(AgentCodex, cx)); got.Account != "dev@example.com" || got.SuggestedPlan != "" {
		t.Fatalf("odd claim must keep the e-mail and suggest nothing: %+v", got)
	}
}

func TestSuggestCodexPlan(t *testing.T) {
	cases := map[string]string{
		"plus": "ChatGPT Plus", "Plus": "ChatGPT Plus",
		"business": "ChatGPT Business", "team": "ChatGPT Business",
		"enterprise": "ChatGPT Enterprise",
		"pro":        "", // three tiers: the claim does not say which
		"free":       "", "go": "", "edu": "", "": "", "unknown": "",
	}
	for in, want := range cases {
		if got := SuggestCodexPlan(in); got != want {
			t.Errorf("SuggestCodexPlan(%q) = %q, want %q", in, got, want)
		}
	}
}

// What .claude.json says about the plan becomes the picker's name for it, or
// nothing: an unknown organisation, seat or a missing field suggests nothing
// rather than a guess.
func TestSuggestPlan(t *testing.T) {
	cases := []struct {
		org, seat, name string
		want            string
	}{
		{"claude_team", "team_tier_1", "", "Team Premium"},
		{"claude_team", "team_standard", "", "Team Standard"},
		{"claude_team", " team_tier_1 ", "Team", "Team Premium"},
		{"claude_team", "team_tier_2", "", ""}, // a seat Claude Code's table does not name
		{"claude_team", "", "", ""},
		{"claude_team", "premium", "", ""},
		{"claude_max", "", "Ultra", "Ultra"},
		{"claude_max", "", "Max", "Max"},
		{"claude_max", "", "  ", ""},
		{"claude_max", "", "", ""},
		{"claude_max", "", "Ultra\x1b[31m", ""}, // not printable: never shown
		{"claude_max", "", "an absurdly long plan display name that is not a name", ""},
		{"claude_pro", "", "Pro", ""},
		{"claude_enterprise", "team_tier_1", "", ""},
		{"", "team_tier_1", "Ultra", ""},
		{"", "", "", ""},
	}
	for _, c := range cases {
		if got := SuggestPlan(c.org, c.seat, c.name); got != c.want {
			t.Errorf("SuggestPlan(%q, %q, %q) = %q, want %q", c.org, c.seat, c.name, got, c.want)
		}
	}
}

func TestStatusSuggestsThePlanClaudeCodeNames(t *testing.T) {
	for _, c := range []struct {
		body, want string
	}{
		{`{"oauthAccount":{"emailAddress":"a@example.com","organizationType":"claude_team","seatTier":"team_tier_1"}}`, "Team Premium"},
		{`{"oauthAccount":{"emailAddress":"a@example.com","organizationType":"claude_max","planDisplayName":"Ultra"}}`, "Ultra"},
		{`{"oauthAccount":{"emailAddress":"a@example.com","organizationType":"claude_team"}}`, ""},
		{`{"oauthAccount":{"emailAddress":"a@example.com"}}`, ""},
	} {
		p := ProfilePaths(AgentClaude, t.TempDir())
		if err := os.WriteFile(p.GlobalConfig, []byte(c.body), 0o600); err != nil {
			t.Fatal(err)
		}
		got := Status(p)
		if !got.SignedIn || got.Account != "a@example.com" || got.SuggestedPlan != c.want {
			t.Errorf("%s: %+v, want suggested %q", c.body, got, c.want)
		}
	}
}

func TestOfNamesTheSubscriptionFromAPath(t *testing.T) {
	data := filepath.Join(t.TempDir(), "caprock")
	tr := filepath.Join(Dir(data, "ab12"), "projects", "-x", "s.jsonl")
	if got := Of(data, tr); got != "ab12" {
		t.Fatalf("Of = %q", got)
	}
	if got := Of(data, filepath.Join(t.TempDir(), ".claude", "projects", "s.jsonl")); got != "" {
		t.Fatalf("outside = %q", got)
	}
	if got := OfDir(data, Dir(data, "ab12")+string(os.PathSeparator)); got != "ab12" {
		t.Fatalf("OfDir = %q", got)
	}
	if got := OfDir(data, filepath.Join(Dir(data, "ab12"), "x")); got != "" {
		t.Fatalf("OfDir nested = %q", got)
	}
}

func TestDefaultPathsHonourTheEnvironment(t *testing.T) {
	none := func(string) string { return "" }
	if p := DefaultPaths(AgentClaude, "/h", none); p.Dir != filepath.Join("/h", ".claude") || p.GlobalConfig != filepath.Join("/h", ".claude.json") {
		t.Fatalf("%+v", p)
	}
	set := func(k string) string {
		if k == "CODEX_HOME" {
			return "/elsewhere"
		}
		return ""
	}
	if p := DefaultPaths(AgentCodex, "/h", set); p.Dir != "/elsewhere" {
		t.Fatalf("%+v", p)
	}
}

func TestLogoutCommandIsPointedLikeLogin(t *testing.T) {
	dir := "/Users/me/Library/Application Support/caprock/profiles/ab12"
	if got := LogoutCommand(AgentClaude, dir, "darwin"); got != "CLAUDE_CONFIG_DIR='"+dir+"' claude auth logout" {
		t.Fatalf("claude: %s", got)
	}
	if got := LogoutCommand(AgentCodex, `C:\p\ab12`, "windows"); got != `$env:CODEX_HOME='C:\p\ab12'; codex logout` {
		t.Fatalf("codex windows: %s", got)
	}
}

// The expected names were computed the way the Claude Code 2.1.302 bundle
// does it (node: createHash("sha256").update(dir.normalize("NFC"))), not
// with this code. A decomposed accent hashes as its composed form.
func TestKeychainServiceMatchesClaudeCode(t *testing.T) {
	for dir, want := range map[string]string{
		"": "Claude Code-credentials",
		"/Users/me/Library/Application Support/caprock/profiles/ab12": "Claude Code-credentials-cffcd5e3",
		"/Users/cafe\u0301/p": "Claude Code-credentials-a18661dd",
		"/Users/caf\u00e9/p":  "Claude Code-credentials-a18661dd",
	} {
		if got := KeychainService(dir); got != want {
			t.Errorf("KeychainService(%q) = %s, want %s", dir, got, want)
		}
	}
}

func TestCredentialEnvSetNamesOnlyWhatIsSet(t *testing.T) {
	env := []string{"ANTHROPIC_API_KEY=sk", "CLAUDE_CODE_OAUTH_TOKEN= ", "PATH=/bin", "CODEX_API_KEY=x", "ANTHROPIC_PROFILE=work"}
	if got := strings.Join(CredentialEnvSet(AgentClaude, env), ","); got != "ANTHROPIC_API_KEY,ANTHROPIC_PROFILE" {
		t.Errorf("claude: %s", got)
	}
	if got := strings.Join(CredentialEnvSet(AgentCodex, env), ","); got != "CODEX_API_KEY" {
		t.Errorf("codex: %s", got)
	}
	if got := CredentialEnvSet(AgentCodex, []string{"OPENAI_API_KEY=sk"}); len(got) != 0 {
		t.Errorf("OPENAI_API_KEY is not a Codex sign-in: %v", got)
	}
}

// A sign-in prepared while the hooks ran `caprock hook` moves to the small
// program once this install has one: no event is left behind or fires twice.
func TestPrepareMovesTheHooksToTheShim(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "Application Support", "caprock")
	self, shim := filepath.Join(bin, "bin", "caprock"), filepath.Join(bin, "caprock-hook")
	for _, p := range []string{self, shim} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(filepath.Base(p)), 0o700); err != nil { //nolint:gosec // stands in for a program
			t.Fatal(err)
		}
	}
	dir := filepath.Join(home, "profile")
	for _, cmd := range []string{self + " hook", shim, shim} {
		if err := Prepare(AgentClaude, dir, cmd, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n, all := strings.Count(string(b), "caprock-hook"), strings.Count(string(b), `"command":`); n != len(hooks.Events) || all != n {
		t.Fatalf("%d of %d hooks run the shim, want all %d:\n%s", n, all, len(hooks.Events), b)
	}
}
