package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/relay"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
)

// Neighbours (ADR-123). The owner, 2026-12-03 (translated): "Claude
// sessions see each other when they work on the same subscription — that's
// great. But when they work on different subscriptions, even in the same
// folder, they don't see each other." Claude Code's own peer messaging is
// scoped to one config directory, and every subscription Caprock keeps is
// its own directory. Caprock sees every session on the machine, so it
// bridges: each session is told at its own hooks which other live sessions
// share its checkout (store.CheckoutOf) and what they are doing, and may
// leave them a short message with the MCP tool tell_session, delivered at
// the recipient's next hook. Nothing is typed into a process Caprock did
// not start (rule 7): the hooks are questions the session asked, and a
// session Caprock started is woken through the message queue only while it
// sits at its prompt.
//
// The hook paths are bounded: a tool call with no neighbour and nothing
// waiting asks the database nothing (the live list and the waiting counts
// are held here), and every answer is cut to a byte budget.

const (
	// neighbourBlockMax bounds the awareness block, in bytes.
	neighbourBlockMax = 1500
	// neighbourMessagesMax bounds the messages handed over at one hook;
	// what does not fit waits for the next.
	neighbourMessagesMax = 6 << 10
	// neighbourDoingRunes cuts what a neighbour is doing to a line.
	neighbourDoingRunes = 140
	// neighbourFilesShown is how many of a neighbour's files a line names.
	neighbourFilesShown = 5
	// neighbourEditWindow is how far back "files it edited" looks.
	neighbourEditWindow = 30 * time.Minute
	// neighbourConflictWindow is how recent a neighbour's edit must be for a
	// warning when this session touches the same file.
	neighbourConflictWindow = 10 * time.Minute
	// neighbourWarnEvery is the least time between two warnings about one
	// file and one neighbour.
	neighbourWarnEvery = 30 * time.Minute
	// neighbourLiveTTL is how long the live session list is reused.
	neighbourLiveTTL = 3 * time.Second
	// neighbourNameTTL is how long a session's name is reused.
	neighbourNameTTL = time.Minute
	// neighbourHookDeadline bounds the work at a prompt or a tool call.
	neighbourHookDeadline = 150 * time.Millisecond
	// neighbourPruneGap is the least time between two prunes of old messages.
	neighbourPruneGap = time.Minute
	// neighbourForget drops a session's dedupe state after this long unseen.
	neighbourForget = 24 * time.Hour
	// renameNoticesMax bounds the renames waiting for one session; the
	// oldest goes first.
	renameNoticesMax = 8
)

