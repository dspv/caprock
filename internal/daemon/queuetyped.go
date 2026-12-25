package daemon

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/store"
)

// What Caprock typed into a session that no recorded prompt has carried yet
// (03-contracts.md § Queued messages, `typed` and `unrecorded`). Kept in
// typed_messages (migration 0106), so a restart loses none of it.
//
// What Claude Code records for a message typed while its turn runs
// (2.1.x; testdata/transcripts/queued_mid_turn.jsonl): a `queue-operation`
// line `enqueue` with the text, a `dequeue` when it leaves the queue, and
// then either, at the turn's end, an ordinary user line with its
// UserPromptSubmit hook, or — taken into the running turn between two calls
// — an `attachment` line whose attachment is `{type: "queued_command",
// prompt, commandMode: "prompt"}`, with no user line. (Some versions run the
// UserPromptSubmit hook at the Enter instead, which settles it at once.)
// Caprock's parser skipped both line kinds. The transcript tailer makes
// that attachment a main-thread `turn.user` (ingest, `queued: true`), so
// either way a record carries the words, and the chat shows it.
//
// A message settles when a prompt carrying its words is recorded (a hook's
// at once, afterMain; a transcript's when the queue is next read, or when the
// turn's Stop is reviewed); 15 s after a Stop that ended the turn it waited
// in, with no record carrying it, it is marked unrecorded — sent, and not
// shown in the transcript — until a newer prompt is recorded. Any entry goes
// 2 hours after it was typed, or when its session ends.

// typeTracked is typeLocked, and the message as kept in the session's typed
// list until its prompt event comes (nil for a slash command, which records
// none).
func (q *msgQueue) typeTracked(id, text, via string) (*api.TypedMessage, error) {
	var kept *api.TypedMessage
	at, err := typeMessage(q.sess, id, text, q.gap, func(at time.Time) {
		q.mu.Lock()
		q.typed[id] = at
		if via != "" {
			q.via[id] = viaMark{via: via, at: at}
		}
		q.mu.Unlock()
		kept = q.keepTyped(id, text, at)
	})
	if err != nil {
		return kept, err
	}
	go q.confirmSent(id, text, at)
	return kept, nil
}

// keepTyped adds a message just typed to the session's typed list. A slash
// command is not kept: it is no prompt, and nothing would settle it.
func (q *msgQueue) keepTyped(id, text string, at time.Time) *api.TypedMessage {
	if strings.HasPrefix(strings.TrimSpace(text), "/") || strings.TrimSpace(text) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db := q.d.store.DB()
	m, err := store.AddTyped(ctx, db, id, text, at)
	if err != nil {
		q.d.log.Warn("queue: could not keep a typed message", "component", "queue", "session_id", id, "err", err)
		return nil
	}
	if all, err := store.ListTyped(ctx, db, id); err == nil && len(all) > typedMax {
		ids := make([]int64, 0, len(all)-typedMax)
		for _, o := range all[:len(all)-typedMax] {
			ids = append(ids, o.ID)
		}
		_, _ = store.DeleteTyped(ctx, db, id, ids)
	}
	return &m
}

// typedLists is a session's typed messages, waiting and unrecorded, never
// nil, the ones older than typedMaxAge left out.
func (q *msgQueue) typedLists(ctx context.Context, id string) (typed, unrecorded []api.TypedMessage) {
	typed, unrecorded = []api.TypedMessage{}, []api.TypedMessage{}
	all, err := store.ListTyped(ctx, q.d.store.DB(), id)
	if err != nil {
		return typed, unrecorded
	}
	for _, m := range all {
		if q.now().Sub(m.At) > typedMaxAge {
			continue
		}
		if m.UnrecordedAt.IsZero() {
			typed = append(typed, m)
		} else {
			unrecorded = append(unrecorded, m)
		}
	}
	return typed, unrecorded
}

// sameWords is text with its spacing folded, for telling whether a prompt
// carries a typed message: the terminal and the hook differ there.
func sameWords(s string) string { return strings.Join(strings.Fields(s), " ") }

