package api

import (
	"context"
	"net/http"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/store"
)

// sessionPRsShown is how many of a session's pull requests the deck shows:
// the current one and up to three before it (owner, 2026-10-12: "plus at
// least a couple of previous PRs"). Each is one kept read (github.PullByURL).
const sessionPRsShown = 4

// SessionPRLive is one of a session's pull requests with what GitHub says of
// it now: state, checks and review. Live is absent while GitHub is not
// connected or could not be read; Error then says why, when it was asked.
type SessionPRLive struct {
	store.SessionPR
	Live  *github.PR    `json:"live,omitempty"`
	Error *github.Error `json:"error,omitempty"`
}

// SessionPRs is GET /v1/sessions/{id}/prs.
type SessionPRs struct {
	Connected bool            `json:"connected"`
	PRs       []SessionPRLive `json:"prs"`
	// How fresh it is: when the daemon composed it, whether a newer one is
	// being composed, and a newer one's failure (deckcache.go).
	deckFresh
}

func (a SessionPRs) stamped(f deckFresh) any {
	a.deckFresh = f
	return a
}

// handleSessionPRs is the session deck's PR cell: the session's latest pull
// requests and, with GitHub connected, their CI and review. Reads are kept
// per pull request (github.PullByURL), so polling this costs GitHub nothing
// between them, and the composed answer is kept (deckcache.go), so the cell
// opens on it at once; nothing is sent while GitHub is not connected (rule 4).
func (s *Server) handleSessionPRs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	connected := s.githubConnected()
	s.serveDeckOrQuick(w, r, deckKey("prs", id, connected, 0), func(ctx context.Context) (deckAnswer, error) {
		return s.composeSessionPRs(ctx, id, connected)
	}, func(ctx context.Context) (deckAnswer, error) {
		return s.recordedSessionPRs(ctx, id, connected)
	}, s.fail)
}

// recordedSessionPRs is the session's pull requests as the daemon recorded
// them, each with GitHub's live state only where the GitHub service already
// keeps a read of it: the quick answer while the composed one still waits on
// GitHub (serveDeckOrQuick). Nothing is sent.
func (s *Server) recordedSessionPRs(ctx context.Context, id string, connected bool) (deckAnswer, error) {
	prs, err := store.SessionPRs(ctx, s.d.Store.DB(), id)
	if err != nil {
		return nil, err
	}
	if len(prs) > sessionPRsShown {
		prs = prs[:sessionPRsShown]
	}
	out := make([]SessionPRLive, len(prs))
	for i, p := range prs {
		out[i] = SessionPRLive{SessionPR: p}
		// What GitHub said of it when last read, kept per pull request:
		// the right panel draws its CI line from it at once (2026-11-18).
		if connected {
			if pr, _, ok := s.d.GitHub.CachedPull(p.URL); ok {
				out[i].Live = &pr
			}
		}
	}
	return SessionPRs{Connected: connected, PRs: out}, nil
}