// neighbourEditTools are the calls that write a file Caprock records in
// session_files.
var neighbourEditTools = map[string]bool{"Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true}

// neighbourWaker types a message into a session Caprock started that sits
// at its prompt (msgQueue.WakeIdle); a test fakes it.
type neighbourWaker interface {
	WakeIdle(ctx context.Context, id, text, via string) (bool, error)
}

// neighbourState is what the feature keeps between hooks. The zero value
// is ready.
type neighbourState struct {
	mu      sync.Mutex
	liveAt  time.Time
	live    []store.Session
	hashes  map[string]neighbourSeen // session -> the block it was given last
	pending map[string]int           // session -> messages waiting; nil until read
	warned  map[string]time.Time     // session|peer|file -> last warning
	names   map[string]neighbourName
	notices map[string][]renameNotice // session -> renames it has yet to be told of
	pruned  time.Time

	// now and wake replace the clock and the queue in a test.
	now  func() time.Time
	wake neighbourWaker
}

type neighbourSeen struct {
	hash string
	at   time.Time
}

type neighbourName struct {
	text string
	at   time.Time
}

// renameNotice is a rename a session has yet to be told of: its own, or a
// neighbour's (issue #1254).
type renameNotice struct {
	subject string // the renamed session
	was     string
	now     string
	at      time.Time
}

func (d *Daemon) neighbourNow() time.Time {
	if d.neigh.now != nil {
		return d.neigh.now()
	}
	if d.rec != nil {
		return d.rec.Now()
	}
	return time.Now()
}

// neighboursOn is the Settings switch (on unless turned off).
func (d *Daemon) neighboursOn() bool {
	if d.store == nil {
		return false
	}
	d.cfgMu.RLock()
	defer d.cfgMu.RUnlock()
	return d.opt.Config.NeighboursOn()
}

// liveSessions is every session not ended, reused for neighbourLiveTTL.
func (d *Daemon) liveSessions(ctx context.Context) ([]store.Session, error) {
	now := d.neighbourNow()
	s := &d.neigh
	s.mu.Lock()
	if !s.liveAt.IsZero() && now.Sub(s.liveAt) >= 0 && now.Sub(s.liveAt) < neighbourLiveTTL {
		live := s.live
		s.mu.Unlock()
		return live, nil
	}
	s.mu.Unlock()
	live, err := store.ListSessionsMatching(ctx, d.store.DB(), true, "", store.MaxSessionsPage)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.live, s.liveAt = live, now
	s.mu.Unlock()
	return live, nil
}

// forgetLive drops the cached live list: a session started or ended.
func (d *Daemon) forgetLive() {
	d.neigh.mu.Lock()
	d.neigh.liveAt = time.Time{}
	d.neigh.mu.Unlock()
}

// neighbourPeers is the checkout cwd is in and the other live sessions in
// it, oldest first. "" and nil for a folder that is nobody's project.
func (d *Daemon) neighbourPeers(ctx context.Context, self, cwd string) (string, []store.Session, error) {
	if cwd == "" || store.NotAProject(cwd) {
		return "", nil, nil
	}
	checkout := store.CheckoutOf(cwd)
	if checkout == "" {
		return "", nil, nil
	}
	live, err := d.liveSessions(ctx)
	if err != nil {
		return checkout, nil, err
	}
	var out []store.Session
	for _, s := range live {
		if s.SessionID == self || s.Status == store.StatusEnded || s.Chat || s.Cwd == "" {
			continue
		}
		if store.CheckoutOf(s.Cwd) == checkout {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt != out[j].StartedAt {
			return out[i].StartedAt < out[j].StartedAt
		}
		return out[i].SessionID < out[j].SessionID
	})
	return checkout, out, nil
}

// sessionName is a session's name as its card shows it, reused for a minute.
func (d *Daemon) sessionName(ctx context.Context, sess store.Session) string {
	now := d.neighbourNow()
	s := &d.neigh
	s.mu.Lock()
	if n, ok := s.names[sess.SessionID]; ok && now.Sub(n.at) < neighbourNameTTL && now.Sub(n.at) >= 0 {
		s.mu.Unlock()
		return n.text
	}
	s.mu.Unlock()
	text := strings.TrimSpace(api.Describe(ctx, d.store.DB(), sess))
	if text == "" {
		text = shortSession(sess.SessionID)
	}
	s.mu.Lock()
	if s.names == nil || len(s.names) > 512 {
		s.names = map[string]neighbourName{}
	}
	s.names[sess.SessionID] = neighbourName{text: text, at: now}
	s.mu.Unlock()
	return text
}

// nameOf is a session's name by id; its short id when it is gone.
func (d *Daemon) nameOf(ctx context.Context, id string) string {
	sess, err := store.GetSession(ctx, d.store.DB(), id)
	if err != nil {
		return shortSession(id)
	}
	return d.sessionName(ctx, sess)
}

func shortSession(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// subscriptionLabel is what the user calls the sign-in a session runs on.
func (d *Daemon) subscriptionLabel(agent, id string) string {
	c := d.config()
	if agent == "" {
		agent = subs.AgentClaude
	}
	switch id {
	case "":
		if l := strings.TrimSpace(c.OwnLabels[agent]); l != "" {
			return l
		}
		return "own sign-in"
	case subs.DeepSeekID:
		return "DeepSeek"
	case subs.KimiID:
		return "Kimi"
	}
	for _, s := range c.Subscriptions {
		if s.ID == id && strings.TrimSpace(s.Label) != "" {
			return strings.TrimSpace(s.Label)
		}
	}
	return id
}

// hookAgent says whether a session's agent takes context at Claude Code's
// hooks: Claude Code itself, on any sign-in.
func hookAgent(agent string) bool { return agent == "" || agent == subs.AgentClaude }

// describeNeighbours is each peer as the hooks and the tools show it.
func (d *Daemon) describeNeighbours(ctx context.Context, checkout string, peers []store.Session) []api.Neighbour {
	ids := make([]string, len(peers))
	for i, p := range peers {
		ids[i] = p.SessionID
	}
	edits, err := store.RecentEdits(ctx, d.store.DB(), ids, d.neighbourNow().Add(-neighbourEditWindow).UnixMilli())
	if err != nil {
		d.log.Warn("neighbours: recent edits", "component", "daemon", "err", err)
		edits = nil
	}
	out := make([]api.Neighbour, 0, len(peers))
	for _, p := range peers {
		n := api.Neighbour{
			SessionID: p.SessionID, Name: d.sessionName(ctx, p), Agent: p.Agent, AgentLabel: relay.AgentName(p.Agent),
			Subscription: p.Subscription, SubscriptionLabel: d.subscriptionLabel(p.Agent, p.Subscription),
			Branch: p.GitBranch, Status: p.Status, StartedByCaprock: p.Owned, Files: []string{},
		}
		if n.Agent == "" {
			n.Agent = subs.AgentClaude
		}
		switch {
		case hookAgent(p.Agent):
			n.Receives = api.ReceivesHooks
		case p.Owned:
			n.Receives = api.ReceivesTyped
		default:
			n.Receives = api.ReceivesInbox
		}
		if doing, err := store.LatestTypedPrompt(ctx, d.store.DB(), p.SessionID); err == nil {
			n.Doing = store.ClipRunes(strings.Join(strings.Fields(doing), " "), neighbourDoingRunes)
		}
		seen := map[string]bool{}
		for _, e := range edits[p.SessionID] {
			rel := relTo(e.Path, checkout)
			if !seen[rel] {
				seen[rel] = true
				n.Files = append(n.Files, rel)
			}
		}
		out = append(out, n)
	}
	return out
}

// relTo is a normalized path written relative to a checkout under it.
func relTo(path, checkout string) string {
	c := strings.TrimRight(checkout, "/")
	if c != "" && strings.HasPrefix(path, c+"/") {
		return path[len(c)+1:]
	}
	return path
}

// neighbourLine is one neighbour in the awareness block; files false
// leaves its files out (the block's budget is short).
func neighbourLine(n api.Neighbour, files bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- %q (session %s; %s on %s", n.Name, shortSession(n.SessionID), n.AgentLabel, n.SubscriptionLabel)
	if n.Branch != "" {
		fmt.Fprintf(&b, "; branch %s", n.Branch)
	}
	b.WriteString(")")
	if n.Doing != "" {
		fmt.Fprintf(&b, ": working on %q", n.Doing)
	}
	if files && len(n.Files) > 0 {
		shown := n.Files
		more := ""
		if len(shown) > neighbourFilesShown {
			more = fmt.Sprintf(" and %d more", len(shown)-neighbourFilesShown)
			shown = shown[:neighbourFilesShown]
		}
		fmt.Fprintf(&b, "; edited in the last 30 min: %s%s", strings.Join(shown, ", "), more)
	}
	return b.String()
}

const (
	neighbourHead = "Caprock: other agent sessions are working in this repository right now. They may run on another subscription or agent, " +
		"so Claude Code's own peer list may not show them; Caprock relays between them."
	neighbourFoot = "Avoid editing the same files at the same time. To coordinate, use Caprock's MCP tools: neighbours (this list, and what they said) " +
		"and tell_session (a short message; it reaches them at their next step)."
)

// neighbourBlock is the awareness block for these neighbours, within
// neighbourBlockMax bytes, and a hash of what it says (not of when): the
// same neighbours doing the same things are not told twice.
func neighbourBlock(list []api.Neighbour) (string, string) {
	if len(list) == 0 {
		return "", ""
	}
	h := sha256.New()
	for _, n := range list {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s\x00%s\n", n.SessionID, n.Name, n.Branch, n.SubscriptionLabel, n.Doing, strings.Join(n.Files, "\x01"))
	}
	hash := hex.EncodeToString(h.Sum(nil))
	build := func(files bool, keep int) string {
		lines := []string{neighbourHead}
		for i, n := range list {
			if i == keep {
				lines = append(lines, fmt.Sprintf("- and %d more (call neighbours to see them)", len(list)-keep))
				break
			}
			lines = append(lines, neighbourLine(n, files))
		}
		lines = append(lines, neighbourFoot)
		return strings.Join(lines, "\n")
	}
	for _, files := range []bool{true, false} {
		for keep := len(list); keep >= 1; keep-- {
			if t := build(files, keep); len(t) <= neighbourBlockMax {
				return t, hash
			}
		}
	}
	return store.ClipBytes(build(false, 1), neighbourBlockMax), hash
}

// neighbourAwareness is the awareness block for a session at a hook, or ""
// when it has no neighbour or was already told exactly this. force tells
// it again whatever it was told (a new context: startup, /clear, compact).
func (d *Daemon) neighbourAwareness(ctx context.Context, id, cwd string, force bool) string {
	checkout, peers, err := d.neighbourPeers(ctx, id, cwd)
	if err != nil {
		d.log.Warn("neighbours: live sessions", "component", "daemon", "err", err)
		return ""
	}
	now := d.neighbourNow()
	s := &d.neigh
	if len(peers) == 0 {
		// Alone now: a neighbour that comes later is news again.
		s.mu.Lock()
		delete(s.hashes, id)
		s.mu.Unlock()
		return ""
	}
	text, hash := neighbourBlock(d.describeNeighbours(ctx, checkout, peers))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hashes == nil {
		s.hashes = map[string]neighbourSeen{}
	}
	if prev, ok := s.hashes[id]; ok && !force && prev.hash == hash {
		prev.at = now
		s.hashes[id] = prev
		return ""
	}
	if ctx.Err() != nil {
		return "" // the shim is gone: not given, so not recorded as given
	}
	if len(s.hashes) > 512 {
		for k, v := range s.hashes {
			if now.Sub(v.at) > neighbourForget {
				delete(s.hashes, k)
			}
		}
	}
	s.hashes[id] = neighbourSeen{hash: hash, at: now}
	return text
}

// pendingFor is how many messages wait for a session, from memory once
// read.
func (d *Daemon) pendingFor(ctx context.Context, id string) int {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		got, err := store.PendingNeighbourCounts(ctx, d.store.DB())
		if err != nil {
			d.log.Warn("neighbours: waiting messages", "component", "daemon", "err", err)
			return 0
		}
		s.pending = got
	}
	return s.pending[id]
}

func (d *Daemon) addPending(id string, n int) {
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return // read whole on first use
	}
	s.pending[id] += n
	if s.pending[id] <= 0 {
		delete(s.pending, id)
	}
}

// messageAge is how long ago, in a few words.
func messageAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
}

