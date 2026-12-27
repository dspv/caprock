// Package update checks whether a newer Caprock release exists and works out
// the command that would install it.
//
// The check is off until the user turns it on. Engineering rule 4 ("no
// outbound calls") is not bent quietly: it is opt-in, asked for once, visible
// in the UI with the time of the last check, and revocable. The request
// carries no body, no identifiers, no version and no usage data.
//
// It asks caprock.dev, which reads GitHub's latest release, and falls back to
// GitHub when caprock.dev does not answer (ADR-130). caprock.dev counts how
// many copies check each day: one hash of the address under a random salt made
// for that day, hash and salt gone after two days, the address itself never
// stored. GitHub, when asked, learns an IP asked for a release tag, which is
// what any `brew update` already tells it.
//
// Caprock deliberately does NOT install the update itself. Upgrading means
// replacing the running binary, so the daemon would be killing the process
// executing the command — a race whose failure mode is a user left with no
// working Caprock. Running a package manager on the user's behalf from a web
// page is also exactly the surface a local tool should not open. Instead we
// name the exact command for how this copy was installed, and the user runs it.
//
// The desktop app is the one exception, and it is the app, not this package:
// its own signed updater replaces the app bundle, which carries the daemon
// with it (ADR-042), on a click or — when the user chose Update automatically
// — once no agent is busy (GET /v1/update/busy). The daemon still never
// overwrites its own binary.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	posix "path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/config"
)

// LatestURL is the release endpoint: caprock.dev, answering with GitHub's
// latest release in GitHub's own two fields (ADR-130). Overridable in tests.
var LatestURL = "https://caprock.dev/api/release/latest"

// GitHubURL is asked when LatestURL gives no usable answer, so an outage of
// caprock.dev never stops release checks. Overridable in tests.
var GitHubURL = "https://api.github.com/repos/dspv/caprock/releases/latest"

// ReleasesPage is where a user without a package manager goes.
const ReleasesPage = "https://github.com/dspv/caprock/releases/latest"

// Status is what the UI renders.
type Status struct {
	// Enabled reports whether the user turned checking on.
	Enabled bool `json:"enabled"`
	// Current is the running version.
	Current string `json:"current"`
	// Latest is the newest published version, "" if never checked.
	Latest string `json:"latest,omitempty"`
	// UpdateAvailable is true only when Latest is genuinely newer than Current.
	UpdateAvailable bool `json:"update_available"`
	// Command is how to install it, given how this copy was installed.
	Command string `json:"command,omitempty"`
	// AppCommand is how to upgrade the desktop app, when Homebrew's cask
	// installed it on this machine (F12). Set beside Command, not instead of
	// it: the cask and the caprock formula are upgraded separately.
	AppCommand string `json:"app_command,omitempty"`
	// URL is the release page, always safe to offer.
	URL string `json:"url,omitempty"`
	// CheckedAt is the last successful check (unix ms), 0 if never.
	CheckedAt int64 `json:"checked_at,omitempty"`
	// Error is the last failure, if any. A failed check is never fatal.
	Error string `json:"error,omitempty"`
	// Notes is the published release's own description of what changed, as
	// written on GitHub. It arrives in the same response as the tag — asking
	// for the version and then asking again for the notes would be a second
	// request for something we already had.
	Notes string `json:"notes,omitempty"`
	// NotesFor is the version Notes describes. Without it a stale note could
	// be shown beside a different version after a failed check.
	NotesFor string `json:"notes_for,omitempty"`
}

