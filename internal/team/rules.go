package team

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/teamapi"
)

// Team rules (ADR-120, issue #1195): text the team's admin writes on the
// server, which comes down to every enrolled computer while Receive is on
// and is given to agents at session start, in the repositories each rule
// names. They are kept apart from 2nd Brain — never synced to the user's
// other computers, never backed up to the cloud — and removed on leave.

// RulesFile holds the rules last taken from the server, 0600.
const RulesFile = "team-rules.json"

// GivenFile records which rules each session was given, so "why did the
// agent do that" has an answer on this computer. The newest GivenKeep.
const GivenFile = "team-rules-given.json"

// GivenKeep is how many sessions GivenFile remembers.
const GivenKeep = 500

// RulesMaxRunes caps the rules block at session start: whole rules are added
// until the next would not fit, and the rest are named as left out. Sized
// beside 2nd Brain's own caps (1,200 + 1,500 + 700 runes), which reports of
// large SessionStart replies being dropped keep small.
const RulesMaxRunes = 2000

// Rules is what RulesFile holds.
type Rules struct {
	Version   string         `json:"version"`
	FetchedAt int64          `json:"fetched_at"` // unix ms
	Rules     []teamapi.Rule `json:"rules"`
}

// LoadRules reads RulesFile; none is an empty set.
func LoadRules(dataDir string) (Rules, error) {
	var r Rules
	b, err := os.ReadFile(filepath.Join(dataDir, RulesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

func saveRules(dataDir string, r Rules) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(filepath.Join(dataDir, RulesFile), append(b, '\n'), 0o600)
}

// clean applies the laptop's own limits to what the server sent.
func clean(in []teamapi.Rule) []teamapi.Rule {
	var out []teamapi.Rule
	for _, r := range in {
		if len(out) >= teamapi.MaxRules {
			break
		}
		r.Title = clip(strings.TrimSpace(r.Title), teamapi.MaxRuleTitle)
		r.Text = clip(strings.TrimSpace(r.Text), teamapi.MaxRuleText)
		if r.ID == "" || r.Text == "" {
			continue
		}
		if len(r.Repos) > teamapi.MaxRuleRepoCount {
			r.Repos = r.Repos[:teamapi.MaxRuleRepoCount]
		}
		out = append(out, r)
	}
	return out
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// FetchRules asks the server for its rules unless they did not change. It
// reports whether the server has the feature at all (a 404 means it does not).
func (c *Client) FetchRules(ctx context.Context, have string) (r teamapi.RulesResponse, supported, changed bool, err error) {
	supported, changed, err = c.fetch(ctx, teamapi.PathRules, have, &r)
	return r, supported, changed, err
}

// fetch is a GET that may answer 304 to the version this laptop has, or 404
// when the server does not offer it.
func (c *Client) fetch(ctx context.Context, path, have string, out any) (supported, changed bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return false, false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Secret)
	if have != "" {
		req.Header.Set("If-None-Match", `"`+have+`"`)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false, false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		return true, false, nil
	case http.StatusNotFound:
		return false, false, nil
	case http.StatusOK:
		err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 4<<20)).Decode(out)
		return true, err == nil, err
	}
	return true, false, &ServerError{Status: resp.StatusCode}
}

// syncRules takes the server's rules into RulesFile while Receive is on.
func syncRules(ctx context.Context, dataDir string, c *Client) error {
	have, err := LoadRules(dataDir)
	if err != nil {
		have = Rules{}
	}
	r, supported, changed, err := c.FetchRules(ctx, have.Version)
	if err != nil {
		return err
	}
	if !supported || !changed {
		return nil
	}
	return saveRules(dataDir, Rules{Version: r.Version, FetchedAt: time.Now().UnixMilli(), Rules: clean(r.Rules)})
}

// RulesFor returns the rules that apply in repo (a web URL; "" outside a
// repository): rules naming it first, then the team-wide ones, each group
// newest first.
func RulesFor(all []teamapi.Rule, repo string) []teamapi.Rule {
	var named, wide []teamapi.Rule
	for _, r := range all {
		if len(r.Repos) == 0 {
			wide = append(wide, r)
			continue
		}
		for _, u := range r.Repos {
			if repo != "" && sameRepo(u, repo) {
				named = append(named, r)
				break
			}
		}
	}
	newest := func(s []teamapi.Rule) {
		sort.SliceStable(s, func(i, j int) bool { return s[i].UpdatedAt > s[j].UpdatedAt })
	}
	newest(named)
	newest(wide)
	return append(named, wide...)
}

func sameRepo(a, b string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
		s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
		return s
	}
	return norm(a) == norm(b)
}

// RulesText is the block an agent is given, and the rules it holds. Whole
// rules are added until the next would pass max runes.
func RulesText(teamName string, rules []teamapi.Rule, max int) (string, []teamapi.Rule) {
	if len(rules) == 0 {
		return "", nil
	}
	head := "Team rules from " + teamName + " (Caprock Teams; your team's admin maintains them). Follow them in this repository:"
	var b strings.Builder
	b.WriteString(head)
	n := utf8.RuneCountInString(head)
	var given []teamapi.Rule
	for _, r := range rules {
		line := "\n- "
		if r.Title != "" {
			line += r.Title + ": "
		}
		line += strings.ReplaceAll(r.Text, "\n", "\n  ")
		ln := utf8.RuneCountInString(line)
		if n+ln > max {
			continue
		}
		b.WriteString(line)
		n += ln
		given = append(given, r)
	}
	if len(given) == 0 {
		return "", nil
	}
	if left := len(rules) - len(given); left > 0 {
		b.WriteString("\n(" + strconv.Itoa(left) + " more team rules did not fit; the caprock MCP tool team_rules lists them all.)")
	}
	return b.String(), given
}