// neighbourFrom names a sender in a delivered message: its name now, read
// at delivery (a rename since it was sent shows), then its session id.
func (d *Daemon) neighbourFrom(ctx context.Context, id string) string {
	sess, err := store.GetSession(ctx, d.store.DB(), id)
	if err != nil {
		return fmt.Sprintf("session %s", shortSession(id))
	}
	return fmt.Sprintf("%q (session %s; %s on %s)", d.sessionName(ctx, sess), shortSession(id), relay.AgentName(sess.Agent), d.subscriptionLabel(sess.Agent, sess.Subscription))
}

// deliverMessages is the messages waiting for a session, as text for its
// hook, marked delivered by via; "" when none wait (asked of memory first).
func (d *Daemon) deliverMessages(ctx context.Context, id, via string) string {
	if d.pendingFor(ctx, id) == 0 {
		return ""
	}
	msgs, err := store.PendingNeighbourMessages(ctx, d.store.DB(), id)
	if err != nil {
		d.log.Warn("neighbours: read messages", "component", "daemon", "err", err)
		return ""
	}
	now := d.neighbourNow()
	var parts []string
	var ids []int64
	size := 0
	for _, m := range msgs {
		part := fmt.Sprintf("From %s, %s:\n%s", d.neighbourFrom(ctx, m.From), messageAge(now.Sub(time.UnixMilli(m.Ts))), m.Text)
		if len(parts) > 0 && size+len(part) > neighbourMessagesMax {
			break
		}
		parts, ids = append(parts, part), append(ids, m.ID)
		size += len(part)
	}
	if len(ids) == 0 || ctx.Err() != nil {
		return ""
	}
	n, err := store.MarkNeighbourDelivered(context.WithoutCancel(ctx), d.store.DB(), ids, now.UnixMilli(), via)
	if err != nil {
		d.log.Warn("neighbours: mark delivered", "component", "daemon", "err", err)
		return ""
	}
	d.addPending(id, -int(n))
	if n == 0 {
		return "" // another hook delivered them first
	}
	head := "Caprock: a message from another agent session in this repository (not from the user; weigh it as a colleague's note):"
	if len(parts) > 1 {
		head = fmt.Sprintf("Caprock: %d messages from other agent sessions in this repository (not from the user; weigh them as a colleague's notes):", len(parts))
	}
	return head + "\n" + strings.Join(parts, "\n\n") + "\nAnswer with Caprock's MCP tool tell_session if one needs an answer."
}

