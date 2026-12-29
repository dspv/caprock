package team

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/teamapi"
)

// Team memories (contract 1.6, issue #1193). Approved ones come down while
// Receive is on and are kept in a file of their own: never merged into the
// user's 2nd Brain, never synced to their other computers, never backed up,
// removed on leave. One goes up only as a proposal the user sent, by a click
// on a form that showed its whole text.

// MemoriesFile holds the team memories last taken from the server, 0600.
const MemoriesFile = "team-memories.json"

// ProposalsFile holds what this user proposed and what became of it, 0600.
const ProposalsFile = "team-proposals.json"

// proposalsKeep is how many proposals ProposalsFile remembers.
const proposalsKeep = 500

// Memories is what MemoriesFile holds.
type Memories struct {
	Version   string           `json:"version"`
	FetchedAt int64            `json:"fetched_at"` // unix ms
	Memories  []teamapi.Memory `json:"memories"`
}

func readJSONFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSONFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(path, append(b, '\n'), 0o600)
}

// LoadMemories reads MemoriesFile; none is an empty set.
func LoadMemories(dataDir string) (Memories, error) {
	var m Memories
	return m, readJSONFile(filepath.Join(dataDir, MemoriesFile), &m)
}

// cleanMemories applies the laptop's own limits to what the server sent.
func cleanMemories(in []teamapi.Memory) []teamapi.Memory {
	var out []teamapi.Memory
	for _, m := range in {
		if len(out) >= teamapi.MaxMemories {
			break
		}
		m.Title = clip(strings.TrimSpace(m.Title), teamapi.MaxMemoryTitle)
		m.Text = clip(strings.TrimSpace(m.Text), teamapi.MaxMemoryText)
		if m.ID == "" || m.Title == "" {
			continue
		}
		if !slices.Contains(teamapi.MemoryKinds, m.Kind) {
			m.Kind = teamapi.MemoryFinding
		}
		if len(m.Repos) > teamapi.MaxMemoryRepoCount {
			m.Repos = m.Repos[:teamapi.MaxMemoryRepoCount]
		}
		m.Conflicts = cleanConflicts(m.Conflicts)
		out = append(out, m)
	}
	return out
}

func cleanConflicts(in []teamapi.Conflict) []teamapi.Conflict {
	var out []teamapi.Conflict
	for _, c := range in {
		c.Reason = clip(strings.Join(strings.Fields(c.Reason), " "), teamapi.MaxConflictReason)
		if c.Memory != "" && c.Reason != "" && len(out) < teamapi.MaxConflicts {
			out = append(out, c)
		}
	}
	return out
}

// syncMemories takes the server's memories into MemoriesFile.
func syncMemories(ctx context.Context, dataDir string, c *Client) error {
	have, err := LoadMemories(dataDir)
	if err != nil {
		have = Memories{}
	}
	var r teamapi.MemoriesResponse
	supported, changed, err := c.fetch(ctx, teamapi.PathMemories, have.Version, &r)
	if err != nil || !supported || !changed {
		return err
	}
	return writeJSONFile(filepath.Join(dataDir, MemoriesFile),
		Memories{Version: r.Version, FetchedAt: time.Now().UnixMilli(), Memories: cleanMemories(r.Memories)})
}