// promptMarks is what Claude Code adds around or in place of what was
// typed into it: the tags around a paste, an attached image's `[Image #N]`,
// a paste's placeholder, a reminder it appends.
var promptMarks = regexp.MustCompile(`</?pasted_content[^>]*>|\[Image #\d+\]|\[Pasted (?:text|Content)[^\]]*\]|(?s)<system-reminder>.*?</system-reminder>`)

// wordsOnly is text reduced to its letters and digits, lowercased, one
// space between runs, with promptMarks taken out first. A prompt holds a
// typed message's words even where the record differs from what was typed
// in everything else: an emoji or a dash a terminal changed, a paste split
// into two blocks, images ahead of the words (a stand's chat, 2026-12-24:
// a message sent with four photos stayed "Sent — not shown in the
// transcript" after its reply). Text with no letter or digit (a lone 👍)
// keeps sameWords.
func wordsOnly(s string) string {
	s = promptMarks.ReplaceAllString(s, " ")
	var b strings.Builder
	gap := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(unicode.ToLower(r))
			gap = false
			continue
		}
		gap = true
	}
	return b.String()
}

// carries says whether a prompt recorded at ts is m's record: it holds m's
// words and is no older than m (typedSkew).
func carries(prompt string, ts time.Time, m api.TypedMessage) bool {
	if ts.Before(m.At.Add(-typedSkew)) {
		return false
	}
	if w := wordsOnly(m.Text); w != "" {
		return strings.Contains(wordsOnly(prompt), w)
	}
	w := sameWords(m.Text)
	return w != "" && strings.Contains(sameWords(prompt), w)
}