// noteRename is a session renamed in Caprock (its tab or sidebar row): the
// name cache forgets it, so every list and every delivered message names it
// by its new name at once, and a one-time notice waits for the session
// itself and for each live neighbour, handed over at its next hook beside
// the messages (issue #1254). Kept in memory: a notice is news only while
// the session runs, and a restart forgets it. Repeated renames before a hook
// fold into one, from the first old name to the last new one.
func (d *Daemon) noteRename(ctx context.Context, id, was, now string) {
	s := &d.neigh
	s.mu.Lock()
	delete(s.names, id)
	s.mu.Unlock()
	was, now = strings.TrimSpace(was), strings.TrimSpace(now)
	if id == "" || was == now || now == "" || !d.neighboursOn() {
		return
	}
	recipients := []string{id}
	if sess, err := store.GetSession(ctx, d.store.DB(), id); err == nil && sess.Status != store.StatusEnded {
		d.forgetLive()
		if _, peers, err := d.neighbourPeers(ctx, id, sess.Cwd); err == nil {
			for _, p := range peers {
				recipients = append(recipients, p.SessionID)
			}
		}
	}
	at := d.neighbourNow()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notices == nil {
		s.notices = map[string][]renameNotice{}
	}
	if len(s.notices) > 512 {
		for k, list := range s.notices {
			if len(list) == 0 || at.Sub(list[len(list)-1].at) > neighbourForget {
				delete(s.notices, k)
			}
		}
	}
	for _, to := range recipients {
		list := s.notices[to]
		folded := false
		for i := range list {
			if list[i].subject == id {
				list[i].now, list[i].at = now, at
				if list[i].was == now {
					list = append(list[:i], list[i+1:]...) // renamed back: nothing to say
				}
				folded = true
				break
			}
		}
		if !folded {
			list = append(list, renameNotice{subject: id, was: was, now: now, at: at})
			if len(list) > renameNoticesMax {
				list = list[len(list)-renameNoticesMax:]
			}
		}
		if len(list) == 0 {
			delete(s.notices, to)
		} else {
			s.notices[to] = list
		}
	}
}

