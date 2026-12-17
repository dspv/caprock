package readiness

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func noEnv(string) string { return "" }

// ~/.gitconfig's [user], with the XDG file under it: the later file wins
// per key, as Git reads them.
func TestGitIdentity(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".config", "git", "config"), "[user]\n\tname = Old Name\n\temail = old@example.com\n")
	write(t, filepath.Join(home, ".gitconfig"), "[core]\n\teditor = vi\n[user]\n\tname = \"Ada Lovelace\"\n# email below\n[alias]\n\temail = nope\n")
	n, e := GitIdentity(home, noEnv)
	if n != "Ada Lovelace" || e != "old@example.com" {
		t.Fatalf("got %q %q", n, e)
	}
	if n, e := GitIdentity(t.TempDir(), noEnv); n != "" || e != "" {
		t.Fatalf("none: %q %q", n, e)
	}
}

// gh's hosts.yml: the user under github.com, its token never kept.
func TestGHUser(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hosts.yml")
	write(t, p, "github.com:\n    users:\n        octo:\n            oauth_token: gho_FAKE\n    git_protocol: https\n    user: octo\n")
	if u := GHUser(p); u != "octo" {
		t.Fatalf("user %q", u)
	}
}

// glab's config.yml: hosts with a token or a user count, one without
// either does not; GITLAB_TOKEN adds its host.
func TestGLabHosts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yml")
	write(t, p, `git_protocol: ssh
hosts:
    gitlab.com:
        token: glpat-FAKE
        api_host: gitlab.com
        user: ada
    git.example.org:
        api_protocol: https
        user: ada2
    empty.example.org:
        token: ""
check_update: false
`)
	got := GLabHosts([]string{filepath.Join(t.TempDir(), "none.yml"), p}, noEnv)
	want := []ForgeHost{{Host: "gitlab.com", User: "ada"}, {Host: "git.example.org", User: "ada2"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	env := func(k string) string {
		return map[string]string{"GITLAB_TOKEN": "x", "GITLAB_HOST": "https://gl.corp.example/"}[k]
	}
	if got := GLabHosts(nil, env); len(got) != 1 || got[0].Host != "gl.corp.example" {
		t.Fatalf("env %+v", got)
	}
	// A Mac with an empty config in Library beside the one `glab auth login`
	// wrote: the sign-in in the second is seen (the owner's M5, 2026-12-17).
	lib := filepath.Join(t.TempDir(), "config.yml")
	write(t, lib, "hosts:\n    gitlab.com:\n        token: \"\"\n")
	xdg := filepath.Join(t.TempDir(), "config.yml")
	write(t, xdg, "hosts:\n    gitlab.example.net:\n        user: dimas\n")
	if got := GLabHosts([]string{lib, xdg}, noEnv); len(got) != 1 || got[0].Host != "gitlab.example.net" {
		t.Fatalf("two configs: %+v", got)
	}
}

func TestGLabConfigs(t *testing.T) {
	env := func(k string) string { return map[string]string{"GLAB_CONFIG_DIR": "/c"}[k] }
	if got := GLabConfigs("linux", "/h", env); len(got) != 1 || got[0] != filepath.Join("/c", "config.yml") {
		t.Fatalf("%v", got)
	}
	got := GLabConfigs("darwin", "/h", noEnv)
	if len(got) != 2 || got[0] != filepath.Join("/h", "Library", "Application Support", "glab-cli", "config.yml") {
		t.Fatalf("%v", got)
	}
}