func (s *Server) composeSessionPRs(ctx context.Context, id string, connected bool) (deckAnswer, error) {
	prs, err := s.sessionPRList(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(prs) > sessionPRsShown {
		prs = prs[:sessionPRsShown]
	}
	out := make([]SessionPRLive, len(prs))
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for i, p := range prs {
		out[i] = SessionPRLive{SessionPR: p}
		if !connected {
			continue
		}
		if pr, e := s.d.GitHub.PullByURL(ctx, p.URL); e != nil {
			out[i].Error = e
		} else {
			out[i].Live = &pr
		}
	}
	return SessionPRs{Connected: connected, PRs: out}, nil
}

// sessionPR is one of the session's own pull requests by number, read live,
// or one of its repository's that the PRs & CI tab listed: the force actions
// below act only on a pull request the session recorded or the tab showed,
// never on any number a request names.
func (s *Server) sessionPR(w http.ResponseWriter, r *http.Request, doing string) (github.Repo, github.PR, bool) {
	if !s.requireGitHub(w) {
		return github.Repo{}, github.PR{}, false
	}
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad pull request number"})
		return github.Repo{}, github.PR{}, false
	}
	prs, err := s.sessionPRList(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return github.Repo{}, github.PR{}, false
	}
	if !hasPR(prs, n) {
		if link, ok := s.repoPRURL(r.Context(), r.PathValue("id"), n); ok {
			prs = append(prs, store.SessionPR{URL: link, Number: n})
		}
	}
	for _, p := range prs {
		if p.Number != n {
			continue
		}
		repo, _, ok := github.ParsePullURL(p.URL)
		if !ok {
			continue
		}
		live, e := s.d.GitHub.PullByURL(r.Context(), p.URL)
		if e != nil {
			githubFail(w, e)
			return github.Repo{}, github.PR{}, false
		}
		return repo, live, true
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": doing + ": #" + strconv.Itoa(n) + " is neither this session's pull request nor one the PRs & CI tab listed"})
	return github.Repo{}, github.PR{}, false
}

// sessionPushedBranches is how many of a session's latest pushed branches
// sessionPRList looks up a pull request for.
const sessionPushedBranches = 5

// sessionPRList is the session's pull requests, the latest first: the ones it
// recorded (a `gh pr` command, session_prs) and, with GitHub connected, the
// ones whose head is a branch it pushed (session_branches): a pull request a
// script opened, or one the agent never ran `gh pr` on, which otherwise left
// the CI cell on an older one (the owner saw "#915 merged" while his PR was
// #917). The branches are matched against the repository's one kept list of
// pull requests (github.PullsByBranch, 2 min), so a branch costs no request
// of its own. A push to the default branch is no pull request. On any GitHub
// error the recorded ones alone are the answer. A recorded row wins over a
// found one with the same URL, keeping the later of their times.
//
// The branch a checkout the session works in is on counts too, wherever that
// checkout lives (owner, 2026-12-01: a session started in one repository
// edited a worktree of another, /Users/…/caprock-wt-teams on
// feat/teams-reporter, pushed it with `git -C <dir> push -q` — which records
// no branch — and its CI block said "no PR yet" while #1198 was open for that
// very branch): the session's own directory's checkout, and the checkouts of
// the files it edited lately (sessionCheckouts). Each is matched in its own
// repository's kept list, an open pull request always and a merged one for
// a week (checkoutPRMerged); a pull request in another repository than the
// session's is labelled with that one's name in the right panel.
func (s *Server) sessionPRList(ctx context.Context, id string) ([]store.SessionPR, error) {
	prs, err := store.SessionPRs(ctx, s.d.Store.DB(), id)
	if err != nil || !s.githubConnected() {
		return prs, err
	}
	pushed, err := store.SessionBranches(ctx, s.d.Store.DB(), id)
	if err != nil {
		return nil, err
	}
	sess, err := store.GetSession(ctx, s.d.Store.DB(), id)
	if err != nil {
		return prs, nil //nolint:nilerr // no session to look from: the recorded ones are the answer
	}
	if len(pushed) > sessionPushedBranches {
		pushed = pushed[:sessionPushedBranches]
	}
	// Each repository's branches to look up, its own list read once.
	type want struct {
		branch string
		at     int64
		pushed bool
	}
	type repoWants struct {
		repo  github.Repo
		local string
		wants []want
	}
	var order []string
	byRepo := map[string]*repoWants{}
	add := func(r gitremote.Repo, w want) {
		repo, ok := github.ParseRemote(r.URL)
		if !ok || w.branch == "" || w.branch == r.DefaultBranch || w.branch == "master" || w.branch == "main" {
			return
		}
		k := strings.ToLower(repo.FullName())
		g := byRepo[k]
		if g == nil {
			g = &repoWants{repo: repo, local: r.DefaultBranch}
			byRepo[k] = g
			order = append(order, k)
		}
		g.wants = append(g.wants, w)
	}
	home, homeOK := s.repos.get(ctx, sess.Cwd)
	if homeOK {
		for _, b := range pushed {
			add(home, want{branch: b.Branch, at: b.PushedAt, pushed: true})
		}
		// The branch its own directory is on now: worked on as of its last event.
		add(home, want{branch: home.Branch, at: max(sess.LastEventAt, sess.WorkedAt)})
	}
	for _, c := range s.sessionCheckouts(ctx, id, home.Root, homeOK) {
		if r, ok := s.repos.get(ctx, c.dir); ok {
			add(r, want{branch: r.Branch, at: c.at})
		}
	}
	now := time.Now().UnixMilli()
	for _, k := range order {
		g := byRepo[k]
		byBranch, e := s.d.GitHub.PullsByBranch(ctx, g.repo)
		if e != nil {
			continue // GitHub failing for it: the recorded ones are the answer
		}
		for _, w := range g.wants {
			if w.branch == g.local {
				continue
			}
			p, ok := byBranch[w.branch]
			if !ok || p.URL == "" || p.Number <= 0 {
				continue
			}
			// A checkout's branch names an open pull request, or one merged
			// lately; an old or closed one on a reused name is not this work.
			if !w.pushed && p.State != "open" && (p.State != "merged" || p.MergedAt <= 0 || now-p.MergedAt > checkoutPRMerged.Milliseconds()) {
				continue
			}
			found := false
			for i := range prs {
				if strings.EqualFold(prs[i].URL, p.URL) {
					prs[i].LastAt = max(prs[i].LastAt, w.at)
					found = true
					break
				}
			}
			if !found {
				prs = append(prs, store.SessionPR{SessionID: id, URL: p.URL, Number: p.Number, Title: p.Title, LastAt: w.at})
			}
		}
	}
	sort.SliceStable(prs, func(i, j int) bool { return prs[i].LastAt > prs[j].LastAt })
	return prs, nil
}

// checkoutPRMerged is how long after its merge a checkout's branch still
// names its pull request: the right panel shows it merged, then lets it go.
const checkoutPRMerged = 7 * 24 * time.Hour

// sessionCheckoutFiles is how many of a session's latest edited files
// sessionCheckouts reads, and sessionCheckoutsMax how many checkouts other
// than its own directory's it returns: each is a few `git` reads a minute
// (repoCache) and one kept pull-request list per repository.
const (
	sessionCheckoutFiles = 50
	sessionCheckoutsMax  = 3
)

// checkout is a git checkout a session worked in and when it last did.
type checkout struct {
	dir string
	at  int64
}

// sessionCheckouts is the git checkouts, other than the one holding the
// session's own directory (home), that hold the files it edited lately, the
// latest first: a worktree it edits by absolute path, anywhere on the machine.
// Read from the files it recorded (session_files) and the `.git` above each
// (store.CheckoutTop), no git process.
func (s *Server) sessionCheckouts(ctx context.Context, id, home string, homeOK bool) []checkout {
	files, err := store.SessionFileTimes(ctx, s.d.Store.DB(), id, sessionCheckoutFiles)
	if err != nil {
		return nil
	}
	var out []checkout
	seen := map[string]bool{}
	if homeOK {
		seen[dirKey(home)] = true
	}
	tops := map[string]string{} // a file's folder → its checkout, read once
	for _, f := range files {
		dir := filepath.Dir(filepath.FromSlash(f.Path))
		top, ok := tops[dir]
		if !ok {
			top, _ = store.CheckoutTop(dir)
			tops[dir] = top
		}
		if top == "" {
			continue
		}
		k := dirKey(top)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, checkout{dir: top, at: f.LastTs})
		if len(out) == sessionCheckoutsMax {
			break
		}
	}
	return out
}

