package team

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/dspv/caprock/teamapi"
)

// Rules a repository already keeps in its agents' instructions files, offered
// to the team (issue #1195). They are read here, shown whole, and the ones
// the user picks go as proposals: none is a rule before a person on the
// team's server approves it.

// ruleFiles are looked for at a repository's root, in this order; the same
// words in two of them are offered once.
var ruleFiles = []string{"AGENTS.md", "CLAUDE.md", ".claude/CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md", ".cursorrules", ".cursor/rules/*.mdc", ".cursor/rules/*.md"}

const (
	maxRuleFile  = 256 << 10
	ruleSection  = 600 // runes: a section longer than this is split at its list
	maxRuleDraft = 200
)

// Reasons a draft cannot be proposed.
const (
	DraftIsRule   = "already a team rule"
	DraftProposed = "already proposed"
	DraftTooLong  = "longer than a rule may be"
	DraftSecret   = "holds what looks like a password or key"
)

// RuleDraft is one rule found in a repository's files.
type RuleDraft struct {
	ID    string `json:"id"` // of its words: what is sent is what was shown
	File  string `json:"file"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Skip  string `json:"skip,omitempty"` // why it cannot be proposed
}

// RuleDrafts is what the import shows before anything is sent.
type RuleDrafts struct {
	Team   string      `json:"team"`
	Server string      `json:"server"`
	Repo   string      `json:"repo,omitempty"`
	Drafts []RuleDraft `json:"drafts"`
}

func ruleKey(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }

// ruleDrafts reads the instructions files of the repository dir is in.
func (c *Controller) ruleDrafts(ctx context.Context, st State, root string) (RuleDrafts, error) {
	out := RuleDrafts{Team: st.Team, Server: st.Server, Drafts: []RuleDraft{}}
	if root == "" || !filepath.IsAbs(root) {
		return out, ErrPropose{"That folder is not in a git repository."}
	}
	repo, err := c.mayShare(ctx, st, root, root)
	if err != nil {
		return out, err
	}
	out.Repo = repo
	taken := map[string]string{}
	rs, err := LoadRules(c.DataDir)
	if err != nil {
		return out, err
	}
	for _, r := range rs.Rules {
		taken[ruleKey(r.Text)] = DraftIsRule
	}
	proposalsMu.Lock()
	ps, err := loadProposals(c.DataDir)
	proposalsMu.Unlock()
	if err != nil {
		return out, err
	}
	for _, p := range ps {
		if p.Kind == teamapi.RuleKind && p.State == teamapi.ProposalPending {
			taken[ruleKey(p.Text)] = DraftProposed
		}
	}
	shown := map[string]bool{}
	for _, f := range instructionFiles(root) {
		text, err := readInside(root, f)
		if err != nil {
			continue // unreadable, too large, or a link out of the repository
		}
		for _, d := range splitRules(text) {
			k := ruleKey(d.Text)
			if shown[k] || len(out.Drafts) >= maxRuleDraft {
				continue
			}
			shown[k] = true
			d.File, d.Skip = filepath.ToSlash(f), taken[k]
			switch {
			case d.Skip != "":
			case utf8.RuneCountInString(d.Text) > teamapi.MaxRuleText:
				d.Skip = DraftTooLong
			case noSecrets(d.Title+"\n"+d.Text) != nil:
				d.Skip = DraftSecret
			}
			sum := sha256.Sum256([]byte(d.Title + "\n" + d.Text))
			d.ID = hex.EncodeToString(sum[:8])
			out.Drafts = append(out.Drafts, d)
		}
	}
	return out, nil
}

// RuleDrafts is what importing from the repository at root would offer.
func (c *Controller) RuleDrafts(ctx context.Context, root string) (RuleDrafts, error) {
	st, err := Load(c.DataDir)
	if err != nil {
		return RuleDrafts{}, err
	}
	return c.ruleDrafts(ctx, st, root)
}

// ProposeRules sends the drafts named by ids, each a proposal of its own, and
// says how many went. The files are read again: an id that no longer matches
// what they say was not shown, and stops it before anything is sent.
func (c *Controller) ProposeRules(ctx context.Context, root string, ids []string, everywhere bool) (int, error) {
	cl, st, err := c.client(ctx)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, ErrPropose{"Pick at least one rule."}
	}
	all, err := c.ruleDrafts(ctx, st, root)
	if err != nil {
		return 0, err
	}
	var send []RuleDraft
	for _, d := range all.Drafts {
		if slices.Contains(ids, d.ID) {
			if d.Skip != "" {
				return 0, ErrPropose{"“" + d.Title + "” cannot be proposed: " + d.Skip + "."}
			}
			send = append(send, d)
		}
	}
	if len(send) != len(ids) {
		return 0, ErrPropose{"The files changed since you looked. Look again."}
	}
	h, err := cl.Hello(ctx)
	if err != nil {
		return 0, err
	}
	if !Speaks(h, teamapi.FeatureProposals) {
		return 0, ErrPropose{"Your team's server does not take proposals yet. Its admin can update it."}
	}
	for i, d := range send {
		p := teamapi.Proposal{Kind: teamapi.RuleKind, Title: d.Title, Text: d.Text, Repo: all.Repo}
		if everywhere {
			p.Repo = ""
		}
		if _, err := c.send(ctx, cl, p, 0); err != nil {
			return i, err
		}
	}
	return len(send), nil
}

func instructionFiles(root string) []string {
	var out []string
	for _, pat := range ruleFiles {
		found, _ := filepath.Glob(filepath.Join(globEscape(root), filepath.FromSlash(pat)))
		sort.Strings(found)
		for _, f := range found {
			if rel, err := filepath.Rel(root, f); err == nil {
				out = append(out, rel)
			}
		}
	}
	return out
}

// globEscape keeps a folder whose own name holds a pattern's characters from
// being read as one. Windows has no escape, and no such names but "[".
func globEscape(s string) string {
	if os.PathSeparator == '\\' {
		return s
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(s)
}

// readInside reads rel under root; a link that leads out is refused.
func readInside(root, rel string) (string, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	f, err := r.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxRuleFile+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxRuleFile || !utf8.Valid(b) {
		return "", errors.New("not a text file of a readable size")
	}
	return string(b), nil
}

var (
	mdHeading = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*\s*$`)
	mdItem    = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)
	mdComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	mdLead    = regexp.MustCompile(`^\*\*(.+?)\*\*`)
	mdImport  = regexp.MustCompile(`^@\S+$`) // Claude Code's "@path": another file's words
)

