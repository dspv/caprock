package carry

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// call is one program a fake Runner was asked to run.
type call struct {
	stdin string
	argv  string
}

// fake records every run and answers from outs by the argv's start.
type fake struct {
	calls []call
	outs  map[string]string
	fails map[string]string
}

func (f *fake) run(_ context.Context, stdin, name string, args ...string) (string, error) {
	argv := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, call{stdin: stdin, argv: argv})
	for k, v := range f.fails {
		if strings.HasPrefix(argv, k) {
			return "", errors.New(v)
		}
	}
	for k, v := range f.outs {
		if strings.HasPrefix(argv, k) {
			return v, nil
		}
	}
	return "", nil
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Fake tokens are split so nothing scans them as real (fake-secrets rule).
var (
	ghTok = "gho_" + "FAKE0123456789abcdefghijklmnopqrstuvwx"
	glTok = "glpat-" + "FAKEfake0123456789abcd"
)

func laptop(t *testing.T, f *fake) Env {
	home := t.TempDir()
	put(t, filepath.Join(home, ".gitconfig"), "[user]\n\tname = Ada Lovelace\n\temail = ada@example.com\n")
	put(t, filepath.Join(home, ".config", "gh", "hosts.yml"), "github.com:\n    git_protocol: https\n    user: octo\n")
	put(t, filepath.Join(home, ".config", "glab-cli", "config.yml"), "hosts:\n    git.example.org:\n        token: x\n        user: ada\n")
	return Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }, Run: f.run}
}

// The offer is read from files and runs nothing; a token is read only for
// the one item asked.
func TestOfferAndRead(t *testing.T) {
	f := &fake{outs: map[string]string{"gh auth token": ghTok + "\n", "glab config get token": glTok + "\n"}}
	e := laptop(t, f)
	o := e.Offer()
	if o.Git == nil || o.Git.Email != "ada@example.com" || o.GitHub == nil || o.GitHub.User != "octo" || len(o.GitLab) != 1 || o.GitLab[0].Host != "git.example.org" {
		t.Fatalf("offer %+v", o)
	}
	if len(f.calls) != 0 {
		t.Fatalf("the offer ran %v", f.calls)
	}
	p, err := e.Read(context.Background(), WhatGitHub, "")
	if err != nil || p.Token != ghTok || p.User != "octo" {
		t.Fatalf("github %+v %v", p, err)
	}
	p, err = e.Read(context.Background(), WhatGitLab, "git.example.org")
	if err != nil || p.Token != glTok || p.Host != "git.example.org" {
		t.Fatalf("gitlab %+v %v", p, err)
	}
	if f.calls[1].argv != "glab config get token --host git.example.org" {
		t.Fatalf("glab argv %q", f.calls[1].argv)
	}
	if _, err := e.Read(context.Background(), WhatGitLab, "other.example"); !errors.Is(err, ErrNothing) {
		t.Fatalf("a host not offered: %v", err)
	}
}

// Nothing to bring is said, and a CLI that prints no token is not sent.
func TestReadNothing(t *testing.T) {
	f := &fake{outs: map[string]string{"gh auth token": "\n"}}
	e := laptop(t, f)
	if _, err := e.Read(context.Background(), WhatGitHub, ""); err == nil {
		t.Fatal("an empty token read as one")
	}
	bare := Env{GOOS: "linux", Home: t.TempDir(), Getenv: func(string) string { return "" }, Run: f.run}
	for _, w := range []string{WhatGit, WhatGitHub, WhatGitLab} {
		if _, err := bare.Read(context.Background(), w, ""); !errors.Is(err, ErrNothing) {
			t.Errorf("%s: %v", w, err)
		}
	}
}

// On the other computer: the token goes on standard input only, never in
// an argument, and Git uses the sign-in.
func TestApply(t *testing.T) {
	f := &fake{}
	e := Env{GOOS: "linux", Home: t.TempDir(), Run: f.run}
	ctx := context.Background()
	if r, err := e.Apply(ctx, Payload{What: WhatGit, Name: "Ada", Email: "ada@example.com"}); err != nil || r.Detail != "Ada <ada@example.com>" {
		t.Fatalf("git %+v %v", r, err)
	}
	if r, err := e.Apply(ctx, Payload{What: WhatGitHub, User: "octo", Token: ghTok}); err != nil || r.Detail != "signed in to github.com as octo" {
		t.Fatalf("github %+v %v", r, err)
	}
	if _, err := e.Apply(ctx, Payload{What: WhatGitLab, Host: "git.example.org", Token: glTok}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"git config --global user.name Ada",
		"git config --global user.email ada@example.com",
		"gh auth login --hostname github.com --git-protocol https --with-token",
		"gh auth setup-git --hostname github.com",
		"glab auth login --hostname git.example.org --stdin",
	}
	if len(f.calls) != len(want) {
		t.Fatalf("calls %+v", f.calls)
	}
	for i, c := range f.calls {
		if c.argv != want[i] {
			t.Errorf("call %d: %q", i, c.argv)
		}
		if strings.Contains(c.argv, "FAKE") {
			t.Errorf("a token in argv: %q", c.argv)
		}
	}
	if f.calls[2].stdin != ghTok+"\n" || f.calls[4].stdin != glTok+"\n" {
		t.Errorf("stdin %q %q", f.calls[2].stdin, f.calls[4].stdin)
	}
	for _, bad := range []Payload{
		{What: WhatGit, Name: "Ada\n[core]", Email: "a@x.io"},
		{What: WhatGit, Name: "Ada", Email: "nobody"},
		{What: WhatGitHub, Token: "has space inside"},
		{What: WhatGitLab, Host: "-oProxyCommand=x", Token: glTok},
		{What: "telegram"},
	} {
		if _, err := e.Apply(ctx, bad); err == nil {
			t.Errorf("took %+v", bad)
		}
	}
}