// dirKey is a directory as compared: its real path where it exists, then
// pathKey, without case where the file system ignores it. The session's own
// checkout comes from git (`--show-toplevel` prints the long, resolved path:
// C:/Users/runneradmin/…, /private/var/…) and an edited file's checkout from
// the path the agent wrote (C:\Users\RUNNER~1\…, /var/…): resolving both
// (filepath.EvalSymlinks expands a Windows 8.3 short name and follows a
// symbolic link) keeps one checkout from counting as two.
func dirKey(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return pathKey(dir, runtime.GOOS == "windows" || runtime.GOOS == "darwin")
}

// pathKey is a path spelled for comparison the same on every OS, so a path
// recorded on Windows compares on any: either separator as `/`, cleaned, no
// trailing separator, the drive letter lower-case, and everything lower-case
// when fold.
func pathKey(p string, fold bool) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	if p == "" {
		return ""
	}
	p = path.Clean(p)
	if len(p) >= 2 && p[1] == ':' && ('A' <= p[0] && p[0] <= 'Z') {
		p = string(p[0]+('a'-'A')) + p[1:]
	}
	if fold {
		p = strings.ToLower(p)
	}
	return p
}

// handleSessionPRRerun runs the checks of one of the session's pull requests
// again (the deck's Re-run checks, confirmed in its row): the failed jobs,
// else every finished run. A write to the user's own repository with their
// own token, on a click (rule 4); a refusal names the permission it needs.
func (s *Server) handleSessionPRRerun(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	repo, pr, ok := s.sessionPR(w, r, "Re-running the checks")
	if !ok {
		return
	}
	out, e := s.d.GitHub.RerunChecks(ctx, repo, pr.HeadSHA)
	if e != nil {
		githubFail(w, e)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": out.Mode, "runs": out.Runs, "jobs": out.Jobs})
}

// handleSessionPRUpdateBranch merges the base into one of the session's open
// pull requests on GitHub (the deck's Update branch, offered while it is
// behind and has no conflict). The head the deck last read guards against a
// push made since.
func (s *Server) handleSessionPRUpdateBranch(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	repo, pr, ok := s.sessionPR(w, r, "Updating the branch")
	if !ok {
		return
	}
	doing := "Updating the branch of pull request #" + strconv.Itoa(pr.Number)
	if pr.State != "open" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": doing + ": it is " + pr.State + ".", "kind": github.KindState})
		return
	}
	if pr.Mergeable != nil && !*pr.Mergeable {
		writeJSON(w, http.StatusConflict, map[string]any{"error": doing + ": it conflicts with " + pr.Base + "; the conflicts need resolving first.", "kind": github.KindState})
		return
	}
	if e := s.d.GitHub.UpdateBranch(ctx, repo, pr.Number, pr.HeadSHA); e != nil {
		githubFail(w, e)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