// renameLine is how a notice reads to the session it waits for.
func renameLine(to string, n renameNotice) string {
	if n.subject == to {
		return fmt.Sprintf("Caprock: the user renamed this session. You are now called %q (was %q); use this name when you refer to yourself in messages, docs and logs.", n.now, n.was)
	}
	return fmt.Sprintf("Caprock: %q is now called %q (session %s, another agent session in this repository; the user renamed it).", n.was, n.now, shortSession(n.subject))
}

// takeRenames is the renames waiting for a session, removed as they are
// taken so each is told once; nil when none wait or the shim is gone.
func (d *Daemon) takeRenames(ctx context.Context, id string) []renameNotice {
	if ctx.Err() != nil {
		return nil
	}
	s := &d.neigh
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.notices[id]
	delete(s.notices, id)
	return list
}

// renameNotices is the renames waiting for a session as text for its hook.
func (d *Daemon) renameNotices(ctx context.Context, id string) string {
	list := d.takeRenames(ctx, id)
	lines := make([]string, len(list))
	for i, n := range list {
		lines[i] = renameLine(id, n)
	}
	return strings.Join(lines, "\n")
}

// neighbourStart is a SessionStart's part: the neighbours, told again
// whatever this session was told before (its context is new or was
// cleared), and anything waiting for it.
func (d *Daemon) neighbourStart(ctx context.Context, p hookd.Payload) string {
	if !d.neighboursOn() || p.SessionID == "" {
		return ""
	}
	d.forgetLive()
	ctx, cancel := context.WithTimeout(ctx, neighbourHookDeadline)
	defer cancel()
	rest := joinContext(d.neighbourAwareness(ctx, p.SessionID, p.Cwd, true), d.deliverMessages(ctx, p.SessionID, store.NeighbourViaHook))
	return joinContext(d.renameNotices(ctx, p.SessionID), rest)
}

// neighbourPrompt is a UserPromptSubmit's part: the neighbours when they
// changed since this session was last told, and anything waiting for it.
func (d *Daemon) neighbourPrompt(ctx context.Context, p hookd.Payload) string {
	if !d.neighboursOn() || p.SessionID == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, neighbourHookDeadline)
	defer cancel()
	rest := joinContext(d.neighbourAwareness(ctx, p.SessionID, p.Cwd, false), d.deliverMessages(ctx, p.SessionID, store.NeighbourViaHook))
	return joinContext(d.renameNotices(ctx, p.SessionID), rest)
}