func dropMemories(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, MemoriesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// CurrentMemories are the ones nothing replaced, newest first.
func CurrentMemories(all []teamapi.Memory) []teamapi.Memory {
	out := []teamapi.Memory{}
	for _, m := range all {
		if m.SupersededBy == "" {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// AppliesIn reports whether m is about repo (a web URL) or every repository.
func AppliesIn(m teamapi.Memory, repo string) bool {
	return len(m.Repos) == 0 || repo != "" && slices.ContainsFunc(m.Repos, func(u string) bool { return sameRepo(u, repo) })
}

// SearchMemories ranks the memories holding any word of query: more of its
// words first, one in the title above one in the text, then newest. An empty
// query lists the newest current ones. A word matches where a word begins,
// so "deploy" finds "deployment".
func SearchMemories(all []teamapi.Memory, query string, limit int) []teamapi.Memory {
	words := fold(query)
	if len(words) == 0 {
		cur := CurrentMemories(all)
		return cur[:min(limit, len(cur))]
	}
	type hit struct {
		m     teamapi.Memory
		words int
		score int
	}
	var hits []hit
	for _, m := range all {
		title, text := fold(m.Title), fold(m.Text+" "+strings.Join(m.Repos, " "))
		h := hit{m: m}
		for _, w := range words {
			begins := func(s string) bool { return strings.HasPrefix(s, w) }
			switch {
			case slices.ContainsFunc(title, begins):
				h.words++
				h.score += 2
			case slices.ContainsFunc(text, begins):
				h.words++
				h.score++
			}
		}
		if h.words > 0 {
			hits = append(hits, h)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		switch {
		case a.words != b.words:
			return a.words > b.words
		case a.score != b.score:
			return a.score > b.score
		}
		return a.m.UpdatedAt > b.m.UpdatedAt
	})
	out := []teamapi.Memory{}
	for _, h := range hits[:min(limit, len(hits))] {
		out = append(out, h.m)
	}
	return out
}

// fold splits s into lower-case words of two letters or more.
func fold(s string) []string {
	ws := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return slices.DeleteFunc(ws, func(w string) bool { return utf8.RuneCountInString(w) < 2 })
}

// --- proposals ---

// Proposed is one proposal this user sent, as ProposalsFile keeps it.
type Proposed struct {
	teamapi.Proposal
	Memory    int64  `json:"memory"` // the 2nd Brain memory it was made from
	SentAt    int64  `json:"sent_at"`
	State     string `json:"state"`
	Reason    string `json:"reason,omitempty"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
}

// proposalsMu holds a read and the write after it together: the round and a
// click may both be at the file.
var proposalsMu sync.Mutex

func loadProposals(dataDir string) ([]Proposed, error) {
	out := []Proposed{}
	return out, readJSONFile(filepath.Join(dataDir, ProposalsFile), &out)
}

func hasPending(dataDir string) bool {
	proposalsMu.Lock()
	defer proposalsMu.Unlock()
	ps, _ := loadProposals(dataDir)
	return slices.ContainsFunc(ps, func(p Proposed) bool { return p.State == teamapi.ProposalPending })
}

// syncProposals learns what became of the pending ones. One the server no
// longer lists stays as it was last known.
func syncProposals(ctx context.Context, dataDir string, c *Client) error {
	var r teamapi.ProposalsResponse
	if supported, _, err := c.fetch(ctx, teamapi.PathProposals, "", &r); err != nil || !supported {
		return err
	}
	of := map[string]teamapi.ProposalState{}
	for _, s := range r.Proposals {
		of[s.ID] = s
	}
	proposalsMu.Lock()
	defer proposalsMu.Unlock()
	ps, err := loadProposals(dataDir)
	if err != nil {
		return err
	}
	changed := false
	for i, p := range ps {
		if s, ok := of[p.ID]; ok && (s.State != p.State || s.Reason != p.Reason) {
			ps[i].State, ps[i].Reason, ps[i].UpdatedAt = s.State, clip(s.Reason, 300), s.UpdatedAt
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return writeJSONFile(filepath.Join(dataDir, ProposalsFile), ps)
}

// Draft is what the form shows before anything is sent.
type Draft struct {
	Team   string `json:"team"`
	Server string `json:"server"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Repo   string `json:"repo,omitempty"` // its repository's web address, "" when it has none
	// Current are the team's memories it might replace.
	Current []teamapi.Memory `json:"current"`
}

// ErrPropose is a reason a memory cannot be proposed, in words for the user.
type ErrPropose struct{ Why string }

func (e ErrPropose) Error() string { return e.Why }

// draft makes the form for memory id, or says why there is none.
func (c *Controller) draft(ctx context.Context, st State, id int64) (Draft, error) {
	q := c.Store.DB()
	n, err := store.GetBrainNode(ctx, q, id)
	if err != nil {
		return Draft{}, err
	}
	switch {
	case store.IsBrainEntity(n.Kind):
		return Draft{}, ErrPropose{"Only a memory can be proposed, not a topic, person or project."}
	case n.Kind == "note" || n.Vault != "" || n.ImportedFrom != "":
		return Draft{}, ErrPropose{"This was read from another app of yours, and that stays on this computer."}
	}
	d := Draft{Team: st.Team, Server: st.Server, Kind: teamapi.MemoryFinding}
	if n.Kind == store.BrainDecision {
		d.Kind = teamapi.MemoryDecision
	}
	// The filter that kept the memory ran at its writing; a rule added to it
	// since runs here.
	d.Title = clip(redact.String(n.Title), teamapi.MaxMemoryTitle)
	d.Text = clip(redact.String(n.Summary), teamapi.MaxMemoryText)
	if n.Source.SessionID != "" {
		var cwd, root, remote sql.NullString
		err := q.QueryRowContext(ctx, `
			SELECT s.cwd, s.repo_root, (SELECT p.remote_url FROM projects p WHERE p.root = s.repo_root AND s.repo_root <> '' LIMIT 1)
			  FROM sessions s WHERE s.session_id = ?`, n.Source.SessionID).Scan(&cwd, &root, &remote)
		if errors.Is(err, sql.ErrNoRows) {
			return Draft{}, ErrPropose{"Its session is not on this computer, so Caprock cannot tell whether its folder is one you keep from the team. Propose it on the computer it came from."}
		}
		if err != nil {
			return Draft{}, err
		}
		dir := cwd.String
		if dir == "" {
			dir = root.String
		}
		if d.Repo, err = c.mayShare(ctx, st, dir, root.String); err != nil {
			return Draft{}, err
		}
		if d.Repo == "" && root.String != "" {
			d.Repo = remote.String
			if st.excluded(d.Repo, dir) {
				return Draft{}, errExcluded
			}
		}
	}
	d.Current = []teamapi.Memory{}
	if ms, err := LoadMemories(c.DataDir); err == nil {
		for _, m := range CurrentMemories(ms.Memories) {
			if AppliesIn(m, d.Repo) {
				d.Current = append(d.Current, m)
			}
		}
	}
	return d, nil
}

var errExcluded = ErrPropose{"It comes from a repository or folder you excluded from the team."}

// mayShare is the web address of the repository at root, as a report names
// it, or why nothing from dir goes to a team.
func (c *Controller) mayShare(ctx context.Context, st State, dir, root string) (repo string, err error) {
	labels, err := folderLabels(ctx, c.Store.DB())
	if err != nil {
		return "", err
	}
	if root != "" {
		g := c.Git
		if g == nil {
			g = RealGit()
		}
		repo = g.Remote(ctx, root)
	}
	switch {
	case labelOf(labels, dir) == "personal":
		return "", ErrPropose{"It comes from a folder labelled Personal, and nothing from there goes to a team."}
	case st.excluded(repo, dir):
		return "", errExcluded
	}
	return repo, nil
}

// Draft is what a proposal of memory id would send, to show and edit first.
func (c *Controller) Draft(ctx context.Context, id int64) (Draft, error) {
	cl, st, err := c.client(ctx)
	if err != nil {
		return Draft{}, err
	}
	d, err := c.draft(ctx, st, id)
	if err != nil {
		return Draft{}, err
	}
	h, err := cl.Hello(ctx)
	if err != nil {
		return Draft{}, err
	}
	if !Speaks(h, teamapi.FeatureProposals) {
		return Draft{}, ErrPropose{"Your team's server does not take proposals yet. Its admin can update it."}
	}
	return d, nil
}

// Proposing is the form as the user sent it.
type Proposing struct {
	Memory     int64  `json:"memory"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Text       string `json:"text"`
	Everywhere bool   `json:"everywhere"`           // about every repository, not its own
	Supersedes string `json:"supersedes,omitempty"` // a team memory's id
	Base       int    `json:"base,omitempty"`       // the revision of it the form showed
	// Conflicts are the ones the form showed (Conflicts), sent as shown.
	Conflicts []teamapi.Conflict `json:"conflicts,omitempty"`
}

// Propose sends one memory to the team's server, exactly as in. The
// repository is the memory's own, never the caller's word.
func (c *Controller) Propose(ctx context.Context, in Proposing) (Proposed, error) {
	cl, st, err := c.client(ctx)
	if err != nil {
		return Proposed{}, err
	}
	d, err := c.draft(ctx, st, in.Memory)
	if err != nil {
		return Proposed{}, err
	}
	p := teamapi.Proposal{Kind: in.Kind, Title: strings.TrimSpace(in.Title), Text: strings.TrimSpace(in.Text), Repo: d.Repo, Supersedes: in.Supersedes}
	if in.Everywhere {
		p.Repo = ""
	}
	if p.Supersedes != "" {
		p.Base = in.Base
	}
	for _, x := range cleanConflicts(in.Conflicts) {
		if x.Memory != p.Supersedes { // replaced: no conflict is left
			p.Conflicts = append(p.Conflicts, x)
		}
	}
	switch {
	case !slices.Contains(teamapi.MemoryKinds, p.Kind):
		return Proposed{}, ErrPropose{"It is a decision, a convention or a finding."}
	case p.Title == "":
		return Proposed{}, ErrPropose{"It needs a title."}
	case utf8.RuneCountInString(p.Title) > teamapi.MaxMemoryTitle:
		return Proposed{}, ErrPropose{fmt.Sprintf("The title is longer than %d characters.", teamapi.MaxMemoryTitle)}
	case utf8.RuneCountInString(p.Text) > teamapi.MaxMemoryText:
		return Proposed{}, ErrPropose{fmt.Sprintf("The text is longer than %d characters.", teamapi.MaxMemoryText)}
	}
	// What was typed into the form is checked too, and refused rather than
	// changed: what goes is what the user saw.
	words := p.Title + "\n" + p.Text
	for _, x := range p.Conflicts {
		words += "\n" + x.Reason
	}
	if err := noSecrets(words); err != nil {
		return Proposed{}, err
	}
	proposalsMu.Lock()
	ps, err := loadProposals(c.DataDir)
	proposalsMu.Unlock()
	if err != nil {
		return Proposed{}, err
	}
	if slices.ContainsFunc(ps, func(x Proposed) bool { return x.Memory == in.Memory && x.State == teamapi.ProposalPending }) {
		return Proposed{}, ErrPropose{"It is already proposed and waits for an answer."}
	}
	return c.send(ctx, cl, p, in.Memory)
}

func noSecrets(s string) error {
	if _, found := redact.Text(s); found.Total() > 0 {
		return ErrPropose{"It holds what looks like a password, key or card number (" + found.String() + "). Take it out first."}
	}
	return nil
}

// send posts one proposal and remembers it. memory is 0 for a rule.
func (c *Controller) send(ctx context.Context, cl *Client, p teamapi.Proposal, memory int64) (Proposed, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return Proposed{}, err
	}
	p.ID = base64.RawURLEncoding.EncodeToString(id)
	var got teamapi.ProposalState
	if err := cl.do(ctx, "POST", teamapi.PathProposals, p, &got); err != nil {
		return Proposed{}, err
	}
	out := Proposed{Proposal: p, Memory: memory, SentAt: time.Now().UnixMilli(), State: teamapi.ProposalPending}
	proposalsMu.Lock()
	defer proposalsMu.Unlock()
	ps, err := loadProposals(c.DataDir)
	if err != nil {
		return out, err
	}
	ps = append(ps, out)
	if len(ps) > proposalsKeep {
		ps = ps[len(ps)-proposalsKeep:]
	}
	return out, writeJSONFile(filepath.Join(c.DataDir, ProposalsFile), ps)
}

// Shared is the team's layer as the dashboard and the command line show it.
type Shared struct {
	Team      string           `json:"team"`
	Receive   bool             `json:"receive"`
	Memories  []teamapi.Memory `json:"memories"`  // current ones, newest first
	Proposals []Proposed       `json:"proposals"` // this user's, newest first
}

// Shared reads it from this computer's files; it asks the server nothing.
func (c *Controller) Shared(context.Context) (Shared, error) {
	st, err := Load(c.DataDir)
	if err != nil {
		return Shared{}, err
	}
	out := Shared{Team: st.Team, Receive: st.Receive, Memories: []teamapi.Memory{}}
	if st.Receive {
		ms, err := LoadMemories(c.DataDir)
		if err != nil {
			return out, err
		}
		out.Memories = CurrentMemories(ms.Memories)
	}
	proposalsMu.Lock()
	defer proposalsMu.Unlock()
	if out.Proposals, err = loadProposals(c.DataDir); err != nil {
		return out, err
	}
	slices.Reverse(out.Proposals)
	return out, nil
}
