package omi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// Conversations and to-dos (ADR-128, amended 2026-12-18): read only while the
// user has them switched on, with read-only tools of Omi's MCP server
// (backend/utils/mcp_server, read 2026-12-18):
//
//   - get_conversations: cards newest first — title, overview (a summary Omi
//     wrote), category, times — without those Omi itself hides (junk,
//     fragments, media, background);
//   - get_deleted_conversations: ids the user deleted since a time;
//   - get_action_items: to-dos, with updated_since also the changed and
//     deleted ones;
//   - get_conversation_by_id: one conversation's transcript, only when the
//     user or their agent opens it. A transcript is never stored.

const (
	// ConversationPages caps one read of conversations. Omi fits fewer than
	// PageSize cards in a page when their summaries are long.
	ConversationPages = 100
	// conversationLookback is how far behind the newest a read goes on even
	// with nothing new: a late-synced conversation appears at its own time.
	conversationLookback = 3 * 24 * time.Hour
	// TaskPageSize is how many to-dos one call asks for; the tool's maximum.
	TaskPageSize = 500
	// taskPages caps one read of to-dos.
	taskPages = 100
	// taskRelist is how often every to-do is listed again: Omi leaves no
	// trace of one deleted for good.
	taskRelist = 24 * time.Hour
	// feedOverlap is how much of the last read an incremental one repeats.
	feedOverlap = 5 * time.Minute
)

// ErrNeedsSignIn is conversations switched on for a sign-in that was only
// asked for memories.
var ErrNeedsSignIn = errors.New("the Omi sign-in covers memories alone: connect Omi once more and allow conversations and to-dos")

// grantsMore reports whether a granted scope holds both reads.
func grantsMore(scope string) bool {
	have := strings.Fields(scope)
	return slices.Contains(have, "conversations.read") && slices.Contains(have, "action_items.read")
}

// moreState is omi.json's part on conversations and to-dos.
type moreState struct {
	On bool `json:"on"`
	// FullRead is set once a read went through every conversation.
	FullRead bool `json:"full_read,omitempty"`
	// DeletedSince is when the deleted conversations were last asked for,
	// TasksSince the changed to-dos, TasksFullAt all of them (unix ms).
	DeletedSince int64  `json:"deleted_since,omitempty"`
	TasksSince   int64  `json:"tasks_since,omitempty"`
	TasksFullAt  int64  `json:"tasks_full_at,omitempty"`
	Error        string `json:"error,omitempty"`
}

// MoreStatus is what Settings shows of them.
type MoreStatus struct {
	On bool `json:"on"`
	// NeedsSignIn is set when switching them on takes Omi's consent page
	// again: the sign-in was asked for memories alone.
	NeedsSignIn bool   `json:"needs_sign_in,omitempty"`
	Error       string `json:"error,omitempty"`
	store.OmiMoreCounts
}

// Conversation is one card of get_conversations; only these fields are asked
// for and read.
type Conversation struct {
	ID         string `json:"id"`
	Structured struct {
		Title    string `json:"title"`
		Overview string `json:"overview"`
		Category string `json:"category"`
	} `json:"structured"`
	Started   json.RawMessage `json:"started_at"`
	Finished  json.RawMessage `json:"finished_at"`
	Created   json.RawMessage `json:"created_at"`
	Discarded bool            `json:"discarded"`
	Kind      string          `json:"kind"`
}

// conversationFields is what is asked for: no participants, no places.
var conversationFields = []string{"title", "overview", "category", "started_at", "finished_at", "created_at", "discarded", "kind"}

// Noise is why a conversation is not worth keeping, "" when it is: thrown
// away in Omi, not the user's own (Omi's kinds media and background), or a
// summary too short to say anything (Memory.Noise's rule). The same one
// twice is the store's to find.
func (c Conversation) Noise() string {
	switch {
	case c.Discarded:
		return store.OmiSkipRemoved
	case c.Kind == "media" || c.Kind == "background":
		return store.OmiSkipBackground
	case TooShort(c.Structured.Overview):
		return store.OmiSkipShort
	}
	return ""
}

func (c Conversation) at() int64 {
	if t := parseTime(c.Started); t > 0 {
		return t
	}
	return parseTime(c.Created)
}

// ConversationPage is one answer of get_conversations.
type ConversationPage struct {
	Conversations []Conversation `json:"conversations"`
	NextCursor    string         `json:"next_cursor"`
}

func (c *Client) tool(ctx context.Context, bearer, name string, args map[string]any, out any) error {
	raw, err := c.callTool(ctx, bearer, name, args)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("the answer from Omi to %s was not understood: %w", name, err)
	}
	return nil
}

// Conversations asks for one page of conversation cards, newest first.
func (c *Client) Conversations(ctx context.Context, bearer, cursor string) (ConversationPage, error) {
	args := map[string]any{"limit": PageSize, "fields": conversationFields}
	if cursor != "" {
		args["cursor"] = cursor
	}
	var p ConversationPage
	return p, c.tool(ctx, bearer, "get_conversations", args, &p)
}