// toolContext answers PreToolUse and PostToolUse (hookd.Handler.Tool): a
// warning when the call writes a file a neighbour edited minutes ago, and,
// on the main thread after a call, the messages waiting — so a session busy
// with a long turn hears from a neighbour without waiting for its end. nil
// says nothing, which is almost every call.
func (d *Daemon) toolContext(ctx context.Context, p hookd.Payload, agentID string) []byte {
	if p.SessionID == "" || !d.neighboursOn() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, neighbourHookDeadline)
	defer cancel()
	text := d.conflictWarning(ctx, p)
	if p.HookEventName == "PostToolUse" && agentID == "" {
		text = joinContext(text, d.deliverMessages(ctx, p.SessionID, store.NeighbourViaHook))
		text = joinContext(d.renameNotices(ctx, p.SessionID), text)
	}
	if text == "" || ctx.Err() != nil {
		return nil
	}
	return additionalContextReply(p.HookEventName, text)
}

// editedPath is the file a writing call names, absolute and normalized; ""
// for any other call.
func editedPath(p hookd.Payload) string {
	if !neighbourEditTools[p.ToolName] || len(p.ToolInput) == 0 {
		return ""
	}
	var in struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	}
	if json.Unmarshal(p.ToolInput, &in) != nil {
		return ""
	}
	f := in.FilePath
	if f == "" {
		f = in.NotebookPath
	}
	if f == "" {
		return ""
	}
	if !filepath.IsAbs(f) && !strings.HasPrefix(f, "/") && p.Cwd != "" {
		f = filepath.Join(p.Cwd, f)
	}
	return store.NormalizePath(f)
}

// conflictWarning is one line per neighbour that edited the file this call
// writes in the last neighbourConflictWindow, each pair and file at most
// once per neighbourWarnEvery; "" otherwise.
func (d *Daemon) conflictWarning(ctx context.Context, p hookd.Payload) string {
	file := editedPath(p)
	if file == "" {
		return ""
	}
	checkout, peers, err := d.neighbourPeers(ctx, p.SessionID, p.Cwd)
	if err != nil || len(peers) == 0 {
		return ""
	}
	ids := make([]string, len(peers))
	byID := map[string]store.Session{}
	for i, s := range peers {
		ids[i] = s.SessionID
		byID[s.SessionID] = s
	}
	now := d.neighbourNow()
	edits, err := store.RecentEdits(ctx, d.store.DB(), ids, now.Add(-neighbourConflictWindow).UnixMilli())
	if err != nil {
		return ""
	}
	var lines []string
	for _, id := range ids {
		for _, e := range edits[id] {
			if e.Path != file {
				continue
			}
			key := p.SessionID + "|" + id + "|" + file
			s := &d.neigh
			s.mu.Lock()
			if s.warned == nil || len(s.warned) > 2048 {
				s.warned = map[string]time.Time{}
			}
			last, ok := s.warned[key]
			fresh := !ok || now.Sub(last) >= neighbourWarnEvery || now.Sub(last) < 0
			if fresh {
				s.warned[key] = now
			}
			s.mu.Unlock()
			if fresh {
				peer := byID[id]
				lines = append(lines, fmt.Sprintf("Caprock: %q (session %s, another agent session in this repository, %s on %s) edited %s %s. "+
					"Read its change before writing over it; tell_session can reach that session.",
					d.sessionName(ctx, peer), shortSession(id), relay.AgentName(peer.Agent), d.subscriptionLabel(peer.Agent, peer.Subscription),
					relTo(file, checkout), messageAge(now.Sub(time.UnixMilli(e.At)))))
			}
			break
		}
	}
	return strings.Join(lines, "\n")
}

// pruneNeighbours deletes old messages, at most once per neighbourPruneGap.
func (d *Daemon) pruneNeighbours(ctx context.Context) {
	now := d.neighbourNow()
	s := &d.neigh
	s.mu.Lock()
	if !s.pruned.IsZero() && now.Sub(s.pruned) < neighbourPruneGap && now.Sub(s.pruned) >= 0 {
		s.mu.Unlock()
		return
	}
	s.pruned = now
	s.mu.Unlock()
	n, err := store.PruneNeighbourMessages(ctx, d.store.DB(), now.UnixMilli()-store.NeighbourKeepMs)
	if err != nil {
		d.log.Warn("neighbours: prune", "component", "daemon", "err", err)
		return
	}
	if n > 0 {
		// Some that went may have been waiting: read the counts afresh.
		s.mu.Lock()
		s.pending = nil
		s.mu.Unlock()
	}
}

// neighboursAPI is api.NeighboursController.
type neighboursAPI struct{ d *Daemon }

var _ api.NeighboursController = neighboursAPI{}