// typedSettled is the ids of list a prompt recorded at ts settles: those it
// carries — Claude Code joins the messages it held into one prompt, so one
// prompt can settle several — and the unrecorded ones it is newer than.
func typedSettled(list []api.TypedMessage, prompt string, ts time.Time) []int64 {
	var ids []int64
	for _, m := range list {
		if carries(prompt, ts, m) || (!m.UnrecordedAt.IsZero() && ts.After(m.UnrecordedAt)) {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// settleTyped drops from a session's typed list what a prompt recorded at
// ts settles (typedSettled) and says whether anything went.
func (q *msgQueue) settleTyped(id, prompt string, ts time.Time) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db := q.d.store.DB()
	list, err := store.ListTyped(ctx, db, id)
	if err != nil || len(list) == 0 {
		return false
	}
	n, err := store.DeleteTyped(ctx, db, id, typedSettled(list, prompt, ts))
	return err == nil && n > 0
}

// typedEventKinds are what reviewTyped reads: the prompts recorded, and the
// Stops that end a turn.
var typedEventKinds = []string{string(event.KindTurnUser), string(event.KindAgentStop)}

// reviewTyped settles a session's typed messages against what the store
// recorded — a prompt from the transcript (one Claude Code took in mid-turn
// is a queued_command attachment there, and no hook announces it), or any
// prompt while no daemon listened — and says whether anything changed. With
// stops, a message whose turn ended typedAfterStop ago or more (a hook's
// Stop after it was typed) and that no record carries is marked unrecorded:
// on start, for the Stops that came while no daemon was there to time them.
func (q *msgQueue) reviewTyped(ctx context.Context, id string, stops bool) bool {
	db := q.d.store.DB()
	list, err := store.ListTyped(ctx, db, id)
	if err != nil || len(list) == 0 {
		return false
	}
	evs, err := store.LastEventsFiltered(ctx, db, id, queueTurnScan, store.EventFilter{MainOnly: true, Kinds: typedEventKinds})
	if err != nil {
		return false
	}
	var gone []int64
	for _, e := range evs {
		if e.Kind == event.KindTurnUser {
			gone = append(gone, typedSettled(list, payloadString(e.Payload, "prompt"), e.Ts)...)
		}
	}
	slices.Sort(gone)
	gone = slices.Compact(gone)
	changed := false
	if n, err := store.DeleteTyped(ctx, db, id, gone); err == nil && n > 0 {
		changed = true
	}
	if !stops {
		return changed
	}
	var lost []int64
	for _, m := range list {
		if slices.Contains(gone, m.ID) || !m.UnrecordedAt.IsZero() {
			continue
		}
		for _, e := range evs {
			if e.Kind == event.KindAgentStop && e.Source == event.SourceHook && e.Ts.After(m.At) && q.now().Sub(e.Ts) >= q.afterStop {
				lost = append(lost, m.ID)
				break
			}
		}
	}
	if n, err := store.MarkTypedUnrecorded(ctx, db, id, lost, q.now()); err == nil && n > 0 {
		changed = true
	}
	return changed
}

// markUnrecordedBefore marks the waiting typed messages typed before t (a
// Stop's time, once typedAfterStop has passed) that no record carries as
// unrecorded, and says whether any changed.
func (q *msgQueue) markUnrecordedBefore(id string, t time.Time) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	changed := q.reviewTyped(ctx, id, false)
	db := q.d.store.DB()
	list, err := store.ListTyped(ctx, db, id)
	if err != nil {
		return changed
	}
	var ids []int64
	for _, m := range list {
		if m.UnrecordedAt.IsZero() && m.At.Before(t) {
			ids = append(ids, m.ID)
		}
	}
	if n, err := store.MarkTypedUnrecorded(ctx, db, id, ids, q.now()); err == nil && n > 0 {
		changed = true
		q.logUnrecorded(ctx, id, list, ids)
	}
	return changed
}

// logUnrecorded says, in the service log, which typed messages a turn's end
// left with no record, and how long they and the session's newest prompt
// are: what tells a message the agent never took in from a record Caprock
// failed to match. Lengths only, never the words.
func (q *msgQueue) logUnrecorded(ctx context.Context, id string, list []api.TypedMessage, ids []int64) {
	if q.d.log == nil {
		return
	}
	prompt, at := 0, ""
	if evs, err := store.LastEventsFiltered(ctx, q.d.store.DB(), id, 1, store.EventFilter{MainOnly: true, Kinds: []string{string(event.KindTurnUser)}}); err == nil && len(evs) > 0 {
		prompt = utf8.RuneCountInString(payloadString(evs[len(evs)-1].Payload, "prompt"))
		at = evs[len(evs)-1].Ts.UTC().Format(time.RFC3339)
	}
	for _, m := range list {
		if slices.Contains(ids, m.ID) {
			q.d.log.Info("queue: a typed message no recorded prompt carries is marked unrecorded", "component", "queue", "session_id", id,
				"typed_id", m.ID, "typed_at", m.At.UTC().Format(time.RFC3339), "typed_runes", utf8.RuneCountInString(m.Text), "last_prompt_runes", prompt, "last_prompt_at", at)
		}
	}
}

// republish sends the session's queue again after its typed list changed
// outside a request (a prompt recorded, a Stop settled).
func (q *msgQueue) republish(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	unlock := q.lock(id)
	defer unlock()
	if a, ok := q.owned(id); ok {
		_, _ = q.changed(ctx, a)
	}
}

// settleAfterStop marks, typedAfterStop after a Stop at t, the typed
// messages from before it that no recorded prompt carried as unrecorded.
func (q *msgQueue) settleAfterStop(id string, t time.Time) {
	time.Sleep(q.afterStop)
	if q.markUnrecordedBefore(id, t) {
		q.republish(id)
	}
}

// dropTyped deletes what the queue keeps typed for a session that ended, or
// that a /clear replaced.
func (q *msgQueue) dropTyped(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := store.DeleteSessionTyped(ctx, q.d.store.DB(), id); err != nil {
		q.d.log.Warn("queue: could not drop typed messages", "component", "queue", "session_id", id, "err", err)
	}
}

// startupTyped settles the typed messages the last run left: a session that
// did not survive loses them; one that did has them reviewed against what
// was recorded meanwhile, its Stops included, and republished.
func (q *msgQueue) startupTyped(ctx context.Context) {
	if _, err := store.PruneTyped(ctx, q.d.store.DB(), q.now().Add(-typedMaxAge)); err != nil {
		q.d.log.Warn("queue: could not prune typed messages", "component", "queue", "err", err)
	}
	ids, err := store.TypedSessions(ctx, q.d.store.DB())
	if err != nil {
		return
	}
	for _, id := range ids {
		if _, ok := q.owned(id); !ok {
			q.dropTyped(id)
			continue
		}
		unlock := q.lock(id)
		q.reviewTyped(ctx, id, true)
		unlock()
		go q.republish(id)
	}
}