// DeletedConversations asks for the ids deleted in Omi since then.
func (c *Client) DeletedConversations(ctx context.Context, bearer string, since time.Time, cursor string) (ids []string, next string, err error) {
	args := map[string]any{"deleted_since": since.UTC().Format(time.RFC3339)}
	if cursor != "" {
		args["cursor"] = cursor
	}
	var p struct {
		Deleted []struct {
			ID string `json:"id"`
		} `json:"deleted"`
		NextCursor string `json:"next_cursor"`
	}
	if err := c.tool(ctx, bearer, "get_deleted_conversations", args, &p); err != nil {
		return nil, "", err
	}
	for _, d := range p.Deleted {
		ids = append(ids, d.ID)
	}
	return ids, p.NextCursor, nil
}

// ActionItems asks for one page of to-dos: every one when since is zero,
// else those changed or deleted since then.
func (c *Client) ActionItems(ctx context.Context, bearer string, since time.Time, cursor string) ([]store.OmiTask, string, error) {
	args := map[string]any{"limit": TaskPageSize}
	if !since.IsZero() {
		args["updated_since"] = since.UTC().Format(time.RFC3339)
	}
	if cursor != "" {
		args["cursor"] = cursor
	}
	var p struct {
		Items []struct {
			ID          string          `json:"id"`
			Description string          `json:"description"`
			Completed   bool            `json:"completed"`
			Created     json.RawMessage `json:"created_at"`
			Due         json.RawMessage `json:"due_at"`
			CompletedAt json.RawMessage `json:"completed_at"`
			Deleted     bool            `json:"deleted"`
		} `json:"action_items"`
		NextCursor string `json:"next_cursor"`
	}
	if err := c.tool(ctx, bearer, "get_action_items", args, &p); err != nil {
		return nil, "", err
	}
	out := make([]store.OmiTask, 0, len(p.Items))
	for _, i := range p.Items {
		out = append(out, store.OmiTask{OmiID: i.ID, Description: i.Description, Completed: i.Completed, Deleted: i.Deleted,
			CreatedAt: parseTime(i.Created), DueAt: parseTime(i.Due), CompletedAt: parseTime(i.CompletedAt)})
	}
	return out, p.NextCursor, nil
}