// Checker holds the cached result. It never checks on its own: the caller
// decides when, so "opt-in" is enforced at the call site as well as here.
type Checker struct {
	// Now is injectable for tests.
	Now func() time.Time
	// HTTPClient is injectable for tests.
	HTTPClient *http.Client
	// MinInterval throttles the background checks (default Interval, 15
	// minutes). Releases ship several times a day, and the request is a
	// conditional one (ETag): an unchanged answer is a 304 with no body,
	// which GitHub, when asked, does not count against the rate limit.
	MinInterval time.Duration
	// SoonAfter is the floor for a check asked for because the app's window
	// came to the front (default SoonInterval, 10 minutes): CheckSoon runs
	// only when the last check is at least this old. Both kinds share one
	// last-checked time, so unforced checks never run more than once per
	// SoonAfter between them.
	SoonAfter time.Duration
	// RetryAfter is how long a failed check waits before the next one that
	// was not asked for (default FailRetry): a laptop offline for a day
	// tries every quarter hour, not on every tick.
	RetryAfter time.Duration
	// CaskRoots are where Homebrew keeps installed casks; the app was
	// installed by the cask when one of them holds caprock-app.
	CaskRoots []string
	// IsDir is os.Stat's view of a directory; injectable for tests.
	IsDir func(string) bool

	mu     sync.Mutex
	latest string
	notes  string
	// etag is the cached release's, and etagURL the address that gave it:
	// caprock.dev's and GitHub's differ, so it is sent back only there.
	etag      string
	etagURL   string
	checkedAt time.Time
	failedAt  time.Time
	lastErr   string
	// running is set while an unforced check is out, so a focus check and a
	// tick landing together send one request, not two.
	running bool
}

// Interval is how often a background release check is due: every 15
// minutes, so a release published while someone works shows within minutes
// rather than within the hour (owner, 2026-10-16: 0.124.0 was out for twelve
// minutes and nothing said so). The daemon asks on a shorter tick (its
// updateTick) so a check due during sleep runs within minutes of waking.
const Interval = 15 * time.Minute

// SoonInterval is the floor for a check the page asks for when its window is
// focused or shown (CheckSoon): never more than one unforced check per ten
// minutes, however often the window is switched to.
const SoonInterval = 10 * time.Minute

// FailRetry spaces the checks after a failed one.
const FailRetry = 15 * time.Minute

// since is wall-clock time from t to now. Both lose their monotonic reading
// first: on macOS the monotonic clock stops while the machine sleeps, so a
// laptop closed overnight would otherwise count the night as zero and skip
// the check due when it wakes.
func since(now, t time.Time) time.Duration { return now.Round(0).Sub(t.Round(0)) }

// AppCask is the Homebrew cask that installs the desktop app.
const AppCask = "caprock-app"

// appCaskCommand upgrades the desktop app. `brew update` first, for the
// reason commandForPath gives: the cask lives in a tap, refreshed only by
// auto-update at most once a day.
const appCaskCommand = "brew update && brew upgrade --cask " + AppCask

// New returns a Checker with sane defaults.
func New() *Checker {
	return &Checker{
		Now:         time.Now,
		HTTPClient:  &http.Client{Timeout: 5 * time.Second},
		MinInterval: Interval,
		SoonAfter:   SoonInterval,
		RetryAfter:  FailRetry,
		CaskRoots:   []string{"/opt/homebrew/Caskroom", "/usr/local/Caskroom"},
		IsDir: func(p string) bool {
			st, err := os.Stat(p)
			return err == nil && st.IsDir()
		},
	}
}

// appCommand is the cask's upgrade command when the cask is installed here,
// else "". A stat or two, no network.
func (c *Checker) appCommand() string {
	if c.IsDir == nil {
		return ""
	}
	for _, root := range c.CaskRoots {
		// Caskrooms are macOS paths; joined as POSIX on any OS a test runs.
		if c.IsDir(posix.Join(root, AppCask)) {
			return appCaskCommand
		}
	}
	return ""
}

// Status returns the cached view. It performs no I/O, so the settings endpoint
// stays instant and a disabled checker can never touch the network.
func (c *Checker) Status(enabled bool, current string) Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := Status{Enabled: enabled, Current: current, URL: ReleasesPage}
	if !enabled {
		return st
	}
	st.Latest = c.latest
	st.Error = c.lastErr
	if !c.checkedAt.IsZero() {
		st.CheckedAt = c.checkedAt.UnixMilli()
	}
	if c.latest != "" && Newer(current, c.latest) {
		st.UpdateAvailable = true
		st.Command = InstallCommand()
		st.AppCommand = c.appCommand()
	}
	// Offered whether or not an update is pending: someone who just upgraded
	// wants to read what they got, and that is the moment the question is
	// actually asked.
	st.Notes, st.NotesFor = c.notes, c.latest
	return st
}