// A failing CLI's words come back redacted.
func TestApplyErrorIsRedacted(t *testing.T) {
	f := &fake{fails: map[string]string{"gh auth login": "error validating token " + ghTok + "\nmore"}}
	e := Env{GOOS: "linux", Home: t.TempDir(), Run: f.run}
	_, err := e.Apply(context.Background(), Payload{What: WhatGitHub, Token: ghTok})
	if err == nil || strings.Contains(err.Error(), "FAKE0123") || strings.Contains(err.Error(), "more") {
		t.Fatalf("err %v", err)
	}
}

// The SSH key is made once and added to each forge signed in there; a
// refusal is named, not a failure.
func TestSSHKey(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(home, ".config", "gh", "hosts.yml"), "github.com:\n    user: octo\n")
	put(t, filepath.Join(home, ".config", "glab-cli", "config.yml"), "hosts:\n    gitlab.com:\n        token: x\n")
	f := &fake{fails: map[string]string{"glab api": "403 insufficient_scope"}}
	run := func(ctx context.Context, stdin, name string, args ...string) (string, error) {
		if name == "ssh-keygen" {
			key := args[len(args)-1]
			put(t, key, "PRIVATE")
			put(t, key+".pub", "ssh-ed25519 AAAAfake caprock@box")
		}
		return f.run(ctx, stdin, name, args...)
	}
	e := Env{GOOS: "linux", Home: home, Getenv: func(string) string { return "" }, Run: run, Hostname: "box 1;rm"}
	r, err := e.Apply(context.Background(), Payload{What: WhatSSHKey})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Added) != 1 || r.Added[0] != "GitHub" || len(r.Refused) != 1 || !strings.HasPrefix(r.Refused[0], "gitlab.com: ") {
		t.Fatalf("result %+v", r)
	}
	if !strings.Contains(f.calls[0].argv, "-C caprock@box1rm") || !strings.Contains(f.calls[1].argv, "gh ssh-key add "+filepath.Join(home, ".ssh", "id_ed25519.pub")) {
		t.Fatalf("calls %+v", f.calls)
	}
	if !strings.Contains(f.calls[2].argv, "key=ssh-ed25519 AAAAfake caprock@box") {
		t.Fatalf("glab %+v", f.calls[2])
	}
	// Again: the key is there, so nothing is made.
	f.calls = nil
	if _, err := e.Apply(context.Background(), Payload{What: WhatSSHKey}); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c.argv, "ssh-keygen") {
			t.Fatal("made a second key")
		}
	}
}

func TestRemove(t *testing.T) {
	f := &fake{}
	e := Env{GOOS: "linux", Home: t.TempDir(), Run: f.run}
	if err := e.Remove(context.Background(), WhatGitHub, ""); err != nil {
		t.Fatal(err)
	}
	if err := e.Remove(context.Background(), WhatGitLab, "gitlab.com"); err != nil {
		t.Fatal(err)
	}
	if f.calls[0].argv != "gh auth logout --hostname github.com" || f.calls[1].argv != "glab auth logout --hostname gitlab.com" {
		t.Fatalf("%+v", f.calls)
	}
	if err := e.Remove(context.Background(), WhatGit, ""); err == nil {
		t.Fatal("git identity is not signed out")
	}
}

func TestLedger(t *testing.T) {
	l := &Ledger{Path: filepath.Join(t.TempDir(), "carried.json")}
	if got := l.For("m1"); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if err := l.Put("m1", Sent{What: WhatGitHub, Host: "github.com", Detail: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Put("m1", Sent{What: WhatGitHub, Host: "github.com", Detail: "b", Removed: 5}); err != nil {
		t.Fatal(err)
	}
	got := l.For("m1")
	if s, ok := Find(got, WhatGitHub, "github.com"); len(got) != 1 || !ok || s.Detail != "b" || s.Removed != 5 || s.At == 0 {
		t.Fatalf("%+v", got)
	}
	b, _ := os.ReadFile(l.Path)
	if strings.Contains(string(b), "token") {
		t.Fatal("a token field in the ledger")
	}
}