// Transcript is one page of what was said, a "[h:mm:ss] Speaker: text" line
// per turn.
type Transcript struct {
	Text       string `json:"transcript"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// Transcript asks for one page of a conversation's transcript.
func (c *Client) Transcript(ctx context.Context, bearer, id, cursor string) (Transcript, error) {
	args := map[string]any{"conversation_id": id}
	if cursor != "" {
		args["cursor"] = cursor
	}
	var p struct {
		Conversation struct {
			Transcript string `json:"transcript"`
		} `json:"conversation"`
		NextCursor string `json:"next_cursor"`
	}
	err := c.tool(ctx, bearer, "get_conversation_by_id", args, &p)
	return Transcript{Text: p.Conversation.Transcript, NextCursor: p.NextCursor}, err
}

// readMore reads conversations, then to-dos, noting in st how far it got.
// Being refused them does not fail the read of memories: st says it.
func (s *Service) readMore(ctx context.Context, tok *token, st *moreState) ([]int64, error) {
	nodes, err := s.readConversations(ctx, tok, st)
	if err == nil {
		err = s.readTasks(ctx, tok, st)
	}
	if errors.Is(err, ErrForbidden) {
		st.Error = "Omi did not allow reading your conversations and to-dos with this sign-in or key."
		return nodes, nil
	}
	if err == nil {
		st.Error = ""
	}
	return nodes, err
}

func (s *Service) readConversations(ctx context.Context, tok *token, st *moreState) ([]int64, error) {
	var nodes []int64
	started := s.now()
	// Deletions first, from before this read: one deleted during it is
	// listed by the next.
	if st.DeletedSince > 0 {
		cursor := ""
		for range ConversationPages {
			var ids []string
			var next string
			err := tok.do(ctx, func(b string) (err error) {
				ids, next, err = s.client().DeletedConversations(ctx, b, time.UnixMilli(st.DeletedSince).Add(-feedOverlap), cursor)
				return err
			})
			if err != nil {
				return nodes, err
			}
			err = s.Store.WithTx(ctx, func(q store.Querier) error {
				gone, err := store.DropOmiConversations(ctx, q, ids)
				nodes = append(nodes, gone...)
				return err
			})
			if err != nil {
				return nodes, err
			}
			if next == "" {
				break
			}
			cursor = next
		}
	}
	st.DeletedSince = started.UnixMilli()
	cursor, newest := "", int64(0)
	for range ConversationPages {
		var page ConversationPage
		err := tok.do(ctx, func(b string) (err error) {
			page, err = s.client().Conversations(ctx, b, cursor)
			return err
		})
		if err != nil {
			return nodes, err
		}
		convs := make([]store.OmiConversation, 0, len(page.Conversations))
		oldest := int64(0)
		for _, c := range page.Conversations {
			convs = append(convs, store.OmiConversation{ID: c.ID, Title: c.Structured.Title, Overview: c.Structured.Overview,
				Category: c.Structured.Category, StartedAt: c.at(), FinishedAt: parseTime(c.Finished), Noise: c.Noise()})
			// The list's own order is created_at's.
			if t := parseTime(c.Created); t > 0 {
				newest, oldest = max(newest, t), t
			}
		}
		var saved store.OmiSaved
		err = s.Store.WithTx(ctx, func(q store.Querier) error {
			var err error
			saved, err = store.SaveOmiConversations(ctx, q, convs, s.now().UnixMilli())
			return err
		})
		if err != nil {
			return nodes, err
		}
		nodes = append(nodes, saved.Nodes...)
		cursor = page.NextCursor
		if cursor == "" || (st.FullRead && saved.Seen() && newest-oldest > conversationLookback.Milliseconds()) {
			break
		}
	}
	// At the cap too: what is older is not asked for at every read.
	st.FullRead = true
	return nodes, nil
}

func (s *Service) readTasks(ctx context.Context, tok *token, st *moreState) error {
	now := s.now()
	full := now.UnixMilli()
	var since time.Time
	if now.Sub(time.UnixMilli(st.TasksFullAt)) < taskRelist && st.TasksSince > 0 {
		full, since = 0, time.UnixMilli(st.TasksSince).Add(-feedOverlap)
	}
	cursor, ended := "", false
	for range taskPages {
		var tasks []store.OmiTask
		err := tok.do(ctx, func(b string) (err error) {
			tasks, cursor, err = s.client().ActionItems(ctx, b, since, cursor)
			return err
		})
		if err != nil {
			return err
		}
		err = s.Store.WithTx(ctx, func(q store.Querier) error {
			_, err := store.SaveOmiTasks(ctx, q, tasks, full)
			return err
		})
		if err != nil {
			return err
		}
		if cursor == "" {
			ended = true
			break
		}
	}
	if full != 0 && ended {
		if _, err := store.DropUnseenOmiTasks(ctx, s.Store.DB(), full); err != nil {
			return err
		}
	}
	if full != 0 {
		st.TasksFullAt = full
	}
	st.TasksSince = now.UnixMilli()
	return nil
}

// SetMore switches conversations and to-dos on or off. Off with remove also
// deletes those already here; nothing changes in Omi either way. It returns
// how many memories went.
func (s *Service) SetMore(ctx context.Context, on, remove bool) (int, error) {
	s.mu.Lock()
	st, ok := s.loadState()
	if !ok {
		s.mu.Unlock()
		return 0, ErrNotConnected
	}
	if on && st.Auth == AuthOAuth && !grantsMore(st.Scope) {
		s.mu.Unlock()
		return 0, ErrNeedsSignIn
	}
	st.More = moreState{On: on}
	err := s.saveState(st)
	s.mu.Unlock()
	if err != nil {
		return 0, err
	}
	n := 0
	if !on && remove {
		err = s.Store.WithTx(ctx, func(q store.Querier) error {
			var err error
			n, err = store.DeleteOmiMore(ctx, q)
			return err
		})
	}
	s.changed(nil)
	if on {
		s.ReadSoon()
	}
	return n, err
}

// ConversationDetail is one conversation opened: Omi's whole summary, from
// this computer, and a page of the transcript, read from Omi now.
type ConversationDetail struct {
	Title      string `json:"title"`
	Overview   string `json:"overview"`
	Category   string `json:"category,omitempty"`
	StartedAt  int64  `json:"started_at,omitempty"`
	FinishedAt int64  `json:"finished_at,omitempty"`
	Transcript
	// TranscriptError is why there is no transcript.
	TranscriptError string `json:"transcript_error,omitempty"`
}

// Conversation opens the conversation behind a memory; store.ErrBrainNotFound
// when the memory is not one. transcript asks Omi for what was said.
func (s *Service) Conversation(ctx context.Context, node int64, transcript bool, cursor string) (ConversationDetail, error) {
	c, err := store.OmiConversationOf(ctx, s.Store.DB(), node)
	if err != nil {
		return ConversationDetail{}, err
	}
	out := ConversationDetail{Title: c.Title, Overview: c.Overview, Category: c.Category, StartedAt: c.StartedAt, FinishedAt: c.FinishedAt}
	if !transcript {
		return out, nil
	}
	if st, ok := s.loadState(); !ok || !st.More.On {
		out.TranscriptError = "Omi is not connected here, or its conversations are switched off: the transcript is read from Omi when asked."
		return out, nil
	}
	tok := &token{s: s}
	err = tok.do(ctx, func(b string) (err error) {
		out.Transcript, err = s.client().Transcript(ctx, b, c.ConvID, cursor)
		return err
	})
	if err != nil {
		out.TranscriptError = err.Error()
	}
	return out, nil
}