// Check asks for the latest release tag, respecting MinInterval unless
// forced. A failure is recorded and returned but never escalated: not knowing
// about an update must not degrade a working dashboard.
func (c *Checker) Check(ctx context.Context, force bool) error {
	return c.check(ctx, force, c.MinInterval)
}

// CheckSoon is the check asked for when the app's window comes to the front:
// unforced, but due once the last check is SoonAfter old rather than
// MinInterval, so a release published since shows when the user looks. A
// failed check still waits RetryAfter.
func (c *Checker) CheckSoon(ctx context.Context) error {
	floor := c.SoonAfter
	if floor <= 0 || floor > c.MinInterval {
		floor = c.MinInterval
	}
	return c.check(ctx, false, floor)
}

func (c *Checker) check(ctx context.Context, force bool, floor time.Duration) error {
	c.mu.Lock()
	now := c.Now()
	if !force && !c.checkedAt.IsZero() && since(now, c.checkedAt) < floor {
		c.mu.Unlock()
		return nil
	}
	if !force && !c.failedAt.IsZero() && since(now, c.failedAt) < c.RetryAfter {
		c.mu.Unlock()
		return nil
	}
	if !force {
		if c.running {
			c.mu.Unlock()
			return nil
		}
		c.running = true
	}
	etag, etagURL := c.etag, c.etagURL
	if c.latest == "" {
		// Nothing cached to fall back on, so a 304 would leave no answer.
		etag = ""
	}
	c.mu.Unlock()

	rel, from, err := c.fetch(ctx, etag, etagURL)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !force {
		c.running = false
	}
	if err != nil {
		c.lastErr, c.failedAt = err.Error(), c.Now()
		return err
	}
	if !rel.unchanged {
		c.latest, c.notes, c.etag, c.etagURL = rel.tag, rel.notes, rel.etag, from
	}
	c.lastErr, c.checkedAt, c.failedAt = "", c.Now(), time.Time{}
	return nil
}

// fetch asks caprock.dev and, when it gives no usable answer, GitHub. It
// returns the address that answered. The ETag goes only to the address it came
// from, so a 304 always means the cached release.
func (c *Checker) fetch(ctx context.Context, etag, etagURL string) (release, string, error) {
	ask := func(url string) (release, error) {
		if url != etagURL {
			return fetchLatestRelease(ctx, c.HTTPClient, url, "")
		}
		return fetchLatestRelease(ctx, c.HTTPClient, url, etag)
	}
	rel, err := ask(LatestURL)
	if err == nil {
		return rel, LatestURL, nil
	}
	if ctx.Err() != nil {
		return release{}, "", err
	}
	rel, ghErr := ask(GitHubURL)
	if ghErr != nil {
		return release{}, "", fmt.Errorf("caprock.dev: %w; GitHub: %w", err, ghErr)
	}
	return rel, GitHubURL, nil
}

// LatestFromGitHub reads the latest release's tag from GitHub alone and keeps
// nothing. It is for a click that already reads GitHub and works with release
// checks off (a development build's New server), which must therefore not
// reach caprock.dev or be counted there.
func (c *Checker) LatestFromGitHub(ctx context.Context) (string, error) {
	rel, err := fetchLatestRelease(ctx, c.HTTPClient, GitHubURL, "")
	return rel.tag, err
}

// release is one answer: the tag and notes, or unchanged (a 304
// to a conditional request) when what is cached is still current.
type release struct {
	tag, notes, etag string
	unchanged        bool
}

// fetchLatestRelease returns the newest published tag and the notes that came
// with it. Both live in one response, so reading the notes costs nothing.
func fetchLatestRelease(ctx context.Context, hc *http.Client, url, etag string) (release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return release{}, err
	}
	// No auth, no cookies, no body — nothing that identifies this machine
	// beyond the IP any HTTP request necessarily carries.
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "caprock")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return release{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified && etag != "" {
		return release{unchanged: true}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return release{}, fmt.Errorf("release check: HTTP %d", resp.StatusCode)
	}
	var body struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&body); err != nil {
		return release{}, fmt.Errorf("release check: %w", err)
	}
	if body.TagName == "" {
		return release{}, errors.New("release check: no tag in response")
	}
	return release{tag: body.TagName, notes: trimNotes(body.Body), etag: resp.Header.Get("ETag")}, nil
}