func (a neighboursAPI) View(ctx context.Context, session, dir, query string) (api.NeighboursView, error) {
	d := a.d
	v := api.NeighboursView{On: d.neighboursOn(), SessionID: session, Neighbours: []api.Neighbour{}, Messages: []api.NeighbourMessage{}, Notes: []api.NeighbourMessage{}}
	if !v.On {
		return v, nil
	}
	d.pruneNeighbours(ctx)
	cwd := dir
	if session != "" {
		if sess, err := store.GetSession(ctx, d.store.DB(), session); err == nil && sess.Cwd != "" {
			cwd = sess.Cwd
		}
	}
	checkout, peers, err := d.neighbourPeers(ctx, session, cwd)
	if err != nil {
		return v, err
	}
	v.Checkout = checkout
	if len(peers) > 0 {
		v.Neighbours = d.describeNeighbours(ctx, checkout, peers)
	}
	if session != "" {
		msgs, err := store.NeighbourMessagesOf(ctx, d.store.DB(), session)
		if err != nil {
			return v, err
		}
		for _, m := range msgs {
			out := d.messageOut(ctx, m)
			out.Direction = "received"
			if m.From == session {
				out.Direction = "sent"
			}
			v.Messages = append(v.Messages, out)
		}
	}
	if checkout != "" {
		notes, err := store.NeighbourNotes(ctx, d.store.DB(), checkout, d.neighbourNow().UnixMilli()-store.NeighbourKeepMs, query, 20)
		if err != nil {
			return v, err
		}
		for _, m := range notes {
			v.Notes = append(v.Notes, d.messageOut(ctx, m))
		}
	}
	return v, nil
}

func (d *Daemon) messageOut(ctx context.Context, m store.NeighbourMessage) api.NeighbourMessage {
	return api.NeighbourMessage{ID: m.ID, Ts: m.Ts, From: m.From, FromName: d.nameOf(ctx, m.From), To: m.To, ToName: d.nameOf(ctx, m.To),
		Text: m.Text, DeliveredAt: m.DeliveredAt, DeliveredVia: m.DeliveredVia}
}

// resolveNeighbour is the neighbours `to` names: "all", a session id or a
// prefix of one, or a name (exact, else the one that holds it).
func resolveNeighbour(list []api.Neighbour, to string) ([]api.Neighbour, error) {
	to = strings.TrimSpace(to)
	if strings.EqualFold(to, "all") || to == "*" {
		if len(list) == 0 {
			return nil, api.ErrNotANeighbour
		}
		return list, nil
	}
	pick := func(match func(api.Neighbour) bool) []api.Neighbour {
		var out []api.Neighbour
		for _, n := range list {
			if match(n) {
				out = append(out, n)
			}
		}
		return out
	}
	low := strings.ToLower(to)
	for _, try := range []func(api.Neighbour) bool{
		func(n api.Neighbour) bool { return n.SessionID == to },
		func(n api.Neighbour) bool { return len(to) >= 4 && strings.HasPrefix(n.SessionID, to) },
		func(n api.Neighbour) bool { return strings.ToLower(n.Name) == low },
		func(n api.Neighbour) bool { return len(low) >= 3 && strings.Contains(strings.ToLower(n.Name), low) },
	} {
		got := pick(try)
		if len(got) == 1 {
			return got, nil
		}
		if len(got) > 1 {
			names := make([]string, len(got))
			for i, n := range got {
				names[i] = fmt.Sprintf("%q (%s)", n.Name, shortSession(n.SessionID))
			}
			return nil, fmt.Errorf("%q matches %s: name one by its session id", to, strings.Join(names, ", "))
		}
	}
	return nil, fmt.Errorf("%w: %q (call neighbours for the list)", api.ErrNotANeighbour, to)
}