// Given is one session's record in GivenFile.
type Given struct {
	SessionID string   `json:"session_id"`
	At        int64    `json:"at"` // unix ms
	Repo      string   `json:"repo,omitempty"`
	Rules     []string `json:"rules"` // "id@revision"
	// Titles name them, one for each: a rule edited or deleted since can
	// still be told. Absent in records made before 0.251.0.
	Titles []string `json:"titles,omitempty"`
	Left   int      `json:"left,omitempty"` // rules that did not fit
}

// GivenRule is one rule a session was given, as it stands now.
type GivenRule struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"` // absent when the rule is gone or has changed since
	State string `json:"state"`          // "same", "changed" or "gone"
}

// GivenView is GivenTo with each rule's words, for the session's screen.
type GivenView struct {
	Team  string      `json:"team"`
	At    int64       `json:"at"`
	Left  int         `json:"left"`
	Rules []GivenRule `json:"rules"`
}

// ViewGiven says which team rules a session was given; no rules is an empty
// list. It reads this computer's files alone.
func ViewGiven(dataDir, sessionID string) (GivenView, error) {
	v := GivenView{Rules: []GivenRule{}}
	st, err := Load(dataDir)
	if err != nil {
		return v, err
	}
	v.Team = st.Team
	g, ok := GivenTo(dataDir, sessionID)
	if !ok {
		return v, nil
	}
	v.At, v.Left = g.At, g.Left
	rs, err := LoadRules(dataDir)
	if err != nil {
		return v, err
	}
	now := map[string]teamapi.Rule{}
	for _, r := range rs.Rules {
		now[r.ID] = r
	}
	for i, ref := range g.Rules {
		id, rev, _ := strings.Cut(ref, "@")
		o := GivenRule{State: "gone"}
		if i < len(g.Titles) {
			o.Title = g.Titles[i]
		}
		if r, ok := now[id]; ok {
			if o.Title == "" {
				o.Title = ruleName(r)
			}
			o.State = "changed"
			if strconv.Itoa(r.Revision) == rev {
				o.State, o.Text = "same", r.Text
			}
		}
		if o.Title == "" {
			o.Title = "A rule since deleted"
		}
		v.Rules = append(v.Rules, o)
	}
	return v, nil
}

// ruleName is a rule's title, or how it begins.
func ruleName(r teamapi.Rule) string {
	if r.Title != "" {
		return r.Title
	}
	line, _, _ := strings.Cut(r.Text, "\n")
	return clip(line, 80)
}

var givenMu sync.Mutex

// recordGiven appends to GivenFile, keeping the newest GivenKeep.
func recordGiven(dataDir string, g Given) error {
	givenMu.Lock()
	defer givenMu.Unlock()
	var all []Given
	if b, err := os.ReadFile(filepath.Join(dataDir, GivenFile)); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	all = append(all, g)
	if len(all) > GivenKeep {
		all = all[len(all)-GivenKeep:]
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(filepath.Join(dataDir, GivenFile), b, 0o600)
}

// GivenTo returns what a session was given; ok false when nothing.
func GivenTo(dataDir, sessionID string) (Given, bool) {
	givenMu.Lock()
	defer givenMu.Unlock()
	var all []Given
	if b, err := os.ReadFile(filepath.Join(dataDir, GivenFile)); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].SessionID == sessionID {
			return all[i], true
		}
	}
	return Given{}, false
}

// dropRules removes the rules when Receive goes off: an agent must not keep
// following a team's rules the user chose not to take.
func dropRules(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, RulesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ForSession is the rules block for a new session in cwd's repository, the
// part an agent is given at start. It records what was given. Not enrolled,
// Receive off, the repository excluded, or no rules: "".
func ForSession(ctx context.Context, dataDir, sessionID, cwd, root string, g Git) string {
	st, err := Load(dataDir)
	if err != nil || !st.Receive {
		return ""
	}
	rs, err := LoadRules(dataDir)
	if err != nil || len(rs.Rules) == 0 {
		return ""
	}
	repo := ""
	if root != "" && g != nil {
		repo = remoteOf(ctx, g, root)
	}
	if st.excluded(repo, cwd) {
		return ""
	}
	apply := RulesFor(rs.Rules, repo)
	text, given := RulesText(st.Team, apply, RulesMaxRunes)
	if text == "" {
		return ""
	}
	ids, titles := make([]string, 0, len(given)), make([]string, 0, len(given))
	for _, r := range given {
		ids = append(ids, r.ID+"@"+strconv.Itoa(r.Revision))
		titles = append(titles, ruleName(r))
	}
	if sessionID != "" {
		_ = recordGiven(dataDir, Given{SessionID: sessionID, At: time.Now().UnixMilli(), Repo: repo, Rules: ids, Titles: titles, Left: len(apply) - len(given)})
	}
	return text
}

// remotes caches each repository root's web URL: session start has a tight
// budget and git is several processes.
var remotes sync.Map // root -> string

func remoteOf(ctx context.Context, g Git, root string) string {
	if v, ok := remotes.Load(root); ok {
		return v.(string)
	}
	u := g.Remote(ctx, root)
	remotes.Store(root, u)
	return u
}
