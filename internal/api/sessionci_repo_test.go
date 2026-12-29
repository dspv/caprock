package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/store"
)

// repoCIRoutes is a GitHub where tag v1.2.0's release run is under way, past
// release runs took 10 and 14 min, and main's CI failed.
func repoCIRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer ghp_good" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("X-OAuth-Scopes", "repo")
	run := func(id, wf int, name, branch, status, concl, start, end string) string {
		return fmt.Sprintf(`{"id":%d,"workflow_id":%d,"name":%q,"event":"push","head_branch":%q,"head_sha":"s%d","status":%q,"conclusion":%q,"run_attempt":1,"created_at":%q,"run_started_at":%q,"updated_at":%q}`,
			id, wf, name, branch, id, status, concl, start, start, end)
	}
	mainRun := run(29, 1, "CI", "main", "completed", "failure", "2026-10-11T09:50:00Z", "2026-10-11T09:59:00Z")
	switch r.URL.Path {
	case "/user":
		_, _ = w.Write([]byte(`{"login":"ada"}`))
	case "/repos/ada/repo":
		_, _ = w.Write([]byte(`{"full_name":"ada/repo","default_branch":"main"}`))
	case "/repos/ada/repo/actions/runs":
		q := r.URL.Query()
		switch {
		case q.Get("event") == "push":
			_, _ = w.Write([]byte(`{"workflow_runs":[` + run(30, 9, "Release", "v1.2.0", "in_progress", "", "2026-10-11T10:00:00Z", "2026-10-11T10:02:00Z") + `,` + mainRun + `]}`))
		case q.Get("branch") == "main":
			_, _ = w.Write([]byte(`{"workflow_runs":[` + mainRun + `]}`))
		default:
			_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
		}
	case "/repos/ada/repo/actions/workflows/9/runs":
		_, _ = w.Write([]byte(`{"workflow_runs":[` + run(20, 9, "Release", "v1.1.0", "completed", "success", "2026-10-10T10:00:00Z", "2026-10-10T10:10:00Z") + `,` +
			run(19, 9, "Release", "v1.0.0", "completed", "success", "2026-10-09T10:00:00Z", "2026-10-09T10:14:00Z") + `]}`))
	case "/repos/ada/repo/actions/runs/30/jobs":
		_, _ = w.Write([]byte(`{"jobs":[{"id":301,"run_id":30,"name":"goreleaser","status":"in_progress","started_at":"2026-10-11T10:00:10Z","labels":["ubuntu-latest"],"steps":[]}]}`))
	case "/repos/ada/repo/actions/runs/29/jobs":
		_, _ = w.Write([]byte(`{"jobs":[{"id":291,"run_id":29,"name":"test","status":"completed","conclusion":"failure","started_at":"2026-10-11T09:50:00Z","completed_at":"2026-10-11T09:59:00Z","labels":["windows-latest"],"runner_id":7,"runner_name":"GitHub Actions 7","steps":[]}]}`))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}
}

