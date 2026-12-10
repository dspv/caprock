package agentcat

import "testing"

// Codex's install: OpenAI's standalone build through caprock on Linux, and
// on a Mac without npm; npm's everywhere else.
func TestCodexInstallWithoutNPM(t *testing.T) {
	for _, c := range []struct {
		env  Env
		want string
	}{
		{Env{GOOS: "linux", NPM: true, Caprock: "/home/me/.local/bin/caprock"}, "'/home/me/.local/bin/caprock' setup install codex"},
		{Env{GOOS: "linux"}, "caprock setup install codex"},
		{Env{GOOS: "darwin", Caprock: "/Applications/Caprock.app/Contents/MacOS/caprock"}, "'/Applications/Caprock.app/Contents/MacOS/caprock' setup install codex"},
		{Env{GOOS: "darwin", NPM: true}, "npm install -g @openai/codex"},
		{Env{GOOS: "windows", Caprock: `C:\c\caprock.exe`}, "npm install -g @openai/codex"},
	} {
		if got := CodexInstall(c.env); got != c.want {
			t.Errorf("%+v: %q", c.env, got)
		}
	}
	e := codexEntry(Env{GOOS: "linux"}, false)
	if e.Setup == nil || e.Setup.Command != "caprock setup install codex" {
		t.Fatalf("%+v", e.Setup)
	}
}
