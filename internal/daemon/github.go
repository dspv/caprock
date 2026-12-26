package daemon

import (
	"context"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/github"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/userenv"
)

// Test-only overrides for the GitHub integration, read from the environment
// so a throwaway daemon can be pointed at a fake GitHub. Each is honoured
// only for a loopback address, so no setting can send the token to another
// host. A throwaway daemon also sets CAPROCK_SECRET_STORE=file
// (github.EnvSecretStore) so it never touches a keychain.
const (
	envTestGitHubAPI = "CAPROCK_TEST_GITHUB_API"
	envTestGitHubWeb = "CAPROCK_TEST_GITHUB_WEB"
	envTestGH        = "CAPROCK_TEST_GH"
)

// loopbackURL reports whether u is http(s) on a loopback address.
func loopbackURL(u string) bool {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") {
		return false
	}
	h := p.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// newGitHub builds the GitHub integration (ADR-039). It sends nothing until
// the user connects a source.
func (d *Daemon) newGitHub() *github.Service {
	gh := github.GHCLI{Env: func() []string { return userenv.Environ(d.log) }}
	s := &github.Service{Config: &githubConfig{d: d}, Bus: d.bus, Log: d.log}
	if v := os.Getenv(envTestGitHubAPI); v != "" && loopbackURL(v) {
		s.API = strings.TrimRight(v, "/")
		d.log.Warn("github: test API in use", "component", "github", "api", s.API)
		if w := os.Getenv(envTestGitHubWeb); w != "" && loopbackURL(w) {
			s.Web = strings.TrimRight(w, "/")
		}
		if b := os.Getenv(envTestGH); b != "" {
			gh.Bin = b
		}
	}
	s.GH = gh
	if d.opt.DataDir != "" {
		// The runs Caprock re-ran by itself, so a restart never repeats one.
		s.AutoRerunFile = filepath.Join(d.opt.DataDir, "ci-auto-rerun.json")
	}
	s.Store = github.DefaultStore(d.opt.DataDir, github.KeychainService, github.UserHome(context.Background()))
	if d.projs != nil {
		s.Projects = d.projs
		// A pull request seen merged: its branch's copy may be finished.
		projs := d.projs
		s.OnMerged = func(_ github.Repo, branches []string) { projs.CleanupBranchesMerged(branches) }
	}
	if d.store != nil {
		// Every pull request list GitHub sent is remembered (migration
		// 0071), so the Pipeline's Most expensive reaches past the newest
		// 50 and a pull request opened by hand still has a head branch to
		// charge sessions by. Nothing more is asked of GitHub for it.
		st, log := d.store, d.log
		// Written beside the read, not in its way: the board waits on the
		// list, not on this write (an older list written late never undoes a
		// newer one, UpsertGitHubPRs).
		s.OnPulls = func(repo github.Repo, prs []github.BranchPR) {
			rows, at := githubPRHeaders(prs), time.Now().UnixMilli()
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := st.UpsertGitHubPRs(ctx, repo.FullName(), rows, at); err != nil {
					log.Warn("github: keeping the pull request headers failed", "component", "github", "repo", repo.FullName(), "err", err)
				}
			}()
		}
	}
	return s
}

// cachedBranchPR is a branch's pull request from the list the Branches view
// last read, for the copies' cleanup; nothing is sent to GitHub.
func (d *Daemon) cachedBranchPR(remoteURL, branch string) (string, int, string) {
	gh := d.ghLive.Load()
	if gh == nil {
		return "", 0, ""
	}
	repo, ok := github.ParseRemote(remoteURL)
	if !ok {
		return "", 0, ""
	}
	p, ok := gh.CachedBranchPR(repo, branch)
	if !ok {
		return "", 0, ""
	}
	return p.State, p.Number, p.HeadSHA
}

// githubConfig keeps the GitHub choices in config.json.
type githubConfig struct{ d *Daemon }

func (g *githubConfig) Source() string   { return g.d.config().GitHubSource }
func (g *githubConfig) ClientID() string { return strings.TrimSpace(g.d.config().GitHubClientID) }
func (g *githubConfig) Notify() bool     { return g.d.config().GitHubNotifyOn() }
func (g *githubConfig) AutoRerun() bool  { return g.d.config().GitHubAutoRerun }

func (g *githubConfig) SetSource(src string) error {
	return g.save(func(c *config.Config) { c.GitHubSource = src })
}

func (g *githubConfig) SetNotify(on bool) error {
	return g.save(func(c *config.Config) { c.GitHubNotify = &on })
}

func (g *githubConfig) SetAutoRerun(on bool) error {
	return g.save(func(c *config.Config) { c.GitHubAutoRerun = on })
}

func (g *githubConfig) save(change func(*config.Config)) error {
	g.d.cfgMu.Lock()
	change(&g.d.opt.Config)
	cfg := g.d.opt.Config
	g.d.cfgMu.Unlock()
	if g.d.opt.DataDir == "" {
		return nil
	}
	return config.Save(g.d.opt.DataDir, cfg)
}

// startGitHub starts following pull requests; idle until connected.
func (d *Daemon) startGitHub(ctx context.Context) {
	d.gh = d.newGitHub()
	d.gh.Start(ctx)
	d.ghLive.Store(d.gh)
}

// githubPRHeaders is a pull request list as github_prs keeps it.
func githubPRHeaders(prs []github.BranchPR) []store.GitHubPR {
	out := make([]store.GitHubPR, 0, len(prs))
	for _, p := range prs {
		out = append(out, store.GitHubPR{Number: p.Number, URL: p.URL, Title: p.Title, Head: p.Head, State: p.State,
			CreatedAt: p.CreatedAt, MergedAt: p.MergedAt, ClosedAt: p.ClosedAt, UpdatedAt: p.UpdatedAt, CloudAgent: p.CloudAgent})
	}
	return out
}