// splitRules cuts an instructions file into rules: a section under its
// heading is one, and a long section that is a list is one for each item.
func splitRules(text string) []RuleDraft {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	if rest, ok := strings.CutPrefix(text, "---\n"); ok { // front matter
		if _, body, ok := strings.Cut(rest, "\n---\n"); ok {
			text = body
		}
	}
	text = mdComment.ReplaceAllString(text, "")
	var out []RuleDraft
	title, body, fenced := "", []string{}, false
	flush := func() {
		out = append(out, section(title, body)...)
		body = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if fence(line) {
			fenced = !fenced
		} else if m := mdHeading.FindStringSubmatch(line); m != nil && !fenced {
			flush()
			title = m[1]
			continue
		} else if !fenced && mdImport.MatchString(strings.TrimSpace(line)) {
			continue
		}
		body = append(body, line)
	}
	flush()
	return out
}

func fence(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

func section(title string, lines []string) []RuleDraft {
	whole := strings.TrimSpace(strings.Join(lines, "\n"))
	if whole == "" {
		return nil
	}
	title = plain(title)
	if utf8.RuneCountInString(whole) <= ruleSection {
		return []RuleDraft{{Title: clip(title, teamapi.MaxRuleTitle), Text: whole}}
	}
	// Its top-level list items, and what stands before the first.
	var parts [][]string
	var cur []string
	items, fenced := 0, false
	for _, l := range lines {
		if fence(l) {
			fenced = !fenced
		}
		if !fenced && mdItem.MatchString(l) {
			parts, cur = append(parts, cur), nil
			items++
			l = mdItem.ReplaceAllString(l, "")
		} else if items > 0 {
			l = strings.TrimPrefix(strings.TrimPrefix(l, "  "), " ")
		}
		cur = append(cur, l)
	}
	parts = append(parts, cur)
	if items < 2 {
		return []RuleDraft{{Title: clip(title, teamapi.MaxRuleTitle), Text: whole}}
	}
	var out []RuleDraft
	for _, p := range parts {
		t := strings.TrimSpace(strings.Join(p, "\n"))
		if t == "" {
			continue
		}
		name := title
		if m := mdLead.FindStringSubmatch(t); m != nil {
			name = strings.TrimRight(plain(m[1]), ".:")
		}
		out = append(out, RuleDraft{Title: clip(name, teamapi.MaxRuleTitle), Text: t})
	}
	return out
}

func plain(s string) string {
	return strings.TrimSpace(strings.NewReplacer("**", "", "`", "").Replace(s))
}