// notesLimit keeps a release description to something a dialog can hold. Ours
// run long — the changelog entries are prose — and a modal is not where anyone
// reads three screens of it; the release page is one click away for that.
const notesLimit = 4000

// trimNotes normalises a release body for display: CRLF out, trailing space
// gone, and cut to a length a dialog can show without becoming the page.
func trimNotes(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSpace(s)
	if len(s) <= notesLimit {
		return s
	}
	// Cut at a line boundary rather than mid-word, so the last thing shown is
	// a whole thought.
	cut := strings.LastIndex(s[:notesLimit], "\n")
	if cut < notesLimit/2 {
		cut = notesLimit
	}
	return strings.TrimSpace(s[:cut])
}

// Newer reports whether latest is a strictly newer release than current.
// A non-release build ("dev", or a `git describe` string with a commit suffix)
// is never told it is out of date: the person running it built it themselves.
func Newer(current, latest string) bool {
	if current == "" || current == "dev" || strings.Contains(current, "-g") || strings.HasSuffix(current, "-dirty") {
		return false
	}
	cur, ok1 := parseSemver(current)
	lat, ok2 := parseSemver(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range cur {
		if lat[i] != cur[i] {
			return lat[i] > cur[i]
		}
	}
	return false
}

func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.SplitN(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".", 4)
	if len(parts) < 3 {
		return out, false
	}
	for i := 0; i < 3; i++ {
		// Drop any pre-release/build suffix on the patch component.
		p := parts[i]
		if j := strings.IndexAny(p, "-+"); j >= 0 {
			p = p[:j]
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// InstallCommand returns the upgrade command for how this copy was installed,
// inferred from the executable's path. When we cannot tell, we say nothing
// rather than suggest a command that might do the wrong thing — an empty
// result means the UI offers the release page instead.
func InstallCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if cmd := config.PkgInstallOf(exe).UpdateCommand(); cmd != "" {
		return cmd
	}
	return commandForPath(exe)
}

// commandForPath is the pure core of InstallCommand, split out for tests.
func commandForPath(exe string) string {
	// Normalise separators ourselves: filepath.ToSlash is a no-op on Unix, so a
	// Windows path reaching a Unix build (or a test) would keep its backslashes.
	p := strings.ReplaceAll(exe, `\`, "/")
	lower := strings.ToLower(p)

	switch {
	// Homebrew: /opt/homebrew/... (Apple silicon), /usr/local/Cellar/... (Intel),
	// or a linuxbrew prefix.
	case strings.Contains(p, "/Cellar/") || strings.Contains(p, "/homebrew/") || strings.Contains(p, "/linuxbrew/"):
		// `brew update` first, and it is not decoration.
		//
		// A tap is not served by the Homebrew API — it is read from a local
		// git clone that `brew upgrade` only refreshes through auto-update,
		// which runs at most once every 24 hours. A user who ran any brew
		// command earlier the same day gets "0.31.0 already installed" for a
		// release that has been published for hours, and the command we told
		// them to run appears to be broken. Reported by a user on the day
		// v0.31.1 shipped.
		return "brew update && brew upgrade caprock"
	// Scoop keeps apps under <scoop root>/apps/<name>/<version>.
	case strings.Contains(lower, "/scoop/apps/"):
		return "scoop update caprock"
	// go install lands in GOBIN or GOPATH/bin.
	case strings.HasSuffix(p, "/go/bin/caprock") || strings.HasSuffix(lower, "/go/bin/caprock.exe"):
		return "go install github.com/dspv/caprock/cmd/caprock@latest"
	}
	// A downloaded binary, a container, or a source build: no package manager
	// owns it, so there is no honest command to name.
	return ""
}