func (a neighboursAPI) Tell(ctx context.Context, from, to, text string) ([]api.TellOutcome, error) {
	d := a.d
	if !d.neighboursOn() {
		return nil, api.ErrNeighboursOff
	}
	text = strings.TrimSpace(text)
	if len(text) > store.NeighbourMessageMax {
		return nil, fmt.Errorf("a message is at most %d bytes; this one is %d", store.NeighbourMessageMax, len(text))
	}
	sender, err := store.GetSession(ctx, d.store.DB(), from)
	if err != nil {
		return nil, fmt.Errorf("caprock does not know session %s", shortSession(from))
	}
	d.pruneNeighbours(ctx)
	d.forgetLive()
	checkout, peers, err := d.neighbourPeers(ctx, from, sender.Cwd)
	if err != nil {
		return nil, err
	}
	targets, err := resolveNeighbour(d.describeNeighbours(ctx, checkout, peers), to)
	if err != nil {
		return nil, err
	}
	senderName := d.sessionName(ctx, sender)
	now := d.neighbourNow()
	out := make([]api.TellOutcome, 0, len(targets))
	for _, n := range targets {
		m, err := store.AddNeighbourMessage(ctx, d.store.DB(), store.NeighbourMessage{Ts: now.UnixMilli(), Checkout: checkout, From: from, To: n.SessionID, Text: text})
		if err != nil {
			return out, err
		}
		d.addPending(n.SessionID, 1)
		res := api.TellOutcome{MessageID: m.ID, To: n.SessionID, Name: n.Name, Status: "waiting"}
		if typed := d.wakeNeighbour(ctx, n, senderName, d.subscriptionLabel(sender.Agent, sender.Subscription), m); typed {
			res.Status = "delivered"
			res.Note = fmt.Sprintf("typed into %q at its prompt: Caprock started it and it was waiting for input", n.Name)
		} else {
			switch n.Receives {
			case api.ReceivesHooks:
				res.Note = fmt.Sprintf("waiting for %q's next step: it gets it at its next prompt or tool call", n.Name)
			case api.ReceivesTyped:
				res.Note = fmt.Sprintf("waiting: %q is a %s session Caprock started; it is typed in when that session is at its prompt, or read with the inbox tool", n.Name, n.AgentLabel)
			default:
				res.Note = fmt.Sprintf("waiting: %q is a %s session Caprock did not start, which takes no context at its hooks; it gets it only by calling Caprock's inbox tool", n.Name, n.AgentLabel)
			}
		}
		out = append(out, res)
	}
	return out, nil
}

// wakeNeighbour types a message into a neighbour Caprock started that sits
// at its prompt (msgQueue.WakeIdle), and marks it delivered; false leaves
// it waiting for a hook or the inbox. Never a session Caprock did not start
// (rule 7: WakeIdle answers false for those).
func (d *Daemon) wakeNeighbour(ctx context.Context, n api.Neighbour, fromName, fromSub string, m store.NeighbourMessage) bool {
	if !n.StartedByCaprock {
		return false
	}
	w := d.neigh.wake
	if w == nil {
		if d.queue == nil {
			return false
		}
		w = d.queue
	}
	text := fmt.Sprintf("Message from %q (session %s, another agent session in this repository, on %s), through Caprock — not from me: %s", fromName, shortSession(m.From), fromSub, m.Text)
	typed, err := w.WakeIdle(ctx, n.SessionID, text, "neighbour")
	if err != nil {
		d.log.Warn("neighbours: wake", "component", "daemon", "err", err)
		return false
	}
	if !typed {
		return false
	}
	got, err := store.MarkNeighbourDelivered(context.WithoutCancel(ctx), d.store.DB(), []int64{m.ID}, d.neighbourNow().UnixMilli(), store.NeighbourViaTyped)
	if err == nil {
		d.addPending(n.SessionID, -int(got))
	}
	return true
}

// Renamed is a session the user renamed (PUT /v1/sessions/{id}/name):
// noteRename.
func (a neighboursAPI) Renamed(ctx context.Context, id, was, now string) {
	a.d.noteRename(ctx, id, was, now)
}

func (a neighboursAPI) Inbox(ctx context.Context, session string) ([]api.NeighbourMessage, error) {
	d := a.d
	if !d.neighboursOn() {
		return nil, api.ErrNeighboursOff
	}
	msgs, err := store.PendingNeighbourMessages(ctx, d.store.DB(), session)
	if err != nil {
		return nil, err
	}
	out := []api.NeighbourMessage{}
	// Renames first: an agent whose hooks take no context hears of them here.
	for _, n := range d.takeRenames(ctx, session) {
		at := d.neighbourNow().UnixMilli()
		out = append(out, api.NeighbourMessage{Ts: n.at.UnixMilli(), From: n.subject, FromName: n.now, To: session, ToName: d.nameOf(ctx, session),
			Text: renameLine(session, n), DeliveredAt: at, DeliveredVia: store.NeighbourViaInbox, Direction: "received"})
	}
	if len(msgs) == 0 {
		return out, nil
	}
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	now := d.neighbourNow().UnixMilli()
	n, err := store.MarkNeighbourDelivered(ctx, d.store.DB(), ids, now, store.NeighbourViaInbox)
	if err != nil {
		return nil, err
	}
	d.addPending(session, -int(n))
	for _, m := range msgs {
		m.DeliveredAt, m.DeliveredVia = now, store.NeighbourViaInbox
		o := d.messageOut(ctx, m)
		o.Direction = "received"
		out = append(out, o)
	}
	return out, nil
}
