package github

import (
	"context"
	"strings"
	"testing"
)

// A failed external check (owner, 2026-12-12: Cloudflare Pages failed a pull
// request as a commit status, and the CI panel said "1 failed" with nothing
// more): its reason and its log's link come with it, from the answers already
// read — the status's description and target_url, a non-Actions check run's
// output title and details_url. An Actions job carries neither.
func TestExternalCheckReasonAndLog(t *testing.T) {
	x := newFixture(t)
	x.connect(t)
	repo := Repo{Owner: "ada", Name: "caprock"}
	x.f.runs["sha1"] = []map[string]any{
		checkRun("go (ubuntu-latest)", "success", 7, 70),
		{"name": "Vercel", "status": "completed", "conclusion": "failure",
			"html_url":    "https://github.com/ada/caprock/runs/99",
			"details_url": "https://vercel.example/ada/caprock/build/1",
			"output":      map[string]any{"title": "", "summary": "\n  Build failed: exit 1\nmore"}},
	}
	x.f.statuses["sha1"] = []map[string]any{
		{"context": "Cloudflare Pages", "state": "failure", "description": "Build failed\n  see the log",
			"target_url": "https://dash.cloudflare.example/pages/caprock/abc"},
	}
	got, _, e := x.s.readChecks(context.Background(), repo, "sha1")
	if e != nil {
		t.Fatal(e)
	}
	if got.State != "fail" || got.Failed != 2 || len(got.Items) != 3 {
		t.Fatalf("checks: %+v", got)
	}
	actions, vercel, cf := got.Items[0], got.Items[1], got.Items[2]
	if actions.JobID != 70 || actions.Description != "" || actions.LogURL != "" {
		t.Fatalf("an Actions job carries no external reason or log: %+v", actions)
	}
	if vercel.JobID != 0 || vercel.Description != "Build failed: exit 1" || vercel.LogURL != "https://vercel.example/ada/caprock/build/1" {
		t.Fatalf("external check run: %+v", vercel)
	}
	if cf.State != "fail" || cf.Description != "Build failed see the log" || cf.LogURL != "https://dash.cloudflare.example/pages/caprock/abc" {
		t.Fatalf("external status: %+v", cf)
	}
}

func TestClipDescription(t *testing.T) {
	long := strings.Repeat("é", descriptionMax+20)
	got := []rune(clipDescription(long))
	if len(got) != descriptionMax || got[len(got)-1] != '…' {
		t.Fatalf("clipped to %d runes, ends %q", len(got), got[len(got)-1])
	}
	if clipDescription("  a\tb \n c ") != "a b c" {
		t.Fatal("whitespace not folded")
	}
}