// The Release and Main views read the session's repository from its working
// directory: nothing while GitHub is not connected, a reason when there is no
// GitHub repository, else the release run with its estimate and main's CI.
// A job's log is read only in the view that lists it.
func TestSessionCIReleaseAndMain(t *testing.T) {
	s, _, _, _, _, _ := githubServer(t, repoCIRoutes)
	ctx := context.Background()
	for id, dir := range map[string]string{"s1": "/work/repo", "s2": "/work/plain", "s3": "/work/gitlab"} {
		if err := store.UpsertSession(ctx, s.d.Store.DB(), id, store.SessionPatch{Cwd: dir, Agent: "claude", StartedAt: 1000, LastEventAt: 2000}); err != nil {
			t.Fatal(err)
		}
	}
	s.repos.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		switch dir {
		case "/work/repo":
			return gitremote.Repo{Root: dir, URL: "https://github.com/ada/repo"}, true
		case "/work/gitlab":
			return gitremote.Repo{Root: dir, URL: "https://gitlab.com/ada/repo"}, true
		}
		return gitremote.Repo{Root: dir}, false
	}
	read := func(path string) SessionRepoCI {
		t.Helper()
		w := call(t, s, machine, "", "GET", path, "")
		var got SessionRepoCI
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return got
	}
	if got := read("/v1/sessions/s1/ci/release"); got.Connected || got.Repo != "ada/repo" || got.Release != nil {
		t.Fatalf("not connected: %+v", got)
	}
	if w := call(t, s, machine, "", "POST", "/v1/github/connect", `{"source":"token","token":"ghp_good"}`); w.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", w.Code, w.Body.String())
	}
	if got := read("/v1/sessions/s2/ci/release"); got.Reason != "no_repo" || got.Release != nil {
		t.Fatalf("no repo: %+v", got)
	}
	if got := read("/v1/sessions/s3/ci/main"); got.Reason != "not_github" || got.CI != nil {
		t.Fatalf("not github: %+v", got)
	}
	got := read("/v1/sessions/s1/ci/release")
	if got.Release == nil || got.Release.Tag != "v1.2.0" || got.Release.State != "running" || got.Release.Estimate == nil || got.Release.Estimate.MedianMS != 12*60_000 || got.Release.Estimate.Runs != 2 {
		t.Fatalf("release: %+v %+v", got, got.Release)
	}
	got = read("/v1/sessions/s1/ci/main")
	if got.Branch != "main" || got.CI == nil || got.CI.State != "fail" || len(got.CI.Runs) != 1 || got.CI.Runs[0].Jobs[0].ID != 291 {
		t.Fatalf("main: %+v", got)
	}
	if w := call(t, s, machine, "", "GET", "/v1/sessions/s1/ci/jobs/291/log?view=release", ""); w.Code != http.StatusNotFound {
		t.Fatalf("main's job read as release's: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "GET", "/v1/sessions/s1/ci/jobs/291/log", ""); w.Code != http.StatusNotFound {
		t.Fatalf("main's job read as the PR's: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "GET", "/v1/sessions/nobody/ci/release", ""); w.Code != http.StatusNotFound {
		t.Fatalf("no session: %d %s", w.Code, w.Body.String())
	}
}

// The Release section's Re-run beside *master failed*: the failed jobs of
// the default branch's runs on the commit asked, from the machine (and a
// paired computer), never a phone; a sha is needed, a folder that is not a
// GitHub repository is refused with its reason, and a commit the branch
// moved past is refused in words.
func TestSessionCIMainRerun(t *testing.T) {
	var mu sync.Mutex
	var posted []string
	s, _, controller, _, _, _ := githubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/repos/ada/repo/actions/runs/29/rerun-failed-jobs" {
			mu.Lock()
			posted = append(posted, r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			return
		}
		repoCIRoutes(w, r)
	})
	ctx := context.Background()
	for id, dir := range map[string]string{"s1": "/work/repo", "s2": "/work/plain"} {
		if err := store.UpsertSession(ctx, s.d.Store.DB(), id, store.SessionPatch{Cwd: dir, Agent: "claude", StartedAt: 1000, LastEventAt: 2000}); err != nil {
			t.Fatal(err)
		}
	}
	s.repos.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		if dir == "/work/repo" {
			return gitremote.Repo{Root: dir, URL: "https://github.com/ada/repo"}, true
		}
		return gitremote.Repo{Root: dir}, false
	}
	const path = "/v1/sessions/s1/ci/main/rerun"
	if w := call(t, s, machine, "", "POST", path, `{"sha":"s29"}`); w.Code != http.StatusConflict {
		t.Fatalf("not connected: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", "/v1/github/connect", `{"source":"token","token":"ghp_good"}`); w.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, testPhone, controller, "POST", path, `{"sha":"s29"}`); w.Code != http.StatusForbidden {
		t.Fatalf("a phone re-ran master: %d", w.Code)
	}
	if w := call(t, s, machine, "", "POST", path, `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("no sha: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", "/v1/sessions/s2/ci/main/rerun", `{"sha":"s29"}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "no_repo") {
		t.Fatalf("no repo: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", path, `{"sha":"s99"}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "moved on") {
		t.Fatalf("an old commit: %d %s", w.Code, w.Body.String())
	}
	w := call(t, s, machine, "", "POST", path, `{"sha":"s29"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"mode":"failed"`) || !strings.Contains(w.Body.String(), `"jobs":1`) {
		t.Fatalf("rerun: %d %s", w.Code, w.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(posted) != 1 {
		t.Fatalf("GitHub was asked %v", posted)
	}
}

// The Release section's Re-run beside a build that stopped: the failed jobs
// of that tag's run alone, from the machine, never a phone; a tag is needed
// and an older one is refused in words.
func TestSessionCIReleaseRerun(t *testing.T) {
	var mu sync.Mutex
	posted := 0
	s, _, controller, _, _, _ := githubServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/ada/repo/actions/runs/40/rerun-failed-jobs":
			mu.Lock()
			posted++
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case r.URL.Path == "/repos/ada/repo/actions/runs" && q.Get("event") == "push":
			_, _ = w.Write([]byte(`{"workflow_runs":[{"id":40,"name":"release","event":"push","status":"completed","conclusion":"failure","head_branch":"v1.2.0","head_sha":"s40","workflow_id":9,"created_at":"2026-10-06T11:55:00Z","updated_at":"2026-10-06T12:10:00Z","run_started_at":"2026-10-06T11:55:00Z"}]}`))
		case r.URL.Path == "/repos/ada/repo/actions/runs/40/jobs":
			_, _ = w.Write([]byte(`{"jobs":[{"id":401,"run_id":40,"name":"linux","status":"completed","conclusion":"success"},{"id":402,"run_id":40,"name":"mac","status":"completed","conclusion":"failure"}]}`))
		default:
			repoCIRoutes(w, r)
		}
	})
	if err := store.UpsertSession(context.Background(), s.d.Store.DB(), "s1", store.SessionPatch{Cwd: "/work/repo", Agent: "claude", StartedAt: 1000, LastEventAt: 2000}); err != nil {
		t.Fatal(err)
	}
	s.repos.lookup = func(_ context.Context, dir string) (gitremote.Repo, bool) {
		return gitremote.Repo{Root: dir, URL: "https://github.com/ada/repo"}, true
	}
	const path = "/v1/sessions/s1/ci/release/rerun"
	if w := call(t, s, machine, "", "POST", path, `{"tag":"v1.2.0"}`); w.Code != http.StatusConflict {
		t.Fatalf("not connected: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", "/v1/github/connect", `{"source":"token","token":"ghp_good"}`); w.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, testPhone, controller, "POST", path, `{"tag":"v1.2.0"}`); w.Code != http.StatusForbidden {
		t.Fatalf("a phone re-ran a release: %d", w.Code)
	}
	if w := call(t, s, machine, "", "POST", path, `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("no tag: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", path, `{"tag":"v1.1.0"}`); w.Code != http.StatusConflict {
		t.Fatalf("an older tag: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, s, machine, "", "POST", path, `{"tag":"v1.2.0"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"jobs":1`) {
		t.Fatalf("rerun: %d %s", w.Code, w.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if posted != 1 {
		t.Fatalf("GitHub was asked %d times", posted)
	}
}
